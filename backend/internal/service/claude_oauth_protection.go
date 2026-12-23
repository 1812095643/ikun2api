package service

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const (
	claudeFable51      = "claude-fable-5-1"
	claudeFablePause   = 30 * time.Minute
	claudeGeneric429   = "claude_rate_limit"
	claudeFableCredits = "claude_fable_51_credits_required"
	claudeSharedWindow = "claude_quota_exhausted"
	claudeModelWindow  = "claude_fable_window"
)

type claudeOAuthLimitCache interface {
	RecordClaudeOAuth429(context.Context, int64, string, time.Duration) (int, error)
	PauseClaudeFable51(context.Context, time.Duration) error
	ClaudeFable51PauseTTL(context.Context) (time.Duration, error)
}

type claude429Policy struct {
	threshold        int
	window, cooldown time.Duration
}

// ClaudeOAuthProtectionSettings 是管理端可查看的 Claude OAuth 防护摘要。
// 只包含策略参数，不包含账号凭据、请求正文或上游返回内容。
type ClaudeOAuthProtectionSettings struct {
	Applicable            bool   `json:"applicable"`
	Threshold             int    `json:"threshold"`
	WindowMinutes         int    `json:"window_minutes"`
	CooldownMinutes       int    `json:"cooldown_minutes"`
	SessionLimitEnabled   bool   `json:"session_limit_enabled"`
	MaxSessions           int    `json:"max_sessions"`
	SessionIdleTimeoutMin int    `json:"session_idle_timeout_minutes"`
	RPMEnabled            bool   `json:"rpm_enabled"`
	BaseRPM               int    `json:"base_rpm"`
	RPMStrategy           string `json:"rpm_strategy"`
	RPMStickyBuffer       int    `json:"rpm_sticky_buffer"`
}

func claude429Settings(account *Account) claude429Policy {
	value := func(key string, fallback, upper int) int {
		n := parseExtraInt(account.Extra[key])
		if n < 1 || n > upper {
			return fallback
		}
		return n
	}
	return claude429Policy{
		threshold: value("claude_429_threshold", 2, 10),
		window:    time.Duration(value("claude_429_window_minutes", 5, 60)) * time.Minute,
		cooldown:  time.Duration(value("claude_429_cooldown_minutes", 5, 120)) * time.Minute,
	}
}

// GetClaudeOAuthProtectionSettings 返回单个账号当前使用的 429 防护参数。
func GetClaudeOAuthProtectionSettings(account *Account) ClaudeOAuthProtectionSettings {
	if !IsClaudeOAuthSchedulingAccount(account) {
		return ClaudeOAuthProtectionSettings{}
	}
	policy := claude429Settings(account)
	settings := ClaudeOAuthProtectionSettings{
		Applicable: true, Threshold: policy.threshold, WindowMinutes: int(policy.window / time.Minute), CooldownMinutes: int(policy.cooldown / time.Minute),
		MaxSessions: account.GetMaxSessions(), SessionIdleTimeoutMin: account.GetSessionIdleTimeoutMinutes(), BaseRPM: account.GetBaseRPM(),
	}
	settings.SessionLimitEnabled = settings.MaxSessions > 0
	settings.RPMEnabled = settings.BaseRPM > 0
	if settings.RPMEnabled {
		settings.RPMStrategy = account.GetRPMStrategy()
		settings.RPMStickyBuffer = account.GetRPMStickyBuffer()
	}
	return settings
}

type claude429Hit struct {
	id string
	at time.Time
}

type claudeOAuthProtection struct {
	fableUntil atomic.Int64
	mu         sync.Mutex
	recent     map[int64][]claude429Hit
}

// Redis 不可用时仍在进程内保护；限制条目数量，避免故障时缓存无限增长。
func (p *claudeOAuthProtection) recordLocal(id int64, requestID string, now time.Time, window time.Duration) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.recent == nil {
		p.recent = make(map[int64][]claude429Hit)
	}
	hits := p.recent[id]
	if len(hits) == 0 && len(p.recent) >= 4096 {
		for key := range p.recent {
			delete(p.recent, key)
			break
		}
	}
	cutoff := now.Add(-window)
	for len(hits) > 0 && !hits[0].at.After(cutoff) {
		hits = hits[1:]
	}
	for _, hit := range hits {
		if hit.id == requestID {
			return 0
		}
	}
	if len(hits) == 10 {
		hits = hits[1:]
	}
	hits = append(hits, claude429Hit{requestID, now})
	p.recent[id] = hits
	return len(hits)
}

func (s *RateLimitService) recordClaude429(ctx context.Context, accountID int64, now time.Time, window time.Duration) int {
	// ClientRequestID 在网关入口生成。不要采用可由外部请求头复用的 X-Request-ID。
	id, _ := ctx.Value(ctxkey.ClientRequestID).(string)
	if id == "" {
		id = uuid.NewString()
	}
	if cache, ok := s.tempUnschedCache.(claudeOAuthLimitCache); ok {
		count, err := cache.RecordClaudeOAuth429(ctx, accountID, id, window)
		if err == nil {
			return count
		}
		slog.Warn("Claude 普通限流计数暂时使用本机缓存", "account_id", accountID, "error", err)
	}
	return s.claudeGuard.recordLocal(accountID, id, now, window)
}

func isClaudeFable51(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	model = strings.TrimPrefix(model, "anthropic/")
	model = strings.TrimSuffix(strings.TrimSuffix(model, "[1m]"), "-thinking")
	return model == claudeFable51 || model == "claude-fable-5.1"
}

func claudeCreditsRequired(body []byte) bool {
	for _, key := range []string{"error.details.error_code", "error.code", "error.error_code", "error.type", "code", "error_code"} {
		if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, key).String()), "credits_required") {
			return true
		}
	}
	message := strings.TrimSpace(extractUpstreamErrorMessage(body))
	if message == "" {
		message = strings.TrimSpace(string(body))
	}
	return strings.EqualFold(message, "credits_required") || strings.EqualFold(strings.TrimSuffix(message, "."), "Usage credits are required for this model")
}

func claudeCreditModel(model string, body []byte) string {
	// 实际发往上游的模型优先；不能让错误正文把其他模型的请求变成全池暂停。
	if strings.TrimSpace(model) != "" {
		return model
	}
	return gjson.GetBytes(body, "error.details.model").String()
}

func (s *RateLimitService) pauseClaudeFable51(ctx context.Context, account *Account, now time.Time) {
	until := now.Add(claudeFablePause)
	s.claudeGuard.fableUntil.Store(until.UnixMilli())
	if cache, ok := s.tempUnschedCache.(claudeOAuthLimitCache); ok {
		if err := cache.PauseClaudeFable51(ctx, claudeFablePause); err != nil {
			slog.Warn("Claude Fable 5.1 暂停仅在本机生效", "account_id", account.ID, "error", err)
		}
	}
	slog.Warn("Claude Fable 5.1 需要额外额度，暂停 OAuth 池该模型", "account_id", account.ID, "until", until)
}

// 在模型映射完成、取凭据之前检查一次。不遍历账号写库，也不把本地拒绝再次计成上游 429。
func (s *GatewayService) claudeModelPaused(ctx context.Context, account *Account, model string) *UpstreamFailoverError {
	if !IsClaudeOAuthSchedulingAccount(account) || !isClaudeFable51(model) || s.rateLimitService == nil {
		return nil
	}
	limits := s.rateLimitService
	now := time.Now()
	remaining := time.UnixMilli(limits.claudeGuard.fableUntil.Load()).Sub(now)
	if remaining <= 0 {
		if cache, ok := limits.tempUnschedCache.(claudeOAuthLimitCache); ok {
			ttl, err := cache.ClaudeFable51PauseTTL(ctx)
			if err != nil {
				slog.Warn("Claude Fable 5.1 暂停状态读取异常", "error", err)
			} else if ttl > 0 {
				remaining = min(ttl, claudeFablePause)
				limits.claudeGuard.fableUntil.Store(now.Add(remaining).UnixMilli())
			}
		}
	}
	if remaining <= 0 {
		return nil
	}
	return &UpstreamFailoverError{
		StatusCode: http.StatusTooManyRequests, Scope: "model", Reason: claudeFableCredits,
		NextAccountAction: NextAccountStop, UpstreamRetryAfter: remaining,
		ClientMessage: "该模型需要额外额度，暂时停止调用，请稍后再试。",
	}
}

// 仅有重置时间不能证明已用尽。优先采用本次上游明确信号，缺失时才看仍处于有效窗口的用量快照。
func claudeExhaustedWindow(account *Account, headers http.Header, now time.Time) *anthropicWindowLimit {
	var limit *anthropicWindowLimit
	for _, window := range []string{"5h", "7d"} {
		if !isAnthropicWindowRejected(headers, window) && !isAnthropicWindowExceeded(headers, window) {
			continue
		}
		reset, ok := parseAnthropicWindowReset(headers, window, now)
		if !ok {
			reset, ok = parseAnthropicAggregateReset(headers, now)
		}
		if !ok {
			reset = now.Add(claude429Settings(account).cooldown)
		}
		if limit == nil || limit.resetAt.Before(reset) {
			limit = &anthropicWindowLimit{window, reset, "anthropic_" + window + "_window_exhausted"}
		}
	}
	for _, candidate := range anthropicThresholdCandidates(account) {
		prefix := "anthropic-ratelimit-unified-" + candidate.window + "-"
		if getHeaderRaw(headers, prefix+"status") != "" || getHeaderRaw(headers, prefix+"utilization") != "" ||
			candidate.usedPercent < 100 || candidate.until == nil || !candidate.until.After(now) {
			continue
		}
		maxAge := 8 * 24 * time.Hour
		if candidate.window == "5h" {
			maxAge = 6 * time.Hour
		}
		if candidate.until.After(now.Add(maxAge)) || (limit != nil && !candidate.until.After(limit.resetAt)) {
			continue
		}
		limit = &anthropicWindowLimit{candidate.window, *candidate.until, "anthropic_" + candidate.window + "_window_exhausted"}
	}
	return limit
}

func claudeGenericRateLimit(body []byte) bool {
	kind := strings.TrimSpace(gjson.GetBytes(body, "error.type").String())
	if kind != "" {
		return strings.EqualFold(kind, "rate_limit_error") || strings.EqualFold(kind, "error")
	}
	// 顶层 type:error 只是协议外壳，不能把其他业务错误也纳入计数。
	return strings.EqualFold(gjson.GetBytes(body, "type").String(), "rate_limit_error") ||
		strings.EqualFold(strings.TrimSpace(string(body)), "Error") ||
		strings.EqualFold(strings.TrimSpace(extractUpstreamErrorMessage(body)), "Error")
}

func (s *RateLimitService) blockClaudeOAuth(ctx context.Context, account *Account, until time.Time, reason string) {
	if account.RateLimitResetAt != nil && !account.RateLimitResetAt.Before(until) {
		recordOpsAccountLimit(ctx, account.ID, true)
		return
	}
	s.notifyAccountSchedulingBlocked(account, until, reason)
	var err error
	// 并发返回的短期退避不能覆盖已落库的长窗口。
	if repo, ok := s.accountRepo.(interface {
		SetRateLimitedIfLater(context.Context, int64, time.Time) error
	}); ok {
		err = repo.SetRateLimitedIfLater(ctx, account.ID, until)
		recordOpsAccountLimit(ctx, account.ID, err == nil)
	} else {
		err = s.setRateLimitedWithOpsReceipt(ctx, account.ID, until)
	}
	if err != nil {
		slog.Warn("Claude 账号冷却状态未能保存", "account_id", account.ID, "reason", reason, "error", err)
		return
	}
	slog.Info("Claude 账号暂停调度", "account_id", account.ID, "reason", reason, "until", until)
}

func (s *RateLimitService) handleClaudeOAuth429(ctx context.Context, account *Account, headers http.Header, body []byte, model string) bool {
	if s.accountRepo == nil {
		return false
	}
	now := time.Now()
	retryAt, _ := anthropic429RetryAfter(headers, now)
	s.samplePassiveUsageFromHeaders(ctx, account, headers)
	credits := claudeCreditsRequired(body)
	creditModel := claudeCreditModel(model, body)
	if credits && isClaudeFable51(creditModel) {
		s.pauseClaudeFable51(ctx, account, now)
	}
	// 独立窗口与账号窗口可能同时耗尽，两个范围各自生效。
	modelLimited := s.persistAnthropicFableWindowLimit(ctx, account, headers)
	if credits && isAnthropicFableModel(creditModel) && !isClaudeFable51(creditModel) {
		s.persistAnthropicFableCreditsRequired(ctx, account, headers, body, creditModel)
	}
	if limit := claudeExhaustedWindow(account, headers, now); limit != nil {
		if retryAt.After(limit.resetAt) {
			limit.resetAt = retryAt
		}
		s.blockClaudeOAuth(ctx, account, limit.resetAt, limit.reason)
		return false
	}
	if modelLimited || (credits && isAnthropicFableModel(creditModel)) {
		return false
	}
	if isAnthropicFableModel(model) && (isAnthropicWindowRejected(headers, "7d_oi") || isAnthropicWindowExceeded(headers, "7d_oi")) {
		// 上游只说专属窗口耗尽、没给重置时间时也不能锁住整号。
		if retryAt.IsZero() {
			retryAt = now.Add(claude429Settings(account).cooldown)
		}
		if err := s.accountRepo.SetModelRateLimit(ctx, account.ID, anthropicFableRateLimitKey, retryAt, anthropicFableWindowReason); err != nil {
			slog.Warn("保存 Fable 窗口暂停状态异常", "account_id", account.ID, "error", err)
		}
		return false
	}

	reason := "claude_retry_after"
	if credits {
		// 其他模型沿用上游给出的有效额度重置时间，不计为普通限流。
		if reset, ok := parseAnthropicAggregateReset(headers, now); ok && reset.After(retryAt) {
			retryAt = reset
		}
	} else if claudeGenericRateLimit(body) {
		policy := claude429Settings(account)
		count := s.recordClaude429(ctx, account.ID, now, policy.window)
		if count == 0 && retryAt.IsZero() {
			return false
		}
		if count >= policy.threshold {
			reason = claudeGeneric429
			if until := now.Add(policy.cooldown); until.After(retryAt) {
				retryAt = until
			}
		}
		slog.Info("Claude 普通限流", "account_id", account.ID, "requests", count, "threshold", policy.threshold, "window", policy.window)
	}
	// 保留管理员配置的临时停调规则，但不能用更短的规则覆盖已确认的冷却。
	disabled := tempUnschedRulesApply(account, http.StatusTooManyRequests, body, model) &&
		s.tryTempUnschedulable(ctx, account, http.StatusTooManyRequests, body, model)
	if retryAt.IsZero() && !disabled {
		if wait, enabled := s.get429FallbackCooldown(ctx, account); enabled {
			retryAt, reason = now.Add(wait), "429_fallback"
		}
	}
	if !retryAt.IsZero() {
		s.blockClaudeOAuth(ctx, account, retryAt, reason)
	}
	return disabled
}
