package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/requestmodel"
)

type UserRequestAuditMessage struct {
	Role       string `json:"role"`
	Content    string `json:"content"`
	Reasoning  string `json:"reasoning,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	CallID     string `json:"call_id,omitempty"`
	Kind       string `json:"kind"`
	RequestID  int64  `json:"request_id"`
	Incomplete bool   `json:"incomplete,omitempty"`
}

type UserRequestAuditConversation struct {
	ID           int64  `json:"id"`
	UserLabel    string `json:"user_label"`
	RequestCount int    `json:"request_count"`
	// A window is a contiguous request range of the conversation. Start/End are
	// one-based inclusive ordinals so the reader can page a long conversation
	// without serializing every stored history copy at once.
	RequestStart int                       `json:"request_start"`
	RequestEnd   int                       `json:"request_end"`
	Messages     []UserRequestAuditMessage `json:"messages"`
	Requests     []*UserRequestAudit       `json:"requests"`
}

type userRequestAuditConversationReader interface {
	GetConversation(context.Context, int64) (*UserRequestAuditConversation, error)
}

type userRequestAuditConversationWindowReader interface {
	GetConversationWindow(context.Context, int64, int, int) (*UserRequestAuditConversation, error)
}

// ConversationWindowLimits clamps reader-supplied paging.
func ConversationWindowLimits(offset, limit int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = ConversationWindowDefaultRequests
	}
	if limit > ConversationWindowMaxRequests {
		limit = ConversationWindowMaxRequests
	}
	return offset, limit
}

const (
	ConversationWindowDefaultRequests = 20
	ConversationWindowMaxRequests     = 100
)

// GetConversationWindow reads one request range so opening a large conversation
// costs the requested slice instead of the whole quadratic request history.
func (s *UserRequestAuditService) GetConversationWindow(ctx context.Context, id int64, offset, limit int) (*UserRequestAuditConversation, error) {
	if s == nil || s.repo == nil {
		return nil, sql.ErrNoRows
	}
	offset, limit = ConversationWindowLimits(offset, limit)
	if repo, ok := s.repo.(userRequestAuditConversationWindowReader); ok {
		return repo.GetConversationWindow(ctx, id, offset, limit)
	}
	doc, err := s.GetConversation(ctx, id)
	if err != nil {
		return nil, err
	}
	if offset >= len(doc.Requests) {
		return nil, sql.ErrNoRows
	}
	end := offset + limit
	if end > len(doc.Requests) {
		end = len(doc.Requests)
	}
	window := *doc
	window.RequestStart = offset + 1
	window.RequestEnd = end
	window.Requests = doc.Requests[offset:end]
	window.Messages = BuildUserRequestAuditTranscriptFrom(window.Requests, seedBefore(doc, offset))
	return &window, nil
}

// seedBefore returns the request preceding an offset in a full document.
func seedBefore(doc *UserRequestAuditConversation, offset int) *UserRequestAudit {
	if offset <= 0 || offset > len(doc.Requests) {
		return nil
	}
	return doc.Requests[offset-1]
}

func (s *UserRequestAuditService) GetConversation(ctx context.Context, id int64) (*UserRequestAuditConversation, error) {
	if s == nil || s.repo == nil {
		return nil, sql.ErrNoRows
	}
	if repo, ok := s.repo.(userRequestAuditConversationReader); ok {
		return repo.GetConversation(ctx, id)
	}
	row, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &UserRequestAuditConversation{ID: row.ID, UserLabel: row.UserLabel, RequestCount: 1, Requests: []*UserRequestAudit{row}, Messages: BuildUserRequestAuditTranscript([]*UserRequestAudit{row})}, nil
}

func auditMessageEqual(a, b UserRequestAuditMessage) bool {
	return a.Role == b.Role && a.Kind == b.Kind && a.Content == b.Content && a.Reasoning == b.Reasoning && a.ToolName == b.ToolName && a.CallID == b.CallID && !a.Incomplete && !b.Incomplete
}

// 回放可能重新序列化流式工具参数。只为识别相同历史比较 JSON 值，保留数字精度及原始审计内容。
func auditReplayMessageEqual(a, b UserRequestAuditMessage) bool {
	if auditMessageEqual(a, b) {
		return true
	}
	if a.Role != "assistant" || b.Role != a.Role || a.Kind != "tool_call" || b.Kind != a.Kind || a.CallID == "" || a.CallID != b.CallID || a.ToolName != b.ToolName || a.Reasoning != b.Reasoning || a.Incomplete || b.Incomplete {
		return false
	}
	left, ok := auditReplayJSON(a.Content)
	if !ok {
		return false
	}
	right, ok := auditReplayJSON(b.Content)
	return ok && bytes.Equal(left, right)
}

func auditReplayJSON(raw string) ([]byte, bool) {
	data := []byte(raw)
	if !json.Valid(data) {
		return nil, false
	}
	// 重复字段解码成 map 会丢失早先的值，有歧义的参数保留两次原文。
	if _, conflict := requestmodel.ConflictingField("application/json", data); conflict {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return nil, false
	}
	encoded, err := json.Marshal(value)
	return encoded, err == nil
}

// 已确认同一段历史时，用调用编号定位参数发生变化的位置，改动前后的参数都要展示。
func auditReplayToolInputChanged(a, b UserRequestAuditMessage) bool {
	return a.Role == "assistant" && b.Role == a.Role && a.Kind == "tool_call" && b.Kind == a.Kind &&
		a.CallID != "" && a.CallID == b.CallID && a.ToolName != "" && a.ToolName == b.ToolName &&
		a.Reasoning == b.Reasoning && !a.Incomplete && !b.Incomplete &&
		json.Valid([]byte(a.Content)) && json.Valid([]byte(b.Content))
}

// 全量历史的开头可携带更新后的系统指令和工具定义，先分出这些块再比较对话。
func auditReplayContextLen(messages []UserRequestAuditMessage) int {
	for i, m := range messages {
		if m.Role != "system" && m.Role != "developer" && m.Role != "tools" && m.Role != "reasoning" {
			return i
		}
	}
	return len(messages)
}

type auditReplayMatch struct {
	matched        int
	requestContext int
	historyContext int
}

// 客户端重发历史时可能省略推理和协议元数据。以实际消息和工具调用确认历史，
// 单独比较开头的指令，避免指令变化导致整段对话重复展示。
func auditReplayPrefix(request, history []UserRequestAuditMessage) auditReplayMatch {
	requestContext := auditReplayContextLen(request)
	historyContext := auditReplayContextLen(history)
	for k := range requestContext {
		if request[k].Incomplete {
			return auditReplayMatch{}
		}
	}
	i, j := requestContext, historyContext
	meaningful := false
	ignored := func(m UserRequestAuditMessage) bool {
		return m.Kind == "think" || m.Kind == "error" || (m.Kind == "metadata" && m.Role != "system" && m.Role != "developer" && m.Role != "tools" && m.Role != "reasoning")
	}
	for {
		for i < len(request) && ignored(request[i]) {
			// 完整的空思考块可跳过，其余思考块必须精确匹配。
			if request[i].Kind == "think" && (request[i].Content != "" || request[i].Reasoning != "" || request[i].Incomplete) {
				found := false
				for k := j; k < len(history) && ignored(history[k]); k++ {
					found = found || auditMessageEqual(request[i], history[k])
				}
				if !found {
					return auditReplayMatch{}
				}
			}
			i++
		}
		for j < len(history) && ignored(history[j]) {
			j++
		}
		if i == len(request) || j == len(history) {
			if meaningful {
				return auditReplayMatch{matched: i, requestContext: requestContext, historyContext: historyContext}
			}
			return auditReplayMatch{}
		}
		if !auditReplayMessageEqual(request[i], history[j]) {
			// 只省略已证实的前缀。从参数有变化的调用开始，保留后续内容及其原请求编号。
			if meaningful && auditReplayToolInputChanged(request[i], history[j]) {
				return auditReplayMatch{matched: i, requestContext: requestContext, historyContext: historyContext}
			}
			return auditReplayMatch{}
		}
		meaningful = meaningful || request[i].Role == "assistant" || request[i].Kind == "tool_result"
		i++
		j++
	}
}

// BuildUserRequestAuditTranscript 仅省略可证实的重复历史；同样的首个问题仍可能是新一轮。
func BuildUserRequestAuditTranscript(rows []*UserRequestAudit) []UserRequestAuditMessage {
	return buildUserRequestAuditTranscript(rows, nil)
}

// BuildUserRequestAuditTranscriptFrom renders a windowed slice of a larger
// conversation. The seed is the request/response pair immediately before the
// window, so the first windowed request still recognizes replayed history and
// the rendered blocks match a full-conversation build.
func BuildUserRequestAuditTranscriptFrom(rows []*UserRequestAudit, seed *UserRequestAudit) []UserRequestAuditMessage {
	return buildUserRequestAuditTranscript(rows, seed)
}

func buildUserRequestAuditTranscript(rows []*UserRequestAudit, seed *UserRequestAudit) []UserRequestAuditMessage {
	out := make([]UserRequestAuditMessage, 0)
	if len(rows) == 1 && seed == nil && rows[0].SessionID == "" && rows[0].PreviousResponseID == "" && rows[0].Protocol != ContentModerationProtocolTypeSafeSystemOne {
		out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: "No stored session or previous-response link; only the captured request history is available.", RequestID: rows[0].ID})
	}
	var history []UserRequestAuditMessage
	var previousRequest []UserRequestAuditMessage
	previousRetryable := false
	if seed != nil {
		previousRequest = auditDecodeChatML(seed.RequestChatML, "user", seed.ID)
		seedResponse := auditDecodeChatML(seed.ResponseChatML, "assistant", seed.ID)
		history = append(append([]UserRequestAuditMessage{}, previousRequest...), seedResponse...)
		previousRetryable = seed.Status != "completed"
	}
	previousPair := history
	for _, row := range rows {
		req := auditDecodeChatML(row.RequestChatML, "user", row.ID)
		response := auditDecodeChatML(row.ResponseChatML, "assistant", row.ID)
		if row.Protocol == ContentModerationProtocolTypeSafeSystemOne {
			req = nil
			response = nil
			if row.RequestChatML != "" {
				req = []UserRequestAuditMessage{{Role: "system", Kind: "metadata", Content: row.RequestChatML, RequestID: row.ID}}
			}
			if row.ResponseChatML != "" {
				response = []UserRequestAuditMessage{{Role: "system", Kind: "metadata", Content: row.ResponseChatML, RequestID: row.ID}}
			}
		}
		// 优先用上一轮原始请求与回复匹配；客户端按增量发送时再查累计历史。
		matchedHistory := previousPair
		match := auditReplayPrefix(req, matchedHistory)
		if match.matched == 0 {
			matchedHistory = history
			match = auditReplayPrefix(req, matchedHistory)
		}
		// Exact resend of the previous full request is a retry, only inside an
		// already proven conversation. Otherwise require assistant/tool evidence.
		retry := previousRetryable && len(req) > 0 && len(req) == len(previousRequest)
		for i := 0; retry && i < len(req); i++ {
			retry = auditMessageEqual(req[i], previousRequest[i])
		}
		if retry {
			match = auditReplayMatch{matched: len(req)}
		}
		// 按位置比对，保留同一请求内重复出现或内容有变化的指令。
		for k := range match.requestContext {
			if k >= match.historyContext || !auditMessageEqual(req[k], matchedHistory[k]) {
				out = append(out, req[k])
			}
		}
		out = append(out, req[match.matched:]...)
		out = append(out, response...)
		// Rebase against the actual current full history, not errors/retries
		// already displayed. This preserves subsequent prefix comparison.
		previousPair = append(req, response...)
		if match.matched > 0 || len(history) == 0 {
			history = previousPair
		} else {
			history = append(history, previousPair...)
		}
		previousRequest = req
		previousRetryable = row.Status != "completed"
		if strings.Contains(row.RequestChatML, "...[truncated]") || strings.Contains(row.ResponseChatML, "...[truncated]") {
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: "Archive capture was truncated; omitted messages and THINK cannot be recovered.", RequestID: row.ID, Incomplete: true})
		}
		if len(req) == 0 {
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: "Request content unavailable in this archive.", RequestID: row.ID, Incomplete: true})
		}
		if len(response) == 0 {
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: "Response content unavailable in this archive; no plaintext THINK can be recovered.", RequestID: row.ID, Incomplete: true})
		}
		if row.Status != "completed" || row.LastError != "" {
			content := "Request status: " + row.Status
			if row.LastError != "" {
				content += "\n" + row.LastError
			}
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "error", Content: content, RequestID: row.ID, Incomplete: true})
		}
		keys := make([]string, 0, len(row.Metadata))
		for key := range row.Metadata {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := row.Metadata[key]
			if strings.Contains(key, "truncat") && value != false && value != nil && value != "" {
				out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: fmt.Sprintf("Captured content boundary: %s=%v", key, value), RequestID: row.ID, Incomplete: true})
			}
		}
	}
	return out
}

// Proofs contain hashes only. A rolling digest permits completion to extend the
// current capture without reading any previous request payload from cold storage.
type UserRequestAuditContinuityProof struct {
	Prefixes   []string
	Terminal   string
	Digest     string
	Count      int
	Meaningful bool
	// RequestDigest is immutable request-only evidence; completion extends Digest.
	RequestDigest string
	// RequestValid rejects truncated/incomplete capture, not unfamiliar tool
	// schemas. Storage proves exact bytes independently of association semantics.
	RequestValid bool
	Valid        bool
}

func UserRequestAuditProof(row *UserRequestAudit) UserRequestAuditContinuityProof {
	proof := UserRequestAuditContinuityProof{Valid: true, RequestValid: true}
	if !auditProofEvidenceValid(row.RequestChatML, row.Metadata) || row.Protocol == ContentModerationProtocolTypeSafeSystemOne {
		return UserRequestAuditContinuityProof{}
	}
	req := auditDecodeChatML(row.RequestChatML, "user", 0)
	for i, m := range req {
		proof.add(m)
		if m.Incomplete {
			proof.RequestValid = false
		}
		if proof.Valid && proof.Meaningful && i >= 1 && i < len(req)-1 {
			proof.Prefixes = append(proof.Prefixes, proof.Digest)
			// Bounded SQL evidence; retain the most recent complete boundaries.
			if len(proof.Prefixes) > 256 {
				proof.Prefixes = proof.Prefixes[1:]
			}
		}
	}
	if proof.RequestValid && len(req) > 0 {
		proof.RequestDigest = proof.Digest
	}
	return CompleteUserRequestAuditProof(proof, row.ResponseChatML, row.Status, row.Metadata)
}

func auditProofEvidenceValid(text string, metadata map[string]any) bool {
	if strings.Contains(text, "...[truncated]") {
		return false
	}
	for key, value := range metadata {
		if strings.Contains(key, "truncat") && value != false && value != nil && value != "" {
			return false
		}
	}
	return true
}

func (p *UserRequestAuditContinuityProof) add(m UserRequestAuditMessage) {
	m.RequestID = 0
	if m.Incomplete || m.Kind == "error" || (m.Kind == "metadata" && m.Role != "tools" && m.Role != "reasoning" && m.Role != "system") {
		p.Valid = false
	}
	p.Meaningful = p.Meaningful || m.Role == "assistant" || m.Kind == "tool_result"
	b, _ := json.Marshal(m)
	h := sha256.New()
	h.Write([]byte(p.Digest))
	h.Write([]byte{0})
	h.Write(b)
	p.Digest = hex.EncodeToString(h.Sum(nil))
	p.Count++
}

func CompleteUserRequestAuditProof(proof UserRequestAuditContinuityProof, response, status string, metadata map[string]any) UserRequestAuditContinuityProof {
	if !proof.Valid || !auditProofEvidenceValid(response, metadata) {
		return UserRequestAuditContinuityProof{RequestDigest: proof.RequestDigest, RequestValid: proof.RequestValid}
	}
	res := auditDecodeChatML(response, "assistant", 0)
	for _, m := range res {
		proof.add(m)
	}
	proof.Terminal = ""
	if proof.Valid && proof.Meaningful && proof.Count >= 2 && (status == "completed" || len(res) == 0) {
		proof.Terminal = proof.Digest
	}
	return proof
}

func auditJSONText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}
func auditString(m map[string]any, key string) string { s, _ := m[key].(string); return s }

func auditDecodeChatML(raw, role string, id int64) []UserRequestAuditMessage {
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "<|assistant|>\n") {
		return auditDecodeWire(strings.TrimPrefix(raw, "<|assistant|>\n"), id)
	}
	var out []UserRequestAuditMessage
	for raw != "" {
		start := strings.Index(raw, "<|im_start|>")
		if start < 0 {
			if strings.TrimSpace(raw) != "" {
				out = append(out, auditDecodeValue(raw, role, id)...)
			}
			break
		}
		if strings.TrimSpace(raw[:start]) != "" {
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: raw[:start], RequestID: id})
		}
		raw = raw[start+len("<|im_start|>"):]
		nl := strings.IndexByte(raw, '\n')
		if nl < 0 {
			out = append(out, UserRequestAuditMessage{Role: "system", Kind: "metadata", Content: raw, RequestID: id, Incomplete: true})
			break
		}
		blockRole := raw[:nl]
		raw = raw[nl+1:]
		end := strings.Index(raw, "<|im_end|>")
		if end < 0 {
			msgs := auditDecodeValue(raw, blockRole, id)
			for i := range msgs {
				msgs[i].Incomplete = true
			}
			out = append(out, msgs...)
			break
		}
		out = append(out, auditDecodeValue(raw[:end], blockRole, id)...)
		raw = strings.TrimPrefix(raw[end+len("<|im_end|>"):], "\n")
	}
	return out
}

func auditDecodeValue(raw, role string, id int64) []UserRequestAuditMessage {
	if role == "reasoning" || role == "tools" {
		return []UserRequestAuditMessage{{Role: role, Kind: "metadata", Content: raw, RequestID: id}}
	}
	var v any
	if json.Unmarshal([]byte(raw), &v) == nil {
		switch v.(type) {
		case map[string]any, []any:
			return auditDecodeObject(v, role, id)
		}
	}
	if role != "assistant" {
		kind := "text"
		if role == "tool" {
			kind = "tool_result"
		}
		return []UserRequestAuditMessage{{Role: role, Kind: kind, Content: raw, RequestID: id, Incomplete: strings.Contains(raw, "[truncated]")}}
	}
	var out []UserRequestAuditMessage
	for raw != "" {
		i := strings.Index(raw, "<think>")
		if i < 0 {
			out = append(out, UserRequestAuditMessage{Role: role, Kind: "text", Content: raw, RequestID: id})
			break
		}
		if i > 0 {
			out = append(out, UserRequestAuditMessage{Role: role, Kind: "text", Content: raw[:i], RequestID: id})
		}
		raw = raw[i+7:]
		end := strings.Index(raw, "</think>")
		if end < 0 {
			out = append(out, UserRequestAuditMessage{Role: role, Kind: "think", Content: raw, Reasoning: raw, RequestID: id, Incomplete: true})
			break
		}
		out = append(out, UserRequestAuditMessage{Role: role, Kind: "think", Content: raw[:end], Reasoning: raw[:end], RequestID: id})
		raw = raw[end+8:]
	}
	return out
}

func auditDecodeObject(v any, role string, id int64) []UserRequestAuditMessage {
	if v == nil {
		return nil
	}
	if a, ok := v.([]any); ok {
		var out []UserRequestAuditMessage
		for _, p := range a {
			out = append(out, auditDecodeObject(p, role, id)...)
		}
		return out
	}
	if s, ok := v.(string); ok {
		return auditDecodeValueText(s, role, id)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return []UserRequestAuditMessage{{Role: role, Kind: "metadata", Content: auditJSONText(v), RequestID: id}}
	}
	if r := auditString(m, "role"); r != "" {
		role = r
	}
	typ := auditString(m, "type")
	block := func(kind, text, name, call string) []UserRequestAuditMessage {
		msg := UserRequestAuditMessage{Role: role, Kind: kind, Content: text, ToolName: name, CallID: call, RequestID: id}
		if kind == "think" {
			msg.Role = "assistant"
			msg.Reasoning = text
		}
		return []UserRequestAuditMessage{msg}
	}
	switch typ {
	case "function_call", "tool_use":
		args := m["arguments"]
		if typ == "tool_use" {
			args = m["input"]
		}
		call := auditString(m, "call_id")
		if call == "" {
			call = auditString(m, "id")
		}
		role = "assistant"
		return block("tool_call", auditJSONText(args), auditString(m, "name"), call)
	case "function_call_output", "tool_result":
		value := m["output"]
		call := auditString(m, "call_id")
		if typ == "tool_result" {
			value = m["content"]
			call = auditString(m, "tool_use_id")
		}
		role = "tool"
		return block("tool_result", auditJSONText(value), "", call)
	case "thinking", "reasoning_text", "summary_text":
		text := auditString(m, "thinking")
		if text == "" {
			text = auditString(m, "text")
		}
		return block("think", text, "", "")
	case "reasoning":
		var out []UserRequestAuditMessage
		for _, k := range []string{"summary", "content"} {
			if m[k] != nil {
				out = append(out, auditDecodeObject(m[k], "assistant", id)...)
			}
		}
		if len(out) == 0 {
			return block("metadata", "Reasoning item has no captured plaintext (encrypted or unavailable).", "", "")
		}
		return out
	case "redacted_thinking":
		return block("metadata", "Encrypted/redacted thinking; plaintext unavailable.", "", "")
	case "text", "input_text", "output_text":
		return auditDecodeValueText(auditString(m, "text"), role, id)
	}
	if choices, ok := m["choices"].([]any); ok {
		var out []UserRequestAuditMessage
		for _, c := range choices {
			if choice, ok := c.(map[string]any); ok {
				value := choice["message"]
				if value == nil {
					value = choice["delta"]
				}
				out = append(out, auditDecodeObject(value, "assistant", id)...)
			}
		}
		return out
	}
	if output, ok := m["output"].([]any); ok {
		return auditDecodeObject(output, "assistant", id)
	}
	var out []UserRequestAuditMessage
	if reasoning := auditString(m, "reasoning_content"); reasoning != "" {
		out = append(out, block("think", reasoning, "", "")...)
	}
	if content, exists := m["content"]; exists {
		if role == "tool" {
			out = append(out, block("tool_result", auditJSONText(content), auditString(m, "name"), auditString(m, "tool_call_id"))...)
		} else {
			out = append(out, auditDecodeObject(content, role, id)...)
		}
	}
	if calls, ok := m["tool_calls"].([]any); ok {
		for _, c := range calls {
			call, ok := c.(map[string]any)
			if !ok {
				continue
			}
			f, _ := call["function"].(map[string]any)
			role = "assistant"
			out = append(out, block("tool_call", auditString(f, "arguments"), auditString(f, "name"), auditString(call, "id"))...)
		}
	}
	if len(out) > 0 {
		return out
	}
	return block("metadata", auditJSONText(m), "", "")
}

func auditDecodeValueText(text, role string, id int64) []UserRequestAuditMessage {
	if text == "" {
		return nil
	}
	if role == "assistant" && strings.Contains(text, "<think>") {
		return auditDecodeValue(text, role, id)
	}
	kind := "text"
	if role == "tool" {
		kind = "tool_result"
	}
	return []UserRequestAuditMessage{{Role: role, Kind: kind, Content: text, RequestID: id}}
}
