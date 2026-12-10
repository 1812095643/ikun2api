package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

type claudeWebRequestIdentity struct {
	Context    string
	Definition string
	Logical    string
	Delivery   string
	Legacy     string
}

func prepareClaudeWebRequest(parsed *ParsedRequest) (*ParsedRequest, error) {
	if parsed == nil || parsed.Body == nil {
		return nil, &claudeweb.RequestError{Message: "Request body is required."}
	}
	// 复用 OAuth 出站前的隐私边界；在会话指纹和提示词生成前执行，避免旁路数据进入持久会话。
	body, err := sanitizeClaudePrivacyBody(parsed.Body.Bytes())
	if err != nil {
		return nil, &claudeweb.RequestError{Message: "Invalid request. Please check the request parameters.", Cause: err}
	}
	body = StripEmptyTextBlocks(body)
	body, err = stripClaudeWebCompactTranscript(body)
	if err != nil {
		return nil, &claudeweb.RequestError{Message: "Invalid request. Please check the request parameters.", Cause: err}
	}
	clean, err := parsed.CloneForBody(body)
	if err != nil {
		return nil, err
	}
	// CloneForBody 默认清理回调；这里仍是同一次转发，保留已有的并发释放契约。
	clean.OnUpstreamAccepted = parsed.OnUpstreamAccepted
	return clean, nil
}

// 网页不接收 max_tokens；生成身份与交付上限分开，流式和元数据变化不产生第二次生成。
func (s *ClaudeWebService) webRequestIdentity(raw []byte, history []json.RawMessage) (claudeWebRequestIdentity, error) {
	var envelope map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&envelope); err != nil {
		return claudeWebRequestIdentity{}, err
	}
	var legacyEnvelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &legacyEnvelope); err != nil {
		return claudeWebRequestIdentity{}, err
	}
	legacy := map[string]json.RawMessage{}
	for _, key := range []string{"model", "system", "tools", "tool_choice", "temperature", "top_p", "max_tokens", "stop_sequences", "thinking", "output_config", "output_format"} {
		if value := legacyEnvelope[key]; len(value) > 0 {
			legacy[key] = value
		}
	}
	legacyBytes, _ := json.Marshal(legacy)
	// cache_control 只影响本地展示，不改变网页会话的系统提示或工具目录。
	stripWebCacheControls(envelope["system"])
	stripWebCacheControls(envelope["tools"])
	hash := func(value any) string {
		encoded, _ := json.Marshal(value)
		return s.hash(encoded)
	}
	context := map[string]any{"model": envelope["model"], "system": envelope["system"]}
	definition := map[string]any{"system": envelope["system"], "tools": envelope["tools"]}
	generation := map[string]any{"messages": history}
	for _, key := range []string{"model", "system", "tools", "tool_choice", "temperature", "top_p", "stop_sequences", "thinking", "output_config", "output_format"} {
		if value, exists := envelope[key]; exists && value != nil {
			generation[key] = value
		}
	}
	logical := hash(generation)
	return claudeWebRequestIdentity{
		Context: hash(context), Definition: hash(definition), Logical: logical,
		Delivery: hash([]any{logical, envelope["max_tokens"]}), Legacy: s.hash(legacyBytes),
	}, nil
}

func stripWebCacheControls(value any) {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			stripWebCacheControls(item)
		}
	case map[string]any:
		delete(value, "cache_control")
		// 工具参数 Schema 中同名业务属性不能被当成缓存标记清掉。
		if nested, ok := value["content"]; ok {
			stripWebCacheControls(nested)
		}
	}
}

type claudeWebTurnError struct {
	status  int
	message string
}

func (e *claudeWebTurnError) Error() string { return e.message }

func (turn *claudeWebTurn) canRetryEmptyOutput(now time.Time) bool {
	return turn.State == "invalid_output" && turn.Error == claudeweb.ErrEmptyOutput.Error() && !turn.EmptyRetryUsed && turn.Cipher == "" && turn.Assistant != "" && turn.Expires.After(now)
}

func (turn *claudeWebTurn) canReplaceRejectedOutput() bool {
	return turn.State == "invalid_output" && turn.Cipher == "" && turn.Assistant != "" && turn.RecoveryHash != "" &&
		strings.HasPrefix(turn.Error, claudeweb.ToolArgumentsSchemaMismatch)
}

func (turn *claudeWebTurn) canReparseToolOutput(now time.Time) bool {
	return turn.State == "invalid_output" && turn.Error == claudeweb.ErrIncompleteToolOutput.Error() && turn.Cipher == "" && turn.Assistant != "" && turn.Expires.After(now)
}

func (turn *claudeWebTurn) canRecheckToolSchema(now time.Time) bool {
	return turn.State == "invalid_output" && strings.HasPrefix(turn.Error, claudeweb.ToolArgumentsSchemaMismatch) &&
		turn.RecoveryParent == "" && turn.RecoveryHash == "" && !turn.EmptyRetryUsed &&
		turn.Cipher == "" && turn.Assistant != "" && turn.Expires.After(now)
}

func claudeWebTerminalError(turn *claudeWebTurn) error {
	status := 0
	switch turn.State {
	case "invalid_output":
		status = 502
	case "parameter_rejected", "refused":
		status = 400
	}
	if status == 0 {
		return nil
	}
	message := turn.Error
	if message == "" {
		message = fmt.Sprintf("网页本轮已终止（%s），请检查原请求", turn.State)
	}
	return &claudeWebTurnError{status: status, message: message}
}

func claudeWebErrorType(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "authentication_error"
	case http.StatusForbidden:
		return "permission_error"
	case http.StatusNotFound:
		return "not_found_error"
	case http.StatusTooManyRequests:
		return "rate_limit_error"
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		return "invalid_request_error"
	case http.StatusRequestEntityTooLarge:
		return "request_too_large"
	case 529:
		return "overloaded_error"
	default:
		return "api_error"
	}
}

type claudeWebCooldown struct{ until time.Time }

func (*claudeWebCooldown) Error() string { return "The upstream rate limit is still active." }

func claudeWebRetryAfter(err error, now time.Time) int {
	var until time.Time
	var cooldown *claudeWebCooldown
	var upstream *claudeweb.CompletionError
	switch {
	case errors.As(err, &cooldown):
		until = cooldown.until
	case errors.As(err, &upstream) && upstream.StatusCode == http.StatusTooManyRequests:
		until = upstream.RetryAt
		if until.IsZero() {
			return max(0, upstream.RetryAfterSeconds)
		}
	}
	if !until.After(now) {
		return 0
	}
	return int(math.Ceil(until.Sub(now).Seconds()))
}

func setClaudeWebRetryAfter(c *gin.Context, err error) {
	if wait := claudeWebRetryAfter(err, time.Now()); wait > 0 && !c.Writer.Written() {
		c.Header("Retry-After", strconv.Itoa(min(wait, defaultRetryAfterMaxSeconds)))
	}
}

func claudeWebErrorStatus(err error, fallback int) int {
	if IsReasoningEffortPolicyDenied(err) {
		return http.StatusForbidden
	}
	var failover *claudeWebAccountSwitch
	if errors.As(err, &failover) {
		return failover.signal.StatusCode
	}
	var cooldown *claudeWebCooldown
	if errors.As(err, &cooldown) {
		return http.StatusTooManyRequests
	}
	if errors.Is(err, errClaudeWebQueueTimeout) || errors.Is(err, ErrProxyQuarantined) {
		return http.StatusServiceUnavailable
	}
	if errors.Is(err, claudeweb.ErrStreamIdleTimeout) || errors.Is(err, pkghttputil.ErrStreamResponseHeaderTimeout) {
		return http.StatusGatewayTimeout
	}
	if errors.Is(err, ErrClaudeWebDisabled) {
		return http.StatusServiceUnavailable
	}
	if errors.Is(err, errClaudeWebSessionClosed) || errors.Is(err, errClaudeWebSessionExpired) || errors.Is(err, ErrClaudeWebAccountChanged) || errors.Is(err, errClaudeWebHistoryConflict) || errors.Is(err, errClaudeWebTurnNotVisible) {
		return http.StatusConflict
	}
	var state *claudeWebTurnError
	if errors.As(err, &state) {
		return state.status
	}
	var upstream *claudeweb.CompletionError
	if errors.As(err, &upstream) && upstream.StatusCode >= 400 {
		return upstream.StatusCode
	}
	var refusal *claudeweb.UpstreamRefusalError
	var request *claudeweb.RequestError
	if errors.Is(err, claudeweb.ErrUnsupportedWebParameter) || errors.As(err, &refusal) || errors.As(err, &request) {
		return 400
	}
	return fallback
}

func claudeWebClientMessage(status int, err error) string {
	switch {
	case errors.Is(err, errClaudeWebCompactionSuperseded):
		return "This summary has been superseded. Retry with the current conversation history."
	case errors.Is(err, errClaudeWebSessionExpired):
		return "This conversation expired. Retry with your message history."
	case errors.Is(err, errClaudeWebSessionClosed):
		return "This conversation has been closed. Start a new conversation to continue."
	case errors.Is(err, errClaudeWebAmbiguousHistory):
		return "More than one conversation matches these messages. Send the original session ID to continue."
	case errors.Is(err, errClaudeWebReplayExpired):
		return "The saved response has expired. Send a new message in this conversation to continue."
	case errors.Is(err, errClaudeWebQueueTimeout):
		return "This conversation is busy. Retry the same request after a short delay."
	case errors.Is(err, errClaudeWebTurnNotVisible):
		return "The previous response is still being verified. Retry the original request in this conversation."
	case errors.Is(err, errClaudeWebHistoryConflict):
		return "The supplied history could not be verified. Resend the original messages in this conversation."
	}
	var parameter *claudeweb.RequestError
	if IsReasoningEffortPolicyDenied(err) {
		return err.Error()
	}
	if errors.As(err, &parameter) {
		return parameter.Error()
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "Invalid request. Please check the request parameters."
	case http.StatusUnauthorized:
		return "Upstream authentication failed."
	case http.StatusForbidden:
		return "Upstream access denied."
	case http.StatusNotFound:
		return "The requested resource was not found."
	case http.StatusConflict:
		return "Please retry the original request in this conversation."
	case http.StatusRequestEntityTooLarge:
		return "Request exceeds the maximum allowed size."
	case http.StatusTooManyRequests:
		return "Rate limit exceeded. Please retry later."
	case 529:
		return "Upstream is temporarily overloaded. Please retry later."
	case http.StatusGatewayTimeout:
		return "Upstream request timed out."
	case http.StatusServiceUnavailable:
		return "Service temporarily unavailable. Please retry later."
	default:
		return "Upstream request failed."
	}
}

func ClaudeWebClientError(status int, err error) (int, string, string) {
	status = claudeWebErrorStatus(err, status)
	return status, claudeWebErrorType(status), claudeWebClientMessage(status, err)
}

func claudeWebLockIdentity(binding *claudeWebBinding) string {
	if binding.Client != "" {
		// 首轮建好数据库绑定后仍使用同一把锁，不能由 scope/client 改成会话主键。
		return binding.Scope + ":" + binding.Client
	}
	return binding.ID
}

func (binding *claudeWebBinding) sourceRequest(fallback *ParsedRequest) *ParsedRequest {
	if binding.Source != nil {
		return binding.Source
	}
	return fallback
}

func claudeWebBillingPayloadHash(result *ForwardResult, account *Account, payloadHash string) string {
	if result != nil && account != nil && account.IsClaudeWeb() && strings.HasPrefix(result.RequestID, "claude_web:") {
		// 轮次 ID 来自持久检查点；切流式、重排 JSON 或接管输出上限不能造成账本指纹冲突。
		return result.RequestID
	}
	return payloadHash
}
