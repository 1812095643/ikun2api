package service

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func claudeRetryForbidden(account *Account, headers http.Header) bool {
	return IsClaudeOAuthSchedulingAccount(account) && strings.EqualFold(strings.TrimSpace(getHeaderRaw(headers, "x-should-retry")), "false")
}

func claude400Reason(body []byte) string {
	message := strings.ToLower(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	switch {
	case strings.Contains(message, "organization has been disabled"),
		strings.Contains(message, "identity verification is required"),
		strings.Contains(message, "credit balance is too low"):
		return "claude_account_rejected"
	case strings.Contains(message, "content policy"), strings.Contains(message, "usage policy"):
		return "claude_policy_rejected"
	case strings.Contains(message, "signature"), strings.Contains(message, "tool_result"), strings.Contains(message, "tool_use"):
		return "claude_history_format"
	case strings.Contains(message, "max_tokens"), strings.Contains(message, "temperature"), strings.Contains(message, "top_k"),
		strings.Contains(message, "top_p"), strings.Contains(message, "tool_choice"), strings.Contains(message, "not supported"),
		strings.Contains(message, "extra inputs"), strings.Contains(message, "thinking"), strings.Contains(message, "prefill"):
		return "claude_incompatible_parameter"
	default:
		return "claude_bad_request"
	}
}

// 400 通常直接写回而不是返回切换错误，仍需在每种协议的尝试日志中记录作用域。
func claudeRequestError(c *gin.Context, account *Account, resp *http.Response, body []byte) (scope, reason string) {
	if !IsClaudeOAuthSchedulingAccount(account) || resp.StatusCode != http.StatusBadRequest {
		return "", ""
	}
	f := claudeOAuthFailure(account, resp.StatusCode, resp.Header, body, "")
	if !f.ShouldRetryNextAccount() {
		f.WriteClaudeRetryHints(c)
	}
	return string(f.Scope), string(f.Reason)
}

// 在四条转发路径使用相同的错误作用域；只收紧已有切换规则，不增设额外重试。
func claudeOAuthFailure(account *Account, status int, headers http.Header, body []byte, model string) *UpstreamFailoverError {
	failure := &UpstreamFailoverError{
		StatusCode: status, ResponseBody: body, ResponseHeaders: headers.Clone(),
		Scope: GatewayFailureScopeAccount,
	}
	now := time.Now()
	if retryAt, ok := anthropic429RetryAfter(headers, now); ok {
		failure.UpstreamRetryAfter = retryAt.Sub(now)
	}
	switch status {
	case http.StatusBadRequest:
		failure.Reason = GatewayFailureReason(claude400Reason(body))
		if failure.Reason != "claude_account_rejected" {
			failure.Scope = GatewayFailureScopeRequest
			failure.NextAccountAction = NextAccountStop
		}
	case http.StatusUnauthorized:
		failure.Reason = "claude_authentication"
	case http.StatusForbidden:
		failure.Reason = "claude_permission_denied"
		if claude400Reason(body) == "claude_policy_rejected" {
			failure.Scope, failure.Reason = GatewayFailureScopeRequest, "claude_policy_rejected"
		}
		failure.NextAccountAction = NextAccountStop
	case http.StatusTooManyRequests:
		failure.NextAccountAction = NextAccountStop
		switch {
		case claudeCreditsRequired(body):
			failure.Scope, failure.Reason = "model", "claude_credits_required"
			failure.ClientMessage = "该模型需要额外额度，请检查可用额度。"
			if isClaudeFable51(claudeCreditModel(model, body)) {
				failure.Reason = claudeFableCredits
				if failure.UpstreamRetryAfter < claudeFablePause {
					failure.UpstreamRetryAfter = claudeFablePause
				}
				failure.ClientMessage = "该模型需要额外额度，暂时停止调用，请稍后再试。"
			}
		case isAnthropicFableModel(model) && (isAnthropicWindowRejected(headers, "7d_oi") || isAnthropicWindowExceeded(headers, "7d_oi")):
			failure.Scope, failure.Reason = "model", claudeModelWindow
			failure.ClientMessage = "该模型的专属额度已用尽，请等待额度恢复。"
		case claudeExhaustedWindow(account, headers, now) != nil:
			failure.Reason = claudeSharedWindow
			failure.ClientMessage = "上游订阅额度已用尽，请等待额度恢复。"
			failure.NextAccountAction = NextAccountRetry
		case claudeGenericRateLimit(body):
			failure.Reason = claudeGeneric429
			failure.ClientMessage = "上游暂时限流，请稍后再试。"
		default:
			failure.Reason = "claude_unclassified_429"
			failure.ClientMessage = "上游返回 429，未明确额度状态，请稍后再试。"
		}
	case http.StatusServiceUnavailable:
		failure.Scope, failure.Reason = GatewayFailureScopeProvider, "claude_service_unavailable"
	case 529:
		failure.Scope, failure.Reason = GatewayFailureScopeProvider, "claude_overloaded"
	default:
		failure.Scope, failure.Reason = GatewayFailureScopeProvider, "claude_upstream_error"
	}
	if claudeRetryForbidden(account, headers) || (failure.Scope == GatewayFailureScopeProvider && failure.UpstreamRetryAfter > 0) {
		failure.NextAccountAction = NextAccountStop
	}
	return failure
}

// 只转发经解析的等待时长和禁止重试信号，不能把上游内部响应头整包透传。
func (e *UpstreamFailoverError) WriteClaudeRetryHints(c *gin.Context) {
	if e == nil || c == nil || c.Writer.Written() || !strings.HasPrefix(string(e.Reason), "claude_") {
		return
	}
	if strings.EqualFold(strings.TrimSpace(getHeaderRaw(e.ResponseHeaders, "x-should-retry")), "false") {
		c.Header("x-should-retry", "false")
	}
	if e.UpstreamRetryAfter > 0 {
		seconds := (e.UpstreamRetryAfter + time.Second - 1) / time.Second
		c.Header("Retry-After", strconv.FormatInt(int64(seconds), 10))
	}
}

// 记录原始状态、脱敏信息及决策，不将模型额度错归为账号限流。
func (s *GatewayService) handleClaudeOAuthFailure(ctx context.Context, c *gin.Context, account *Account, status int, headers http.Header, body []byte, model, kind string) *UpstreamFailoverError {
	failure := claudeOAuthFailure(account, status, headers, body, model)
	if kind == "stream_error" {
		failure.NextAccountAction = NextAccountStop
	}
	if failure.Reason == claudeSharedWindow {
		ctx = WithOpsAccountLimitTracking(ctx)
	}
	// HTTP 200 流内的限流帧只用于终止请求，不能冒充一次 HTTP 429 增加账号计数。
	safeguardHit := MarkClaudeSafeguardError(c, claudeAccountPlatform(account), status, body, nil)
	if safeguardHit {
		failure.NextAccountAction = NextAccountStop
		failure.Scope, failure.Reason = GatewayFailureScopeRequest, "claude_policy_rejected"
	}
	if !safeguardHit && s.rateLimitService != nil && (kind != "stream_error" || failure.Reason == claudeFableCredits || failure.Reason == claudeModelWindow || failure.Reason == claudeSharedWindow) {
		s.rateLimitService.HandleUpstreamError(ctx, account, status, headers, body, model)
	}
	// 只有账号确实进入冷却，才可使用原有的那一次备用调度机会。
	if failure.Reason == claudeSharedWindow && !OpsAccountLimitHandled(ctx, account.ID) {
		failure.NextAccountAction = NextAccountStop
	}
	if kind == "failover" && !failure.ShouldRetryNextAccount() {
		kind = "http_error"
	}
	event := OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		UpstreamStatusCode: status, UpstreamRequestID: getHeaderRaw(headers, "x-request-id"),
		Kind: kind, Scope: string(failure.Scope), Reason: string(failure.Reason),
		Message: sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(body)),
	}
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		event.Detail = truncateString(string(body), s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
	}
	appendOpsUpstreamError(c, event)
	slog.Info("Claude 上游错误处理", "account_id", account.ID, "model", model, "status", status, "reason", failure.Reason, "scope", failure.Scope, "allow_failover", failure.ShouldRetryNextAccount())
	return failure
}

func claudeStreamErrorStatus(body []byte) int {
	switch gjson.GetBytes(body, "error.type").String() {
	case "rate_limit_error", "credits_required":
		return http.StatusTooManyRequests
	case "invalid_request_error":
		return http.StatusBadRequest
	}
	if claudeCreditsRequired(body) {
		return http.StatusTooManyRequests
	}
	return 0
}
