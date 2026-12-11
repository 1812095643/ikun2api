package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/websearch"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const (
	responsesWebSearchIDPrefix    = "ws_sub4api_"
	responsesWebSearchRoundLimit  = 64 << 20
	responsesWebSearchReplayLimit = 4096
	responsesWebSearchReplayBytes = 64 << 20
	responsesWebSearchReplayTTL   = time.Hour
)

// hostedResponsesWebSearchProviderError marks a failure in the external search
// provider after an upstream model round has already been paid for. It is
// intentionally distinct from an upstream account failure: retrying the
// request through another account would replay that paid round.
type hostedResponsesWebSearchProviderError struct {
	err error
}

func (e *hostedResponsesWebSearchProviderError) Error() string { return "Web search request failed" }
func (e *hostedResponsesWebSearchProviderError) Unwrap() error { return e.err }

// hostedResponsesWebSearchCallError marks a search call the model produced but
// the gateway refused to execute (outside tool_choice, malformed, over limit).
type hostedResponsesWebSearchCallError struct {
	err error
}

func (e *hostedResponsesWebSearchCallError) Error() string { return e.err.Error() }
func (e *hostedResponsesWebSearchCallError) Unwrap() error { return e.err }

// responsesWebSearchErrorCode labels a failed hosted exchange. Only failures of
// the search tool itself are web_search_error; an upstream model round that
// broke (disconnect, HTTP error, truncated stream) is a retryable server_error.
func responsesWebSearchErrorCode(cause error) string {
	var callErr *hostedResponsesWebSearchCallError
	if IsHostedResponsesWebSearchProviderError(cause) || errors.As(cause, &callErr) {
		return "web_search_error"
	}
	return "server_error"
}

// 供应商的错误正文可能含出站地址、访问凭据和内部诊断。只发布客户端能据此采取行动的协议字段。
type hostedSearchUpstreamRejection struct {
	Code    string `json:"code"`
	Type    string `json:"type"`
	Message string `json:"message"`
	Param   string `json:"param,omitempty"`
}

func (e *hostedSearchUpstreamRejection) Error() string { return e.Message }

func hostedSearchRejection(obj gjson.Result, status int) *hostedSearchUpstreamRejection {
	e := &hostedSearchUpstreamRejection{Code: "server_error", Type: "server_error", Message: "Upstream request failed"}
	code := obj.Get("code").String()
	if code == "" {
		code = obj.Get("type").String()
	}
	switch code {
	case "model_not_found":
		e.Code, e.Type, e.Message = code, "invalid_request_error", "The requested model is unavailable"
	case "unsupported_value", "unsupported_parameter", "invalid_value", "missing_required_parameter", "invalid_request_error", "context_length_exceeded":
		e.Code, e.Type, e.Message = code, "invalid_request_error", "The upstream could not accept this request"
	case "rate_limit_error", "rate_limit_exceeded":
		e.Code, e.Type, e.Message = code, "rate_limit_error", "Upstream rate limit reached"
	default:
		if status == http.StatusTooManyRequests {
			e.Code, e.Type, e.Message = "rate_limit_exceeded", "rate_limit_error", "Upstream rate limit reached"
		} else if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
			e.Code, e.Type, e.Message = "invalid_request_error", "invalid_request_error", "The upstream could not accept this request"
		}
	}
	if e.Type == "invalid_request_error" {
		switch param := obj.Get("param").String(); param {
		case "model", "input", "tools", "tool_choice", "max_tool_calls", "max_output_tokens", "previous_response_id":
			e.Param = param
		}
	}
	return e
}

func hostedSearchPublicError(cause error) *hostedSearchUpstreamRejection {
	var rejected *hostedSearchUpstreamRejection
	if errors.As(cause, &rejected) {
		return rejected
	}
	var storage *responsesWebSearchStorageError
	if errors.As(cause, &storage) {
		return &hostedSearchUpstreamRejection{Code: "server_error", Type: "server_error", Message: "Web search evidence storage unavailable"}
	}
	code, subject := responsesWebSearchErrorCode(cause), "Upstream request"
	if code == "web_search_error" {
		subject = "Web search request"
	}
	message := subject + " failed"
	var netErr net.Error
	if errors.Is(cause, context.DeadlineExceeded) || (errors.As(cause, &netErr) && netErr.Timeout()) {
		message = subject + " timed out"
	}
	return &hostedSearchUpstreamRejection{Code: code, Type: code, Message: message}
}

// 适配器可能在返回重试错误前已缓冲部分输出。只有空正文、纯心跳或单独的 HTTP 拒绝才允许重试。
func hostedSearchCaptureCanRetry(body []byte) bool {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return true
	}
	if json.Valid(body) {
		root := gjson.ParseBytes(body)
		return root.Get("error").IsObject() && !root.Get("output").Exists() && !root.Get("usage").Exists() && !root.Get("response").Exists()
	}
	for line := range bytes.SplitSeq(body, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) > 0 && line[0] != ':' {
			return false
		}
	}
	return true
}

func copyHostedSearchRetryAfter(dst, src http.Header) {
	delay := src.Get("Retry-After")
	if seconds, err := strconv.ParseUint(delay, 10, 31); err == nil {
		dst.Set("Retry-After", strconv.FormatUint(seconds, 10))
	} else if when, err := http.ParseTime(delay); err == nil {
		dst.Set("Retry-After", when.UTC().Format(http.TimeFormat))
	}
}

// 首个模型字节尚未抵达时，普通连接保留真实 HTTP 状态，已送出心跳的连接沿用 SSE。
func writeHostedSearchEarlyFailure(c *gin.Context, status int, header http.Header, rejected *hostedSearchUpstreamRejection) {
	heartbeat := StopOpenAICompactSSEKeepaliveCommitted(c)
	if heartbeat || c.Writer.Written() && strings.Contains(strings.ToLower(c.Writer.Header().Get("Content-Type")), "text/event-stream") {
		fields := gin.H{"type": rejected.Type, "code": rejected.Code, "message": rejected.Message}
		if rejected.Param != "" {
			fields["param"] = rejected.Param
		}
		writeOpenAIResponsesSSEFailure(c, status, fields)
		return
	}
	if !c.Writer.Written() {
		copyHostedSearchRetryAfter(c.Writer.Header(), header)
		c.JSON(status, gin.H{"error": rejected})
		MarkResponseCommitted(c)
	}
}

// IsHostedResponsesWebSearchProviderError reports whether a hosted-search
// failure came from the search provider rather than the model account.
func IsHostedResponsesWebSearchProviderError(err error) bool {
	var target *hostedResponsesWebSearchProviderError
	return errors.As(err, &target)
}

// Search replay retains only gateway-issued search calls and their real results,
// never arbitrary conversation history. Callers are isolated by authenticated
// user, API key and group, including when upstream accounts change.
type responsesWebSearchReplayEntry struct {
	call        json.RawMessage
	result      json.RawMessage
	pending     []json.RawMessage
	alias       string // streamed public response id -> id of its last model round
	fingerprint [sha256.Size]byte
	expires     time.Time
	bytes       int
}

var responsesWebSearchReplay = struct {
	sync.Mutex
	entries map[string]responsesWebSearchReplayEntry
	bytes   int
}{entries: make(map[string]responsesWebSearchReplayEntry)}

var errResponsesWebSearchReplayNotFound = errors.New("gateway web search replay not found")

func responsesWebSearchScope(c *gin.Context) string {
	key := getAPIKeyFromContext(c)
	if key == nil || key.ID <= 0 || key.UserID <= 0 {
		return ""
	}
	groupID := int64(0)
	if key.GroupID != nil {
		groupID = *key.GroupID
	}
	return fmt.Sprintf("%d:%d:%d:", key.UserID, key.ID, groupID)
}

func putResponsesWebSearchReplay(scope, id string, entry responsesWebSearchReplayEntry) {
	if scope == "" || id == "" {
		return
	}
	entry.expires = time.Now().Add(responsesWebSearchReplayTTL)
	entry.bytes = len(entry.call) + len(entry.result) + len(entry.alias) + len(entry.fingerprint)
	for _, result := range entry.pending {
		entry.bytes += len(result)
	}
	if entry.bytes > responsesWebSearchReplayBytes {
		return
	}
	responsesWebSearchReplay.Lock()
	defer responsesWebSearchReplay.Unlock()
	cacheKey := scope + id
	if old, ok := responsesWebSearchReplay.entries[cacheKey]; ok {
		responsesWebSearchReplay.bytes -= old.bytes
		delete(responsesWebSearchReplay.entries, cacheKey)
	}
	for len(responsesWebSearchReplay.entries) >= responsesWebSearchReplayLimit || responsesWebSearchReplay.bytes+entry.bytes > responsesWebSearchReplayBytes {
		oldestKey := ""
		var oldest time.Time
		for key, candidate := range responsesWebSearchReplay.entries {
			if oldestKey == "" || candidate.expires.Before(oldest) {
				oldestKey, oldest = key, candidate.expires
			}
		}
		if oldestKey == "" {
			break
		}
		responsesWebSearchReplay.bytes -= responsesWebSearchReplay.entries[oldestKey].bytes
		delete(responsesWebSearchReplay.entries, oldestKey)
	}
	responsesWebSearchReplay.entries[cacheKey] = entry
	responsesWebSearchReplay.bytes += entry.bytes
}

func getResponsesWebSearchReplay(scope, id string) (responsesWebSearchReplayEntry, bool) {
	if scope == "" {
		return responsesWebSearchReplayEntry{}, false
	}
	responsesWebSearchReplay.Lock()
	defer responsesWebSearchReplay.Unlock()
	key := scope + id
	entry, ok := responsesWebSearchReplay.entries[key]
	if ok && !time.Now().Before(entry.expires) {
		delete(responsesWebSearchReplay.entries, key)
		responsesWebSearchReplay.bytes -= entry.bytes
		return responsesWebSearchReplayEntry{}, false
	}
	return entry, ok
}

// Some Responses clients omit output item IDs when replaying provider payloads.
// Match the complete public payload, not a query or source URL, and only within
// the authenticated caller's scope. Multiple searches with identical public
// payloads can have different snippets, so ambiguous matches must fail closed.
func responsesWebSearchFingerprint(item json.RawMessage) ([sha256.Size]byte, error) {
	var public map[string]any
	decoder := json.NewDecoder(bytes.NewReader(item))
	decoder.UseNumber()
	if err := decoder.Decode(&public); err != nil || public == nil {
		return [sha256.Size]byte{}, errors.New("invalid web search history item")
	}
	delete(public, "id")
	canonical, err := json.Marshal(public)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(canonical), nil
}

func getResponsesWebSearchReplayWithoutID(scope string, item json.RawMessage) (responsesWebSearchReplayEntry, error) {
	fingerprint, err := responsesWebSearchFingerprint(item)
	if err != nil {
		return responsesWebSearchReplayEntry{}, err
	}
	responsesWebSearchReplay.Lock()
	defer responsesWebSearchReplay.Unlock()
	var match responsesWebSearchReplayEntry
	found := false
	now := time.Now()
	for key, entry := range responsesWebSearchReplay.entries {
		if scope == "" || !strings.HasPrefix(key, scope+responsesWebSearchIDPrefix) || !now.Before(entry.expires) || entry.fingerprint != fingerprint {
			continue
		}
		if found {
			return responsesWebSearchReplayEntry{}, errors.New("gateway web search history without an id is ambiguous; resend the original search item id or the complete search evidence as messages")
		}
		match, found = entry, true
	}
	if !found {
		return responsesWebSearchReplayEntry{}, errResponsesWebSearchReplayNotFound
	}
	return match, nil
}

func responsesWebSearchEnabled(ctx context.Context, c *gin.Context, account *Account, settings *SettingService, channels *ChannelService) bool {
	if c == nil || c.Request == nil || c.Request.Method != http.MethodPost || !strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") {
		return false
	}
	if account == nil || settings == nil || getWebSearchManager() == nil || !settings.IsWebSearchEmulationEnabled(ctx) {
		return false
	}
	switch account.GetWebSearchEmulationMode() {
	case WebSearchModeEnabled:
		return true
	case WebSearchModeDisabled:
		return false
	}
	key := getAPIKeyFromContext(c)
	if key == nil || key.GroupID == nil || channels == nil {
		return false
	}
	channel, err := channels.GetChannelForGroup(ctx, *key.GroupID)
	return err == nil && channel != nil && channel.IsWebSearchEmulationEnabled(account.Platform)
}

// ForwardResponsesWithWebSearch shares the same account/channel gate with the
// Anthropic and Antigravity Responses adapters. The callback remains the only
// upstream transport, preserving authentication, routing and usage observation.
func (s *GatewayService) ForwardResponsesWithWebSearch(ctx context.Context, c *gin.Context, account *Account, body []byte, forward func([]byte) (*ForwardResult, error)) (*ForwardResult, error) {
	if err := CheckAccountContentModeration(ctx, c, account); err != nil {
		return nil, err
	}
	store := hostedSearchEvidence{ctx: ctx, repo: s.responsesWebSearchReplayRepository}
	if !responsesWebSearchEnabled(ctx, c, account, s.settingService, s.channelService) {
		next, err := store.normalizeHistory(c, account, body)
		if err != nil {
			return nil, writeResponsesWebSearchRequestError(c, err)
		}
		return forward(next)
	}
	return forwardHostedResponsesWebSearchWithStore(ctx, store, c, account, body, forward, mergeClaudeWebSearchResult, executeResponsesWebSearch, hostedSearchOptions(c, s.cfg))
}

func mergeClaudeWebSearchResult(total, next *ForwardResult) *ForwardResult {
	if next == nil {
		return total
	}
	if total == nil {
		copy := *next
		copy.hostedSearchRounds = []*ForwardResult{next}
		return &copy
	}
	previous := total.Usage
	rounds, imageCount, searchCount := total.hostedSearchRounds, total.ImageCount, total.SearchCount
	*total = *next
	total.hostedSearchRounds = append(rounds, next)
	total.ImageCount += imageCount
	total.SearchCount += searchCount
	total.Usage.InputTokens += previous.InputTokens
	total.Usage.OutputTokens += previous.OutputTokens
	total.Usage.CacheCreationInputTokens += previous.CacheCreationInputTokens
	total.Usage.CacheReadInputTokens += previous.CacheReadInputTokens
	total.Usage.CacheCreation5mTokens += previous.CacheCreation5mTokens
	total.Usage.CacheCreation1hTokens += previous.CacheCreation1hTokens
	total.Usage.ImageOutputTokens += previous.ImageOutputTokens
	return total
}

func mergeOpenAIWebSearchResult(total, next *OpenAIForwardResult) *OpenAIForwardResult {
	if next == nil {
		return total
	}
	if total == nil {
		copy := *next
		copy.hostedSearchRounds = []*OpenAIForwardResult{next}
		return &copy
	}
	previous := total.Usage
	rounds, imageCount, videoCount, searchCount, webSearchCalls := total.hostedSearchRounds, total.ImageCount, total.VideoCount, total.SearchCount, total.WebSearchCalls
	*total = *next
	total.hostedSearchRounds = append(rounds, next)
	total.ImageCount += imageCount
	total.VideoCount += videoCount
	total.SearchCount += searchCount
	total.WebSearchCalls += webSearchCalls
	total.Usage.InputTokens += previous.InputTokens
	total.Usage.OutputTokens += previous.OutputTokens
	total.Usage.CacheCreationInputTokens += previous.CacheCreationInputTokens
	total.Usage.CacheReadInputTokens += previous.CacheReadInputTokens
	total.Usage.ImageInputTokens += previous.ImageInputTokens
	total.Usage.ImageCacheReadTokens += previous.ImageCacheReadTokens
	total.Usage.ImageOutputTokens += previous.ImageOutputTokens
	return total
}

type hostedSearchRunOptions struct {
	heartbeatInterval time.Duration
	fetch             func(context.Context, *Account, string) (*websearch.FetchResponse, error)
}

const hostedSearchHeartbeatOnlyKey = "hosted_search_heartbeat_only"

func HostedSearchHasOnlyHeartbeats(c *gin.Context) bool {
	return c != nil && c.GetBool(hostedSearchHeartbeatOnlyKey) && GatewayStreamHasOnlyHeartbeats(c)
}

func hostedSearchOptions(c *gin.Context, cfg *config.Config) hostedSearchRunOptions {
	opt := hostedSearchRunOptions{fetch: executeHostedWebFetch}
	if downstreamRejectsSSEComments(c) || cfg != nil && cfg.Gateway.StreamKeepaliveInterval <= 0 {
		opt.heartbeatInterval = -1
	} else if cfg != nil {
		opt.heartbeatInterval = time.Duration(cfg.Gateway.StreamKeepaliveInterval) * time.Second
	}
	return opt
}

func forwardHostedResponsesWebSearchWithStore[T any](ctx context.Context, store hostedSearchEvidence, c *gin.Context, account *Account, body []byte, forward func([]byte) (*T, error), merge func(*T, *T) *T, search func(context.Context, *Account, string, *responsesWebSearchPlan) (*websearch.SearchResponse, error), options hostedSearchRunOptions) (*T, error) {
	// Disabling future searches never disables replay of already-paid evidence.
	var replayErr error
	body, replayErr = store.normalizeHistory(c, account, body)
	if replayErr != nil {
		return nil, writeResponsesWebSearchRequestError(c, replayErr)
	}
	// Hosted mode targets function-tool upstreams. Foreign native search IDs
	// cannot be resolved by this gateway and must not leak through as native
	// items or be replaced by invented evidence.
	for _, item := range gjson.GetBytes(body, "input").Array() {
		if item.Get("type").String() == "web_search_call" {
			err := errors.New("native web search history cannot be replayed by this gateway; resend the complete search evidence as messages")
			return nil, writeResponsesWebSearchRequestError(c, err)
		}
	}
	plan, err := prepareResponsesWebSearch(body)
	if err != nil {
		return nil, writeResponsesWebSearchRequestError(c, err)
	}
	if plan == nil {
		next, err := removeDisabledResponsesSearchTools(body)
		if err != nil {
			return nil, writeResponsesWebSearchRequestError(c, err)
		}
		return forward(next)
	}
	start := time.Now()
	var request map[string]json.RawMessage
	if err := json.Unmarshal(plan.Body, &request); err != nil {
		return nil, writeResponsesWebSearchRequestError(c, err)
	}
	scope := responsesWebSearchScope(c)
	if scope == "" {
		return nil, writeResponsesWebSearchRequestError(c, &responsesWebSearchStorageError{cause: errors.New("missing authenticated scope")})
	}
	input, _, err := store.input(request["input"], scope, false)
	if err != nil {
		return nil, writeResponsesWebSearchRequestError(c, err)
	}

	originalWriter := c.Writer
	var total *T
	var response map[string]json.RawMessage
	output := make([]json.RawMessage, 0)
	var usage json.RawMessage
	var sources []websearch.SearchResult
	var responseHeaders http.Header
	unpublishedFrom := -1
	var firstTokenMs *int
	searchCalls := 0
	remainingTokens := int64(-1)
	var originalMaxOutputTokens json.RawMessage
	if raw, ok := request["max_output_tokens"]; ok {
		originalMaxOutputTokens = append(json.RawMessage(nil), raw...)
	}
	if value := gjson.GetBytes(body, "max_output_tokens"); value.Exists() && value.Type == gjson.Number {
		remainingTokens = value.Int()
	}
	var relay *responsesWebSearchRelay
	if plan.OriginalStream {
		relay = newResponsesWebSearchRelay(ctx, originalWriter, plan, originalMaxOutputTokens, options.heartbeatInterval)
		relay.deferSearchItems = store.repo != nil
		defer func() {
			relay.close()
			// 外层处理器可据此区分纯心跳和已发出的模型内容。
			recordOpenAIStreamKeepaliveBytes(c, relay.heartbeatBytes)
			RecordGatewayStreamHeartbeat(c, relay.heartbeatBytes)
		}()
	}

	finish := func(cause error) (*T, error) {
		if relay != nil {
			relay.close()
		}
		if response == nil {
			response = map[string]json.RawMessage{
				"id":         rawResponsesSearchJSON("resp_ws_" + uuid.NewString()),
				"object":     rawResponsesSearchJSON("response"),
				"created_at": rawResponsesSearchJSON(time.Now().Unix()),
				"model":      request["model"],
			}
		}
		if cause != nil {
			var storageErr *responsesWebSearchStorageError
			if unpublishedFrom >= 0 && errors.As(cause, &storageErr) {
				// 同轮续接关联尚未保存完整，保留普通模型输出，撤下尚未发布的搜索引用。
				kept := output[:unpublishedFrom]
				for _, item := range output[unpublishedFrom:] {
					if gjson.GetBytes(item, "type").Str != "web_search_call" {
						kept = append(kept, item)
					}
				}
				output = kept
			}
			// 原样复制失败正文会把上游附带的调试字段带给客户端，只保留协议标识、用量和已产生的输出。
			safe := make(map[string]json.RawMessage)
			for _, key := range []string{"id", "object", "created_at", "model", "usage"} {
				if value, ok := response[key]; ok {
					safe[key] = value
				}
			}
			response = safe
			response["status"] = rawResponsesSearchJSON("failed")
			response["error"] = rawResponsesSearchJSON(hostedSearchPublicError(cause))
		}
		normalizeResponsesWebSearchItems(output)
		addResponsesWebSearchCitations(output, sources)
		response["output"] = rawResponsesSearchJSON(output)
		if len(usage) != 0 {
			response["usage"] = usage
		}
		if len(originalMaxOutputTokens) != 0 {
			response["max_output_tokens"] = originalMaxOutputTokens
		}
		// Public declarations never reveal the internal function. Server provision
		// is represented as a hosted tool even when the client omitted tools.
		var publicTools []json.RawMessage
		if len(plan.OriginalTools) != 0 {
			_ = json.Unmarshal(plan.OriginalTools, &publicTools)
		}
		hasSearch := false
		for _, tool := range publicTools {
			if kind := gjson.GetBytes(tool, "type").String(); kind == "web_search" || kind == "web_search_preview" {
				hasSearch = true
			}
		}
		if !hasSearch {
			publicTools = append(publicTools, json.RawMessage(`{"type":"web_search"}`))
		}
		response["tools"] = rawResponsesSearchJSON(publicTools)
		if len(plan.OriginalToolChoice) != 0 {
			response["tool_choice"] = plan.OriginalToolChoice
		} else {
			response["tool_choice"] = json.RawMessage(`"auto"`)
		}
		response["parallel_tool_calls"] = request["parallel_tool_calls"]
		if len(response["parallel_tool_calls"]) == 0 {
			delete(response, "parallel_tool_calls")
		}
		encoded, encodeErr := json.Marshal(response)
		if encodeErr != nil {
			return total, encodeErr
		}
		finishResponsesWebSearchResult(total, plan.OriginalStream, time.Since(start), firstTokenMs)
		if relay != nil && relay.isStarted() {
			if publicID, lastID := relay.identity(), responsesSearchString(response["id"]); cause == nil && searchCalls > 0 && publicID != "" && lastID != "" && publicID != lastID {
				if storageErr := store.put(scope, "alias:"+publicID, responsesWebSearchReplayEntry{alias: lastID}); storageErr != nil {
					response["status"] = rawResponsesSearchJSON("failed")
					response["error"] = rawResponsesSearchJSON(hostedSearchPublicError(storageErr))
					encoded, _ = json.Marshal(response)
					cause = storageErr
				}
			}
			if writeErr := relay.terminal(responsesSearchString(response["status"]), encoded); writeErr != nil {
				return total, writeErr
			}
			MarkResponseCommitted(c)
			return total, cause
		}
		if cause == nil {
			copyResponsesWebSearchHeaders(originalWriter.Header(), responseHeaders)
		} else {
			copyHostedSearchRetryAfter(originalWriter.Header(), responseHeaders)
		}
		if writeErr := writeResponsesWebSearchResponse(c, encoded, plan.OriginalStream); writeErr != nil {
			return total, writeErr
		}
		MarkResponseCommitted(c)
		return total, cause
	}

	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		request["input"] = rawResponsesSearchJSON(input)
		if remainingTokens >= 0 {
			if remainingTokens == 0 {
				if response != nil {
					response["status"] = json.RawMessage(`"incomplete"`)
					response["incomplete_details"] = json.RawMessage(`{"reason":"max_output_tokens"}`)
				}
				return finish(nil)
			}
			request["max_output_tokens"] = rawResponsesSearchJSON(remainingTokens)
		}
		upstreamBody, err := json.Marshal(request)
		if err != nil {
			return finish(err)
		}
		roundStart := time.Now()
		roundBase := len(output)
		if store.repo != nil {
			unpublishedFrom = roundBase
		}
		capture := &responsesWebSearchRoundWriter{header: make(http.Header), status: http.StatusOK, size: -1}
		if relay != nil {
			capture = relay.round(roundBase, sources)
		}
		var next *T
		func() {
			c.Writer = capture
			defer func() { c.Writer = originalWriter }()
			next, err = forward(upstreamBody)
		}()
		if responseHeaders == nil {
			responseHeaders = capture.header.Clone()
		} else {
			for key, values := range capture.header {
				responseHeaders[key] = append([]string(nil), values...)
			}
		}
		if firstTokenMs == nil && next != nil {
			var roundFirstToken *int
			switch value := any(next).(type) {
			case *OpenAIForwardResult:
				roundFirstToken = value.FirstTokenMs
			case *ForwardResult:
				roundFirstToken = value.FirstTokenMs
			}
			if roundFirstToken != nil {
				value := int(roundStart.Sub(start).Milliseconds()) + *roundFirstToken
				firstTokenMs = &value
			}
		}
		total = merge(total, next)
		if capture.err != nil {
			return finish(capture.err)
		}
		if err != nil || capture.status >= http.StatusBadRequest {
			if relay != nil {
				relay.close()
			}
			if ctx.Err() != nil {
				return total, ctx.Err()
			}
			if err == nil {
				err = fmt.Errorf("upstream returned HTTP %d", capture.status)
			}
			if response == nil && total == nil && (relay == nil || !relay.isStarted()) {
				safeToRepeat := hostedSearchCaptureCanRetry(capture.body.Bytes())
				var retry *UpstreamFailoverError
				if safeToRepeat && errors.As(err, &retry) {
					if relay != nil && relay.heartbeatBytes > 0 {
						c.Set(hostedSearchHeartbeatOnlyKey, true)
					}
					return nil, err
				}
				if capture.status >= http.StatusBadRequest {
					rejected := hostedSearchRejection(gjson.GetBytes(capture.body.Bytes(), "error"), capture.status)
					writeHostedSearchEarlyFailure(c, capture.status, capture.header, rejected)
					return nil, rejected
				}
				if safeToRepeat {
					rejected := hostedSearchPublicError(err)
					writeHostedSearchEarlyFailure(c, http.StatusBadGateway, capture.header, rejected)
					return nil, rejected
				}
			}
			// A paid model round/search has already occurred. Emit a terminal failed
			// response instead of replaying the whole request via account failover.
			if capture.status >= http.StatusBadRequest {
				return finish(hostedSearchRejection(gjson.GetBytes(capture.body.Bytes(), "error"), capture.status))
			}
			if observed, parseErr := parseResponsesWebSearchRound(capture.body.Bytes()); parseErr == nil && gjson.ParseBytes(observed["error"]).IsObject() {
				return finish(hostedSearchRejection(gjson.ParseBytes(observed["error"]), 0))
			} else {
				var rejected *hostedSearchUpstreamRejection
				if errors.As(parseErr, &rejected) {
					return finish(rejected)
				}
			}
			// 已暴露的轮次需要终态，保留超时类别并移除任何允许切号重放的错误类型。
			return finish(hostedSearchPublicError(err))
		}
		response, err = parseResponsesWebSearchRound(capture.body.Bytes())
		if err != nil {
			return finish(err)
		}
		var rejected *hostedSearchUpstreamRejection
		if responsesSearchString(response["status"]) == "failed" || gjson.ParseBytes(response["error"]).IsObject() {
			rejected = hostedSearchRejection(gjson.ParseBytes(response["error"]), 0)
			response["error"] = rawResponsesSearchJSON(rejected)
			response["status"] = json.RawMessage(`"failed"`)
			if len(response["output"]) == 0 {
				response["output"] = json.RawMessage(`[]`)
			}
		}
		usage = mergeResponsesWebSearchUsage(usage, response["usage"])
		if remainingTokens >= 0 {
			remainingTokens -= gjson.GetBytes(response["usage"], "output_tokens").Int()
			if remainingTokens < 0 {
				remainingTokens = 0
			}
		}
		var roundOutput []json.RawMessage
		if err := json.Unmarshal(response["output"], &roundOutput); err != nil {
			return finish(fmt.Errorf("invalid upstream Responses output: %w", err))
		}
		if rejected == nil && relay != nil && !capture.relay.streamed {
			// The adapter answered this round with one JSON object instead of SSE.
			if err := relay.emitRoundItems(capture.header, response, roundBase, roundOutput, func(index int) bool {
				return gjson.GetBytes(roundOutput[index], "type").String() == "function_call" && gjson.GetBytes(roundOutput[index], "name").String() == plan.FunctionName
			}); err != nil {
				return finish(err)
			}
		}
		var toolResults []json.RawMessage
		var publishSearches []func()
		hasClientCall := false
		status := gjson.GetBytes(response["status"], "@this").String()
		for roundIndex, item := range roundOutput {
			kind := gjson.GetBytes(item, "type").String()
			if kind != "function_call" || gjson.GetBytes(item, "name").String() != plan.FunctionName {
				output = append(output, item)
				if isResponsesWebSearchClientCall(item) {
					hasClientCall = true
				}
				continue
			}
			arguments := gjson.GetBytes(item, "arguments").Str
			query := gjson.Get(arguments, "query").Str
			action := "search"
			if specified := gjson.Get(arguments, "action"); specified.Exists() {
				action = specified.Str
			}
			targetURL := gjson.Get(arguments, "url").Str
			searchID := responsesWebSearchIDPrefix + uuid.NewString()
			publicIndex := len(output)
			if relay != nil && !relay.deferSearchItems {
				announced := false
				if capture.relay.streamed {
					searchID, announced = capture.relay.searchID(roundIndex)
					if !announced {
						searchID = responsesWebSearchIDPrefix + uuid.NewString()
					}
				}
				relay.startSearchCall(publicIndex, searchID, announced)
			}
			publicCall := map[string]any{"type": "web_search_call", "id": searchID, "status": "failed", "action": map[string]any{"type": "search", "query": query}}
			if action == "open_page" {
				publicCall["action"] = map[string]any{"type": "open_page"}
			}
			closeCall := func() {
				raw := rawResponsesSearchJSON(publicCall)
				output = append(output, raw)
				if relay != nil {
					if relay.deferSearchItems {
						publishSearches = append(publishSearches, func() {
							relay.startSearchCall(publicIndex, searchID, false)
							if publicCall["status"] == "completed" {
								relay.searching(publicIndex, searchID)
							}
							relay.finishSearchCall(publicIndex, searchID, raw)
						})
						return
					}
					relay.finishSearchCall(publicIndex, searchID, raw)
				}
			}
			if status != "completed" || gjson.GetBytes(item, "status").String() == "incomplete" {
				closeCall()
				continue
			}
			if !responsesSearchAllowsCall(request["tool_choice"], plan.FunctionName) {
				closeCall()
				return finish(&hostedResponsesWebSearchCallError{err: errors.New("model selected web_search outside the permitted tool_choice")})
			}
			validAction := action == "search" && strings.TrimSpace(query) != "" && gjson.Get(arguments, "query").Type == gjson.String
			if action == "open_page" {
				validAction = plan.SupportsFetch && len(plan.AllowedDomains) == 0 && gjson.Get(arguments, "url").Type == gjson.String && websearch.ValidateFetchURL(targetURL) == nil
			}
			if !validAction || !gjson.Valid(arguments) || gjson.GetBytes(item, "call_id").Str == "" {
				closeCall()
				return finish(&hostedResponsesWebSearchCallError{err: errors.New("model returned an invalid web search call")})
			}
			if searchCalls >= plan.MaxCalls {
				closeCall()
				return finish(&hostedResponsesWebSearchCallError{err: fmt.Errorf("web search exceeded max_tool_calls=%d", plan.MaxCalls)})
			}
			searchCalls++
			if relay != nil && !relay.deferSearchItems {
				relay.searching(publicIndex, searchID)
			}
			var results *websearch.SearchResponse
			var page *websearch.FetchResponse
			var searchErr error
			if action == "open_page" {
				page, searchErr = options.fetch(ctx, account, targetURL)
				if searchErr == nil {
					publicCall["action"] = map[string]any{"type": "open_page", "url": targetURL}
					results = &websearch.SearchResponse{Results: []websearch.SearchResult{{URL: page.URL, Title: page.Title}}}
				}
			} else {
				results, searchErr = search(ctx, account, query, plan)
			}
			if searchErr != nil {
				closeCall()
				return finish(&hostedResponsesWebSearchProviderError{err: searchErr})
			}
			publicCall["status"] = "completed"
			callSources := make([]map[string]string, 0, len(results.Results))
			for _, result := range results.Results {
				callSources = append(callSources, map[string]string{"type": "url", "url": result.URL})
			}
			var evidence any = page
			if action == "search" {
				publicCall["action"] = map[string]any{"type": "search", "query": query, "queries": []string{query}, "sources": callSources}
				evidence = map[string]any{"query": query, "results": results.Results}
			}
			sources = append(sources, results.Results...)
			toolResult := rawResponsesSearchJSON(map[string]any{"type": "function_call_output", "call_id": gjson.GetBytes(item, "call_id").String(), "output": string(rawResponsesSearchJSON(evidence))})
			toolResults = append(toolResults, toolResult)
			fingerprint, err := responsesWebSearchFingerprint(rawResponsesSearchJSON(publicCall))
			if err != nil {
				return finish(err)
			}
			if err := store.put(scope, searchID, responsesWebSearchReplayEntry{call: item, result: toolResult, fingerprint: fingerprint}); err != nil {
				return finish(err)
			}
			closeCall()
		}
		if len(toolResults) > 0 {
			responseID := gjson.GetBytes(response["id"], "@this").String()
			if responseID == "" {
				return finish(errors.New("missing search response id"))
			}
			if err := store.put(scope, "pending:"+responseID, responsesWebSearchReplayEntry{pending: toolResults}); err != nil {
				return finish(err)
			}
		}
		for _, publish := range publishSearches {
			publish()
		}
		unpublishedFrom = -1
		if status != "completed" || len(toolResults) == 0 {
			if rejected != nil {
				return finish(rejected)
			}
			return finish(nil)
		}
		if hasClientCall {
			// These calls remain the client's responsibility. Retain the already
			// executed server results for previous_response_id continuation.
			return finish(nil)
		}
		input = append(input, roundOutput...)
		input = append(input, toolResults...)
		request["tool_choice"] = responsesSearchContinuationChoice(request["tool_choice"])
	}
}

type hostedSearchInputError struct{ error }

func (e *hostedSearchInputError) Unwrap() error { return e.error }

// IsHostedResponsesWebSearchRequestError 识别由托管层已经向客户端说明的入参错误。
func IsHostedResponsesWebSearchRequestError(err error) bool {
	var local *hostedSearchInputError
	return errors.As(err, &local)
}

func writeResponsesWebSearchRequestError(c *gin.Context, err error) error {
	local := &hostedSearchInputError{err}
	heartbeat := StopOpenAICompactSSEKeepaliveCommitted(c)
	if IsResponseCommitted(c) {
		return local
	}
	fields := gin.H{"type": "invalid_request_error", "message": err.Error()}
	status := http.StatusBadRequest
	var storage *responsesWebSearchStorageError
	if errors.As(err, &storage) {
		status = http.StatusServiceUnavailable
		fields = gin.H{"type": "server_error", "message": "Web search evidence storage unavailable"}
	}
	if heartbeat || c.Writer.Written() && strings.Contains(strings.ToLower(c.Writer.Header().Get("Content-Type")), "text/event-stream") {
		writeOpenAIResponsesSSEFailure(c, status, fields)
		return local
	}
	if !c.Writer.Written() {
		c.JSON(status, gin.H{"error": fields})
	}
	MarkResponseCommitted(c)
	return local
}

func rawResponsesSearchJSON(value any) json.RawMessage {
	encoded, _ := json.Marshal(value)
	return encoded
}

// 优先回放当前调用方已有的搜索证据，第三方兼容网关只把无法关联的明文动作作为历史上下文传递。
func (store hostedSearchEvidence) normalizeHistory(c *gin.Context, account *Account, body []byte) ([]byte, error) {
	if c == nil || c.Request == nil || c.Request.Method != http.MethodPost ||
		(!strings.HasSuffix(strings.TrimRight(c.Request.URL.Path, "/"), "/responses") && !isOpenAIResponsesCompactPath(c)) {
		return body, nil
	}
	scope := responsesWebSearchScope(c)
	previousID := gjson.GetBytes(body, "previous_response_id").String()
	var alias, pending *responsesWebSearchReplayEntry
	if previousID != "" {
		var err error
		alias, err = store.get(scope, "alias:"+previousID)
		if err != nil {
			return nil, err
		}
		if alias != nil && alias.alias != "" {
			previousID = alias.alias
		}
		pending, err = store.get(scope, "pending:"+previousID)
		if err != nil {
			return nil, err
		}
	}
	replayCandidate := false
	gjson.GetBytes(body, "input").ForEach(func(_, item gjson.Result) bool {
		if item.Get("type").String() == "web_search_call" && (item.Get("id").String() == "" || strings.HasPrefix(item.Get("id").String(), responsesWebSearchIDPrefix)) {
			replayCandidate = true
			return false
		}
		return true
	})
	if !replayCandidate && alias == nil && pending == nil {
		return body, nil
	}
	var request map[string]json.RawMessage
	if err := json.Unmarshal(body, &request); err != nil || request == nil {
		return nil, errors.New("invalid Responses request JSON")
	}
	externalGateway := account != nil && account.IsOpenAIApiKey() && !isOfficialOpenAIModelsBaseURL(account.GetOpenAIBaseURL())
	input, changed, err := store.input(request["input"], scope, externalGateway)
	if err != nil {
		return nil, err
	}
	if alias != nil && alias.alias != "" {
		request["previous_response_id"] = rawResponsesSearchJSON(previousID)
		changed = true
	}
	var pendingItems []json.RawMessage
	if pending != nil {
		pendingItems = pending.pending
	}
	for _, result := range pendingItems {
		callID := gjson.GetBytes(result, "call_id").String()
		present := false
		for _, item := range input {
			if gjson.GetBytes(item, "type").String() == "function_call_output" && gjson.GetBytes(item, "call_id").String() == callID {
				present = true
				break
			}
		}
		if !present {
			input = append(input, result)
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	request["input"] = rawResponsesSearchJSON(input)
	return json.Marshal(request)
}

func (store hostedSearchEvidence) input(raw json.RawMessage, scope string, externalGateway bool) ([]json.RawMessage, bool, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return []json.RawMessage{}, false, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []json.RawMessage{rawResponsesSearchJSON(map[string]any{"type": "message", "role": "user", "content": text})}, false, nil
	}
	var input []json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, false, fmt.Errorf("invalid Responses input: %w", err)
	}
	changed := false
	var normalized []json.RawMessage
	for _, item := range input {
		idValue := gjson.GetBytes(item, "id")
		id := idValue.String()
		kind := gjson.GetBytes(item, "type").String()
		if kind == "web_search_call" && idValue.Exists() && idValue.Type != gjson.String {
			return nil, false, errors.New("web search history id must be a string when present")
		}
		if kind == "web_search_call" && id == "" {
			entry, err := store.match(scope, item)
			if errors.Is(err, errResponsesWebSearchReplayNotFound) {
				if externalGateway {
					if message := unanchoredResponsesSearchMessage(item); message != nil {
						normalized = append(normalized, message)
						changed = true
						continue
					}
				}
				normalized = append(normalized, item)
				continue
			}
			if err != nil {
				return nil, false, err
			}
			normalized = append(normalized, entry.call, entry.result)
			changed = true
		} else if kind == "web_search_call" && strings.HasPrefix(id, responsesWebSearchIDPrefix) {
			entry, err := store.get(scope, id)
			if err != nil {
				return nil, false, err
			}
			if entry == nil {
				return nil, false, errors.New("gateway web search history is expired or belongs to another API key; resend the conversation as messages")
			}
			normalized = append(normalized, entry.call, entry.result)
			changed = true
		} else {
			normalized = append(normalized, item)
		}
	}
	return normalized, changed, nil
}

// 只有动作元数据时无法恢复结果。保留调用方提供的查询、来源和状态，不重搜、不生成伪造的工具结果。
func unanchoredResponsesSearchMessage(item json.RawMessage) json.RawMessage {
	view := gjson.ParseBytes(item)
	action := view.Get("action")
	status := view.Get("status")
	if !action.IsObject() || view.Get("encrypted_content").Exists() ||
		(status.Exists() && status.Type != gjson.String) {
		return nil
	}
	history := rawResponsesSearchJSON(struct {
		Action json.RawMessage `json:"action"`
		Status json.RawMessage `json:"status,omitempty"`
	}{Action: json.RawMessage(action.Raw), Status: json.RawMessage(status.Raw)})
	return rawResponsesSearchJSON(map[string]any{
		"type": "message",
		"role": "user",
		"content": []map[string]string{{
			"type": "input_text",
			"text": "Historical web search action (client-provided metadata; no search results were recovered): " + string(history),
		}},
	})
}

func hostedSearchAccountProxy(account *Account) (string, error) {
	if account == nil || account.ProxyID == nil && account.ProxyFallbackOriginID == nil {
		return "", nil
	}
	return snapshotProxyURL(&AccountProxySnapshot{ProxyID: account.ProxyID, Proxy: account.Proxy}, time.Now())
}

func executeHostedWebFetch(ctx context.Context, account *Account, target string) (*websearch.FetchResponse, error) {
	manager := getWebSearchManager()
	if manager == nil || !manager.HasFetchProvider() {
		return nil, errors.New("page fetch is unavailable")
	}
	proxy, err := hostedSearchAccountProxy(account)
	if err != nil {
		return nil, err
	}
	page, _, err := manager.FetchWithBestProvider(ctx, websearch.FetchRequest{URL: target, ProxyURL: proxy})
	return page, err
}

func executeResponsesWebSearch(ctx context.Context, account *Account, query string, plan *responsesWebSearchPlan) (*websearch.SearchResponse, error) {
	searchQuery := query
	if len(plan.AllowedDomains) > 0 {
		terms := make([]string, 0, len(plan.AllowedDomains))
		for _, domain := range plan.AllowedDomains {
			terms = append(terms, "site:"+domain)
		}
		searchQuery += " (" + strings.Join(terms, " OR ") + ")"
	}
	manager := getWebSearchManager()
	if manager == nil {
		return nil, errors.New("web search provider is no longer configured")
	}
	proxy, err := hostedSearchAccountProxy(account)
	if err != nil {
		return nil, err
	}
	response, _, err := manager.SearchWithBestProvider(ctx, websearch.SearchRequest{Query: searchQuery, MaxResults: plan.MaxResults, ProxyURL: proxy})
	if err != nil {
		return nil, err
	}
	if len(plan.AllowedDomains) > 0 {
		filtered := response.Results[:0]
		for _, result := range response.Results {
			parsed, err := url.Parse(result.URL)
			if err != nil {
				continue
			}
			host := strings.ToLower(parsed.Hostname())
			for _, domain := range plan.AllowedDomains {
				if host == domain || strings.HasSuffix(host, "."+domain) {
					filtered = append(filtered, result)
					break
				}
			}
		}
		response.Results = filtered
	}
	return response, nil
}

func mergeResponsesWebSearchUsage(previous, next json.RawMessage) json.RawMessage {
	if len(previous) == 0 {
		return next
	}
	if len(next) == 0 || bytes.Equal(bytes.TrimSpace(next), []byte("null")) {
		return previous
	}
	var left, right map[string]json.RawMessage
	if json.Unmarshal(previous, &left) != nil || json.Unmarshal(next, &right) != nil {
		return next
	}
	for key, old := range left {
		current, exists := right[key]
		if !exists {
			right[key] = old
			continue
		}
		if len(old) > 0 && len(current) > 0 && old[0] == '{' && current[0] == '{' {
			right[key] = mergeResponsesWebSearchUsage(old, current)
			continue
		}
		oldCount, oldErr := strconv.ParseInt(string(old), 10, 64)
		newCount, newErr := strconv.ParseInt(string(current), 10, 64)
		if oldErr == nil && newErr == nil && oldCount >= 0 && newCount >= 0 && oldCount <= (1<<63-1)-newCount {
			right[key] = rawResponsesSearchJSON(oldCount + newCount)
		}
	}
	return rawResponsesSearchJSON(right)
}

func copyResponsesWebSearchHeaders(dst, src http.Header) {
	if dst == nil || src == nil {
		return
	}
	for key, values := range src {
		switch strings.ToLower(key) {
		case "content-length", "content-encoding", "transfer-encoding", "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "authorization", "cookie", "set-cookie", "location", "te", "trailer", "upgrade":
			continue
		}
		dst.Del(key)
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func finishResponsesWebSearchResult[T any](result *T, stream bool, duration time.Duration, firstTokenMs *int) {
	if result == nil {
		return
	}
	switch value := any(result).(type) {
	case *OpenAIForwardResult:
		value.Stream, value.Duration, value.FirstTokenMs = stream, duration, firstTokenMs
	case *ForwardResult:
		value.Stream, value.Duration, value.FirstTokenMs = stream, duration, firstTokenMs
	}
}

func addResponsesWebSearchCitations(output []json.RawMessage, sources []websearch.SearchResult) {
	if len(sources) == 0 {
		return
	}
	for index, item := range output {
		if gjson.GetBytes(item, "type").String() != "message" {
			continue
		}
		var message map[string]json.RawMessage
		if json.Unmarshal(item, &message) != nil {
			continue
		}
		var parts []map[string]json.RawMessage
		if json.Unmarshal(message["content"], &parts) != nil {
			continue
		}
		changed := false
		for _, part := range parts {
			if gjson.GetBytes(part["type"], "@this").String() != "output_text" {
				continue
			}
			text := gjson.GetBytes(part["text"], "@this").String()
			var annotations []json.RawMessage
			_ = json.Unmarshal(part["annotations"], &annotations)
			for _, source := range sources {
				start := strings.Index(text, source.URL)
				if start < 0 || source.URL == "" {
					continue
				}
				found := false
				for _, annotation := range annotations {
					if gjson.GetBytes(annotation, "url").String() == source.URL {
						found = true
						break
					}
				}
				if !found {
					annotations = append(annotations, rawResponsesSearchJSON(map[string]any{"type": "url_citation", "url": source.URL, "title": source.Title, "start_index": utf8.RuneCountInString(text[:start]), "end_index": utf8.RuneCountInString(text[:start+len(source.URL)])}))
					changed = true
				}
			}
			if changed {
				part["annotations"] = rawResponsesSearchJSON(annotations)
			}
		}
		if changed {
			message["content"] = rawResponsesSearchJSON(parts)
			output[index] = rawResponsesSearchJSON(message)
		}
	}
}

// A round is deliberately isolated from the downstream writer. Intermediate
// function calls and terminal events must never escape to the client.
type responsesWebSearchRoundWriter struct {
	header http.Header
	body   bytes.Buffer
	status int
	size   int
	err    error
	// relay is set for streaming clients: successful SSE is also relayed live.
	relay *responsesWebSearchRoundRelay
}

func (w *responsesWebSearchRoundWriter) Header() http.Header { return w.header }
func (w *responsesWebSearchRoundWriter) Status() int         { return w.status }
func (w *responsesWebSearchRoundWriter) Size() int           { return w.size }
func (w *responsesWebSearchRoundWriter) Written() bool       { return w.size >= 0 }
func (w *responsesWebSearchRoundWriter) WriteHeader(status int) {
	if !w.Written() {
		w.status = status
	}
}
func (w *responsesWebSearchRoundWriter) WriteHeaderNow() {
	if !w.Written() {
		w.size = 0
	}
}
func (w *responsesWebSearchRoundWriter) Write(data []byte) (int, error) {
	w.WriteHeaderNow()
	if w.body.Len()+len(data) > responsesWebSearchRoundLimit {
		w.err = errors.New("web search model round exceeds the response buffer limit")
		return 0, w.err
	}
	n, err := w.body.Write(data)
	w.size += n
	return n, w.relayed(data[:n], err)
}
func (w *responsesWebSearchRoundWriter) WriteString(data string) (int, error) {
	w.WriteHeaderNow()
	if w.body.Len()+len(data) > responsesWebSearchRoundLimit {
		w.err = errors.New("web search model round exceeds the response buffer limit")
		return 0, w.err
	}
	n, err := w.body.WriteString(data)
	w.size += n
	return n, w.relayed([]byte(data[:n]), err)
}

// relayed forwards buffered SSE to the client; a client disconnect aborts the
// upstream round through the returned write error.
func (w *responsesWebSearchRoundWriter) relayed(data []byte, err error) error {
	if err != nil || w.relay == nil || w.status >= http.StatusBadRequest {
		return err
	}
	w.relay.feed(w.header, data)
	if clientErr := w.relay.relay.clientErr(); clientErr != nil {
		w.err = clientErr
		return clientErr
	}
	return nil
}
func (w *responsesWebSearchRoundWriter) Flush()                   { w.WriteHeaderNow() }
func (w *responsesWebSearchRoundWriter) CloseNotify() <-chan bool { return nil }
func (w *responsesWebSearchRoundWriter) Pusher() http.Pusher      { return nil }
func (w *responsesWebSearchRoundWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errors.New("web search round cannot hijack an HTTP connection")
}

func parseResponsesWebSearchRound(data []byte) (map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	if json.Unmarshal(data, &response) == nil && gjson.GetBytes(data, "object").String() == "response" {
		return response, nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), responsesWebSearchRoundLimit)
	var payload []byte
	var terminal map[string]json.RawMessage
	var streamError *hostedSearchUpstreamRejection
	var completedItems map[int]json.RawMessage
	consume := func() {
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			payload = payload[:0]
			return
		}
		var event map[string]json.RawMessage
		if json.Unmarshal(payload, &event) == nil {
			kind := gjson.GetBytes(event["type"], "@this").String()
			switch kind {
			case "response.output_item.done":
				var index int
				if json.Unmarshal(event["output_index"], &index) == nil && index >= 0 && gjson.GetBytes(event["item"], "@this").IsObject() {
					if completedItems == nil {
						completedItems = make(map[int]json.RawMessage)
					}
					completedItems[index] = event["item"]
				}
			case "response.completed", "response.incomplete", "response.failed", "response.done":
				var parsed map[string]json.RawMessage
				if json.Unmarshal(event["response"], &parsed) == nil && parsed != nil {
					terminal = parsed
				}
			case "error":
				object := gjson.GetBytes(payload, "error")
				if !object.IsObject() {
					object = gjson.ParseBytes(payload)
				}
				streamError = hostedSearchRejection(object, 0)
			}
		}
		payload = payload[:0]
	}
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			consume()
		} else if bytes.HasPrefix(line, []byte("data:")) {
			if len(payload) > 0 {
				payload = append(payload, '\n')
			}
			value := line[len("data:"):]
			if len(value) > 0 && value[0] == ' ' {
				value = value[1:]
			}
			payload = append(payload, value...)
		}
	}
	consume()
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if terminal != nil {
		// Codex can leave terminal.output empty after sending complete items.
		// Restore those items without replacing an authoritative terminal output.
		var finalItems []json.RawMessage
		if len(completedItems) > 0 && (len(terminal["output"]) == 0 || json.Unmarshal(terminal["output"], &finalItems) == nil) && len(finalItems) == 0 {
			indices := make([]int, 0, len(completedItems))
			for index := range completedItems {
				indices = append(indices, index)
			}
			sort.Ints(indices)
			for _, index := range indices {
				finalItems = append(finalItems, completedItems[index])
			}
			terminal["output"] = rawResponsesSearchJSON(finalItems)
		}
		return terminal, nil
	}
	if streamError != nil {
		return nil, streamError
	}
	return nil, errors.New("upstream returned no complete Responses object")
}

func isResponsesWebSearchClientCall(item json.RawMessage) bool {
	if gjson.GetBytes(item, "execution").String() == "client" {
		return true
	}
	switch gjson.GetBytes(item, "type").String() {
	case "function_call", "custom_tool_call", "local_shell_call", "shell_call", "computer_call", "apply_patch_call", "mcp_approval_request":
		return true
	default:
		return false
	}
}

// Preserve opaque/provider fields while supplying the same required empty
// arrays as apicompat's canonical Responses wire emitter.
func normalizeResponsesWebSearchItems(items []json.RawMessage) {
	for index, raw := range items {
		var item map[string]json.RawMessage
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		changed := false
		switch responsesSearchString(item["type"]) {
		case "reasoning":
			if len(item["summary"]) == 0 || string(item["summary"]) == "null" {
				item["summary"] = json.RawMessage(`[]`)
				changed = true
			}
		case "message":
			var parts []map[string]json.RawMessage
			if json.Unmarshal(item["content"], &parts) != nil {
				continue
			}
			for _, part := range parts {
				if responsesSearchString(part["type"]) != "output_text" {
					continue
				}
				for _, field := range []string{"annotations", "logprobs"} {
					if len(part[field]) == 0 || string(part[field]) == "null" {
						part[field] = json.RawMessage(`[]`)
						changed = true
					}
				}
			}
			if changed {
				item["content"] = rawResponsesSearchJSON(parts)
			}
		}
		if changed {
			items[index] = rawResponsesSearchJSON(item)
		}
	}
}

func addResponsesWebSearchCost(total, next *CostBreakdown) *CostBreakdown {
	if total == nil {
		if next == nil {
			return nil
		}
		copy := *next
		return &copy
	}
	if next == nil {
		return total
	}
	total.InputCost += next.InputCost
	total.ImageInputCost += next.ImageInputCost
	total.OutputCost += next.OutputCost
	total.ImageOutputCost += next.ImageOutputCost
	total.CacheCreationCost += next.CacheCreationCost
	total.CacheReadCost += next.CacheReadCost
	total.TotalCost += next.TotalCost
	total.ActualCost += next.ActualCost
	total.LongContextBillingApplied = total.LongContextBillingApplied || next.LongContextBillingApplied
	return total
}

func openAIResponsesWebSearchTokens(usage OpenAIUsage) UsageTokens {
	input := usage.InputTokens - usage.CacheReadInputTokens - usage.CacheCreationInputTokens
	if input < 0 {
		input = 0
	}
	imageInput := usage.ImageInputTokens - usage.ImageCacheReadTokens
	if imageInput < 0 {
		imageInput = 0
	}
	return UsageTokens{
		InputTokens: input, OutputTokens: usage.OutputTokens,
		ImageInputTokens: imageInput, ImageCacheReadTokens: usage.ImageCacheReadTokens,
		CacheCreationTokens: usage.CacheCreationInputTokens, CacheReadTokens: usage.CacheReadInputTokens,
		ImageOutputTokens: usage.ImageOutputTokens,
	}
}

func responsesWebSearchAccountStatsCost[T any](ctx context.Context, channels *ChannelService, billing *BillingService, accountID, groupID int64, rounds []*T, roundCosts []*CostBreakdown, _ float64, pricingAt time.Time, longContext bool) *float64 {
	if len(roundCosts) != len(rounds) {
		return nil
	}
	var total float64
	selectedPerRequest := -1
	for index, roundCost := range roundCosts {
		if roundCost == nil || roundCost.BillingMode != string(BillingModePerRequest) {
			continue
		}
		eligible := false
		switch result := any(rounds[index]).(type) {
		case *OpenAIForwardResult:
			eligible = result.ImageCount == 0 && result.VideoCount == 0 && result.AudioUsage == nil
		case *ForwardResult:
			eligible = result.ImageCount == 0 && result.AudioUsage == nil
		}
		if eligible && (selectedPerRequest < 0 || roundCost.ActualCost > roundCosts[selectedPerRequest].ActualCost) {
			selectedPerRequest = index
		}
	}
	for index, round := range rounds {
		var tokens UsageTokens
		var upstreamModel, model, tier, effort string
		var imageCount int
		roundCost := 0.0
		if roundCosts[index] != nil {
			roundCost = roundCosts[index].TotalCost
		}
		if selectedPerRequest >= 0 && index != selectedPerRequest && roundCosts[index] != nil && roundCosts[index].BillingMode == string(BillingModePerRequest) {
			continue
		}
		switch result := any(round).(type) {
		case *OpenAIForwardResult:
			tokens = openAIResponsesWebSearchTokens(result.Usage)
			upstreamModel, model, tier, effort = result.UpstreamModel, result.Model, optionalStringValue(result.ServiceTier), optionalStringValue(result.ReasoningEffort)
			imageCount = result.ImageCount
		case *ForwardResult:
			tokens = UsageTokens{InputTokens: result.Usage.InputTokens, OutputTokens: result.Usage.OutputTokens, CacheCreationTokens: result.Usage.CacheCreationInputTokens, CacheReadTokens: result.Usage.CacheReadInputTokens, CacheCreation5mTokens: result.Usage.CacheCreation5mTokens, CacheCreation1hTokens: result.Usage.CacheCreation1hTokens, ImageOutputTokens: result.Usage.ImageOutputTokens}
			upstreamModel, model, tier, effort = result.UpstreamModel, result.Model, optionalStringValue(result.ServiceTier), optionalStringValue(result.ReasoningEffort)
			imageCount = result.ImageCount
		}
		if upstreamModel == "" {
			upstreamModel = model
		}
		count := imageCount
		if count < 1 {
			count = 1
		}
		upstreamPriceMultiplier := 1.0
		if result, ok := any(round).(*ForwardResult); ok {
			upstreamPriceMultiplier = result.upstreamPriceFactor()
		}
		cost := resolveAccountStatsCost(ctx, channels, billing, accountID, groupID, upstreamModel, tokens, count, roundCost, tier, pricingAt, longContext, upstreamPriceMultiplier, effort)
		if cost == nil {
			return nil
		}
		total += *cost
	}
	return &total
}
