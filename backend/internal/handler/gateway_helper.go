package handler

import (
	"context"
	"encoding/json"
	"fmt"
	mondomain "github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/telemetry"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	middleware2 "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// gatewaySlotWaitKey 累计本请求等待用户/账号并发槽位的总时长（写入用量记录）。
const gatewaySlotWaitKey = "gateway_slot_wait_duration"

func addGatewayWait(c *gin.Context, d time.Duration) {
	if c == nil || d <= 0 {
		return
	}
	c.Set(gatewaySlotWaitKey, gatewayWaitDuration(c)+d)
}

// gatewayRequestTiming 在请求热路径上拍下网关侧耗时快照，供异步用量记录使用。
func gatewayRequestTiming(c *gin.Context, requestStart, bodyReadDone, forwardStart time.Time, switchCount int) *service.GatewayRequestTiming {
	if requestStart.IsZero() || forwardStart.IsZero() {
		return nil
	}
	timing := &service.GatewayRequestTiming{
		SlotWait:    gatewayWaitDuration(c),
		PreForward:  forwardStart.Sub(requestStart),
		SwitchCount: switchCount + c.GetInt("gateway_wait_account_switch_count"),
	}
	if !bodyReadDone.IsZero() {
		timing.Upload = bodyReadDone.Sub(requestStart)
	}
	telemetry.FromContext(c.Request.Context()).Update(mondomain.Observation{Metrics: map[string]float64{"upload_ms": float64(timing.Upload.Milliseconds()), "queue_ms": float64(timing.SlotWait.Milliseconds()), "pre_forward_ms": float64(timing.PreForward.Milliseconds()), "switches": float64(timing.SwitchCount)}})
	return timing
}

func gatewayWaitDuration(c *gin.Context) time.Duration {
	if c == nil {
		return 0
	}
	if v, ok := c.Get(gatewaySlotWaitKey); ok {
		if d, ok := v.(time.Duration); ok {
			return d
		}
	}
	return 0
}

func recordGatewayStreamHeartbeat(c *gin.Context, written int) {
	service.RecordGatewayStreamHeartbeat(c, written)
	service.RecordOpenAIStreamKeepaliveBytes(c, written)
}

func gatewayStreamHasOnlyHeartbeats(c *gin.Context) bool {
	return service.GatewayStreamHasOnlyHeartbeats(c) || (c != nil && c.Writer != nil && c.Writer.Written() && service.OpenAICompactKeepaliveAdjustedWrittenSize(c) < 0)
}

// claudeCodeValidator is a singleton validator for Claude Code client detection
var claudeCodeValidator = service.NewClaudeCodeValidator()

// Reject disallowed clients before account selection, billing or upstream work.
// Explicitly configured fallback groups continue through the existing resolver.
func (h *GatewayHandler) rejectClaudeClientRestriction(c *gin.Context, apiKey *service.APIKey) bool {
	if platform, forced := middleware2.GetForcePlatformFromContext(c); forced && platform != "" {
		return false
	}
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.FallbackGroupID != nil || apiKey.Group.AllowsClaudeClient(c.Request.Context()) {
		return false
	}
	c.Set(service.OpsClientRestrictionKey, true)
	h.errorResponse(c, http.StatusForbidden, "permission_error", apiKey.Group.ClaudeClientRestrictionMessage())
	return true
}

// SetClaudeCodeClientContext 检查请求是否来自 Claude Code 客户端，并设置到 context 中
// 返回更新后的 context
func SetClaudeCodeClientContext(c *gin.Context, body []byte, parsedReq *service.ParsedRequest) {
	if c == nil || c.Request == nil {
		return
	}
	ua := c.GetHeader("User-Agent")
	// Fast path：非 Claude CLI UA 直接判定 false，避免热路径二次 JSON 反序列化。
	if !claudeCodeValidator.ValidateUserAgent(ua) {
		ctx := service.SetClaudeCodeClient(c.Request.Context(), false)
		ctx = service.SetClaudeDesktopClient(ctx, false)
		c.Request = c.Request.WithContext(ctx)
		return
	}

	isClaudeCode := false
	if !strings.Contains(c.Request.URL.Path, "messages") {
		// 与 Validate 行为一致：非 messages 路径 UA 命中即可视为 Claude Code 客户端。
		isClaudeCode = true
	} else {
		// 仅在确认为 Claude CLI 且 messages 路径时再做 body 解析。
		bodyMap := claudeCodeBodyMapFromParsedRequest(parsedReq)
		if bodyMap == nil && len(body) > 0 {
			_ = json.Unmarshal(body, &bodyMap)
		}
		isClaudeCode = claudeCodeValidator.Validate(c.Request, bodyMap)
	}

	// 更新 request context
	ctx := service.SetClaudeCodeClient(c.Request.Context(), isClaudeCode)
	ctx = service.SetClaudeDesktopClient(ctx, isClaudeCode && service.IsClaudeDesktopUserAgent(ua))

	// 仅在确认为 Claude Code 客户端时提取版本号写入 context
	if isClaudeCode {
		if version := claudeCodeValidator.ExtractVersion(ua); version != "" {
			ctx = service.SetClaudeCodeVersion(ctx, version)
		}
	}

	c.Request = c.Request.WithContext(ctx)
}

func claudeCodeBodyMapFromParsedRequest(parsedReq *service.ParsedRequest) map[string]any {
	if parsedReq == nil {
		return nil
	}
	bodyMap := map[string]any{
		"model": parsedReq.Model,
	}
	// 探测识别（max_tokens=1）需要看到该字段，复用已解析请求时一并带上。
	if parsedReq.MaxTokens > 0 {
		bodyMap["max_tokens"] = parsedReq.MaxTokens
	}
	if parsedReq.HasSystem {
		if system, ok := parsedReq.SystemValue(); ok {
			bodyMap["system"] = system
		} else {
			bodyMap["system"] = nil
		}
	}
	if parsedReq.MetadataUserID != "" {
		bodyMap["metadata"] = map[string]any{"user_id": parsedReq.MetadataUserID}
	}
	return bodyMap
}

// 并发槽位等待相关常量
//
// 性能优化说明：
// 原实现使用固定间隔（100ms）轮询并发槽位，存在以下问题：
// 1. 高并发时频繁轮询增加 Redis 压力
// 2. 固定间隔可能导致多个请求同时重试（惊群效应）
//
// 新实现使用指数退避 + 抖动算法：
// 1. 初始退避 100ms，每次乘以 1.5，最大 2s
// 2. 添加 ±20% 的随机抖动，分散重试时间点
// 3. 减少 Redis 压力，避免惊群效应
const (
	// maxConcurrencyWait 等待并发槽位的最大时间
	maxConcurrencyWait = 30 * time.Second
	// defaultPingInterval 流式响应等待时发送 ping 的默认间隔
	defaultPingInterval = 10 * time.Second
	// initialBackoff 初始退避时间
	initialBackoff = 100 * time.Millisecond
	// backoffMultiplier 退避时间乘数（指数退避）
	backoffMultiplier = 1.5
	// maxBackoff 最大退避时间
	maxBackoff = 2 * time.Second
)

// SSEPingFormat defines the format of SSE ping events for different platforms
type SSEPingFormat string

const (
	// SSEPingFormatClaude is the Claude/Anthropic SSE ping format
	SSEPingFormatClaude SSEPingFormat = "data: {\"type\": \"ping\"}\n\n"
	// SSEPingFormatNone indicates no ping should be sent (e.g., OpenAI has no ping spec)
	SSEPingFormatNone SSEPingFormat = ""
	// SSEPingFormatComment is an SSE comment ping for OpenAI/Codex CLI clients
	SSEPingFormatComment SSEPingFormat = ":\n\n"
)

// resolveSSEPingFormat maps Claude JSON pings to SSE comments on OpenAI-compatible routes.
func resolveSSEPingFormat(c *gin.Context, configured SSEPingFormat) SSEPingFormat {
	if configured != SSEPingFormatClaude {
		return configured
	}
	if inboundIsOpenAICompatible(c) {
		return SSEPingFormatComment
	}
	return configured
}

// ConcurrencyError represents a concurrency limit error with context
type ConcurrencyError struct {
	SlotType  string
	IsTimeout bool
}

func (e *ConcurrencyError) Error() string {
	if e.IsTimeout {
		return fmt.Sprintf("timeout waiting for %s concurrency slot", e.SlotType)
	}
	return fmt.Sprintf("%s concurrency limit reached", e.SlotType)
}

type WaitQueueFullError struct {
	SlotType string
}

func (e *WaitQueueFullError) Error() string {
	return "Too many pending requests, please retry later"
}

// ConcurrencyHelper provides common concurrency slot management for gateway handlers
type ConcurrencyHelper struct {
	concurrencyService *service.ConcurrencyService
	pingFormat         SSEPingFormat
	pingInterval       time.Duration
}

// NewConcurrencyHelper creates a new ConcurrencyHelper
func NewConcurrencyHelper(concurrencyService *service.ConcurrencyService, pingFormat SSEPingFormat, pingInterval time.Duration) *ConcurrencyHelper {
	if pingInterval < 0 {
		pingInterval = defaultPingInterval
	}
	return &ConcurrencyHelper{
		concurrencyService: concurrencyService,
		pingFormat:         pingFormat,
		pingInterval:       pingInterval,
	}
}

// wrapReleaseOnDone ensures release runs at most once and still triggers on context cancellation.
// 用于避免客户端断开或上游超时导致的并发槽位泄漏。
// 优化：基于 context.AfterFunc 注册回调，避免每请求额外守护 goroutine。
func wrapReleaseOnDone(ctx context.Context, releaseFunc func()) func() {
	if releaseFunc == nil {
		return nil
	}
	var once sync.Once
	releaseOnce := func() {
		once.Do(releaseFunc)
	}
	stop := context.AfterFunc(ctx, releaseOnce)

	return func() {
		_ = stop()
		releaseOnce()
	}
}

// IncrementWaitCount increments the wait count for a user
func (h *ConcurrencyHelper) IncrementWaitCount(ctx context.Context, userID int64, maxWait int) (bool, error) {
	return h.concurrencyService.IncrementWaitCount(ctx, userID, maxWait)
}

// DecrementWaitCount decrements the wait count for a user
func (h *ConcurrencyHelper) DecrementWaitCount(ctx context.Context, userID int64) {
	h.concurrencyService.DecrementWaitCount(ctx, userID)
}

// IncrementAccountWaitCount increments the wait count for an account
func (h *ConcurrencyHelper) IncrementAccountWaitCount(ctx context.Context, accountID int64, maxWait int) (bool, error) {
	return h.concurrencyService.IncrementAccountWaitCount(ctx, accountID, maxWait)
}

// DecrementAccountWaitCount decrements the wait count for an account
func (h *ConcurrencyHelper) DecrementAccountWaitCount(ctx context.Context, accountID int64) {
	h.concurrencyService.DecrementAccountWaitCount(ctx, accountID)
}

// TryAcquireUserSlot 尝试立即获取用户并发槽位。
// 返回值: (releaseFunc, acquired, error)
func (h *ConcurrencyHelper) TryAcquireUserSlot(ctx context.Context, userID int64, maxConcurrency int) (func(), bool, error) {
	result, err := h.concurrencyService.AcquireUserSlot(ctx, userID, maxConcurrency)
	if err != nil {
		return nil, false, err
	}
	if !result.Acquired {
		return nil, false, nil
	}
	return result.ReleaseFunc, true, nil
}

func (h *ConcurrencyHelper) TryAcquireUserSlotForAPIKey(ctx context.Context, userID int64, maxConcurrency int, key *service.APIKey) (func(), bool, error) {
	if key.ConcurrencyLimit > 0 {
		release, err := h.waitForLimitedRequest(ctx, userID, maxConcurrency, key, maxConcurrencyWait)
		switch err.(type) {
		case *ConcurrencyError, *WaitQueueFullError:
			return nil, false, nil // WS 1013, not an internal error.
		}
		return release, err == nil, err
	}
	releaseFunc, acquired, err := h.TryAcquireUserSlot(ctx, userID, maxConcurrency)
	if err != nil || !acquired {
		return releaseFunc, acquired, err
	}
	return h.withAPIKeySlot(ctx, key.ID, releaseFunc), true, nil
}

// AcquireUserSlotForAPIKeyWithWait acquires a user concurrency slot for a
// connection that cannot carry SSE pings, such as a WebSocket turn. Like the
// HTTP path, it waits in the bounded per-user queue for up to timeout instead
// of failing as soon as the user is at the limit.
//
// It returns *WaitQueueFullError when the queue is full, *ConcurrencyError when
// the wait times out, and the context error when ctx ends first.
func (h *ConcurrencyHelper) AcquireUserSlotForAPIKeyWithWait(ctx context.Context, userID int64, maxConcurrency int, apiKeyID int64, timeout time.Duration) (func(), error) {
	releaseFunc, acquired, err := h.TryAcquireUserSlot(ctx, userID, maxConcurrency)
	if err != nil {
		return nil, err
	}
	if acquired {
		return h.withAPIKeySlot(ctx, apiKeyID, releaseFunc), nil
	}

	queueLimit := service.CalculateMaxWait(maxConcurrency) - maxConcurrency
	if queueLimit < 1 {
		queueLimit = 1
	}
	canWait, err := h.IncrementWaitCount(ctx, userID, queueLimit)
	if err != nil {
		return nil, err
	}
	if !canWait {
		return nil, &WaitQueueFullError{SlotType: "user"}
	}
	defer h.DecrementWaitCount(ctx, userID)

	releaseFunc, err = h.waitForUserSlot(ctx, userID, maxConcurrency, timeout)
	if err != nil {
		return nil, err
	}
	return h.withAPIKeySlot(ctx, apiKeyID, releaseFunc), nil
}

// waitForUserSlot polls for a user slot with the same backoff as
// waitForSlotWithPingTimeout, without writing anything to the client.
func (h *ConcurrencyHelper) waitForUserSlot(ctx context.Context, userID int64, maxConcurrency int, timeout time.Duration) (func(), error) {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	backoff := initialBackoff
	timer := time.NewTimer(backoff)
	defer timer.Stop()

	for {
		select {
		case <-waitCtx.Done():
			if parentErr := ctx.Err(); parentErr != nil {
				return nil, parentErr
			}
			return nil, &ConcurrencyError{SlotType: "user", IsTimeout: true}
		case <-timer.C:
			result, err := h.concurrencyService.AcquireUserSlot(waitCtx, userID, maxConcurrency)
			if err != nil {
				if parentErr := ctx.Err(); parentErr != nil {
					return nil, parentErr
				}
				if waitCtx.Err() != nil {
					return nil, &ConcurrencyError{SlotType: "user", IsTimeout: true}
				}
				return nil, err
			}
			if result.Acquired {
				return result.ReleaseFunc, nil
			}
			backoff = nextBackoff(backoff)
			timer.Reset(backoff)
		}
	}
}

// AcquireOpenAIWSIngressLease bounds the whole client WebSocket lifecycle,
// independently from per-turn user and account slots.
func (h *ConcurrencyHelper) AcquireOpenAIWSIngressLease(ctx context.Context, apiKeyID int64, maxConnections int) (*service.OpenAIWSIngressLease, bool, error) {
	if h == nil || h.concurrencyService == nil {
		return nil, false, fmt.Errorf("concurrency service is unavailable")
	}
	return h.concurrencyService.AcquireOpenAIWSIngressLease(ctx, apiKeyID, maxConnections)
}

// TryAcquireAccountSlot 尝试立即获取账号并发槽位。
// 返回值: (releaseFunc, acquired, error)
func (h *ConcurrencyHelper) TryAcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int) (func(), bool, error) {
	result, err := h.concurrencyService.AcquireAccountSlot(ctx, accountID, maxConcurrency)
	if err != nil {
		return nil, false, err
	}
	if !result.Acquired {
		return nil, false, nil
	}
	return result.ReleaseFunc, true, nil
}

// AcquireUserSlotWithWait acquires a user concurrency slot, waiting if necessary.
// For streaming requests, sends ping events during the wait.
// streamStarted is updated if streaming response has begun.
func (h *ConcurrencyHelper) AcquireUserSlotWithWait(c *gin.Context, userID int64, maxConcurrency int, isStream bool, streamStarted *bool) (func(), error) {
	return h.acquireUserSlotWithWaitTimeout(c, userID, maxConcurrency, maxConcurrencyWait, isStream, streamStarted)
}

func (h *ConcurrencyHelper) acquireUserSlotWithWaitTimeout(c *gin.Context, userID int64, maxConcurrency int, timeout time.Duration, isStream bool, streamStarted *bool) (func(), error) {
	ctx := c.Request.Context()
	key, _ := middleware2.GetAPIKeyFromContext(c)
	var keyID int64
	if key != nil {
		if key.ConcurrencyLimit > 0 {
			return h.waitForLimitedRequest(ctx, userID, maxConcurrency, key, timeout)
		}
		keyID = key.ID
	}

	// Try to acquire immediately
	releaseFunc, acquired, err := h.TryAcquireUserSlot(ctx, userID, maxConcurrency)
	if err != nil {
		return nil, err
	}

	if acquired {
		return h.withAPIKeySlot(ctx, keyID, releaseFunc), nil
	}

	queueLimit := service.CalculateMaxWait(maxConcurrency) - maxConcurrency
	if queueLimit < 1 {
		queueLimit = 1
	}
	canWait, err := h.IncrementWaitCount(ctx, userID, queueLimit)
	if err != nil {
		return nil, err
	}
	if !canWait {
		return nil, &WaitQueueFullError{SlotType: "user"}
	}
	defer h.DecrementWaitCount(ctx, userID)

	// Need to wait - handle streaming ping if needed
	releaseFunc, err = h.waitForSlotWithPingTimeout(c, "user", userID, maxConcurrency, timeout, isStream, streamStarted, false)
	if err != nil {
		return nil, err
	}
	return h.withAPIKeySlot(ctx, keyID, releaseFunc), nil
}

// 用户和密钥共用等待期限。排队前不发心跳，保留返回 429 的能力。
func (h *ConcurrencyHelper) waitForLimitedRequest(parent context.Context, userID int64, userMax int, key *service.APIKey, timeout time.Duration) (func(), error) {
	timeout = min(timeout, maxConcurrencyWait)
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var timer *time.Timer
	var userQueued bool
	leaveUserQueue := func() {
		if userQueued {
			h.DecrementWaitCount(parent, userID)
			userQueued = false
		}
	}
	defer leaveUserQueue()
	blocked := "api_key"
	backoff := initialBackoff
	for ctx.Err() == nil {
		release, reason, err := h.concurrencyService.TryAcquireLimitedRequest(ctx, userID, userMax, key.ID, key.ConcurrencyLimit)
		if ctx.Err() != nil {
			if release != nil {
				release()
			}
			break
		}
		if err != nil || release != nil {
			return release, err
		}
		blocked = reason
		if blocked == "user" && !userQueued {
			canWait, err := h.IncrementWaitCount(ctx, userID, service.CalculateMaxWait(userMax)-userMax)
			if err != nil {
				return nil, err
			}
			if !canWait {
				return nil, &WaitQueueFullError{SlotType: "user"}
			}
			userQueued = true
		} else if blocked != "user" {
			leaveUserQueue()
		}
		if timer == nil {
			timer = time.NewTimer(backoff)
			defer timer.Stop()
		} else {
			timer.Reset(backoff)
		}
		select {
		case <-ctx.Done():
		case <-timer.C:
			backoff = min(nextBackoff(backoff), 300*time.Millisecond)
		}
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	return nil, &ConcurrencyError{SlotType: blocked, IsTimeout: true}
}

func (h *ConcurrencyHelper) withAPIKeySlot(ctx context.Context, apiKeyID int64, releaseFunc func()) func() {
	if h == nil || h.concurrencyService == nil || apiKeyID <= 0 {
		return releaseFunc
	}
	apiKeyReleaseFunc := h.concurrencyService.TrackAPIKeySlot(ctx, apiKeyID)
	return func() {
		if releaseFunc != nil {
			releaseFunc()
		}
		if apiKeyReleaseFunc != nil {
			apiKeyReleaseFunc()
		}
	}
}

// AcquireAccountSlotWithWait acquires an account concurrency slot, waiting if necessary.
// For streaming requests, sends ping events during the wait.
// streamStarted is updated if streaming response has begun.
func (h *ConcurrencyHelper) AcquireAccountSlotWithWait(c *gin.Context, accountID int64, maxConcurrency int, isStream bool, streamStarted *bool) (func(), error) {
	ctx := c.Request.Context()

	// Try to acquire immediately
	releaseFunc, acquired, err := h.TryAcquireAccountSlot(ctx, accountID, maxConcurrency)
	if err != nil {
		return nil, err
	}

	if acquired {
		return releaseFunc, nil
	}

	// Need to wait - handle streaming ping if needed
	return h.waitForSlotWithPing(c, "account", accountID, maxConcurrency, isStream, streamStarted)
}

// waitForSlotWithPing waits for a concurrency slot, sending ping events for streaming requests.
// streamStarted pointer is updated when streaming begins (for proper error handling by caller).
func (h *ConcurrencyHelper) waitForSlotWithPing(c *gin.Context, slotType string, id int64, maxConcurrency int, isStream bool, streamStarted *bool) (func(), error) {
	return h.waitForSlotWithPingTimeout(c, slotType, id, maxConcurrency, maxConcurrencyWait, isStream, streamStarted, false)
}

// waitForSlotWithPingTimeout waits for a concurrency slot with a custom timeout.
func (h *ConcurrencyHelper) waitForSlotWithPingTimeout(c *gin.Context, slotType string, id int64, maxConcurrency int, timeout time.Duration, isStream bool, streamStarted *bool, tryImmediate bool) (func(), error) {
	return h.pollSlotWithPing(c, slotType, timeout, isStream, streamStarted, tryImmediate, nil, func(ctx context.Context) (*service.AcquireResult, error) {
		if slotType == "user" {
			return h.concurrencyService.AcquireUserSlot(ctx, id, maxConcurrency)
		}
		return h.concurrencyService.AcquireAccountSlot(ctx, id, maxConcurrency)
	})
}

// pollSlotWithPing 按退避间隔反复调用 acquire 直到拿到槽位、超时或客户端断开；
// wake 可读时（本进程有对应槽位被释放）立即再试一次，不必等退避计时。
// 流式请求在等待期间按 pingInterval 发送 ping。acquire 收到的 ctx 带有等待超时。
func (h *ConcurrencyHelper) pollSlotWithPing(c *gin.Context, slotType string, timeout time.Duration, isStream bool, streamStarted *bool, tryImmediate bool, wake <-chan struct{}, acquire func(ctx context.Context) (*service.AcquireResult, error)) (func(), error) {
	waitStart := time.Now()
	tracker := telemetry.FromContext(c.Request.Context())
	tracker.Queue(true, slotType, waitStart)
	defer func() { tracker.Queue(false, slotType, time.Now()); addGatewayWait(c, time.Since(waitStart)) }()
	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()

	acquireSlot := func() (*service.AcquireResult, error) {
		return acquire(ctx)
	}

	if tryImmediate {
		result, err := acquireSlot()
		if err != nil {
			return nil, err
		}
		if result.Acquired {
			return result.ReleaseFunc, nil
		}
	}

	// Determine if ping is needed (streaming + ping format defined)
	pingFormat := resolveSSEPingFormat(c, h.pingFormat)
	needPing := isStream && pingFormat != "" && h.pingInterval > 0

	var flusher http.Flusher
	if needPing {
		var ok bool
		flusher, ok = c.Writer.(http.Flusher)
		if !ok {
			return nil, fmt.Errorf("streaming not supported")
		}
	}

	// Only create ping ticker if ping is needed
	var pingCh <-chan time.Time
	if needPing {
		pingTicker := time.NewTicker(h.pingInterval)
		defer pingTicker.Stop()
		pingCh = pingTicker.C
	}

	backoff := initialBackoff
	timer := time.NewTimer(backoff)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			if parentErr := c.Request.Context().Err(); parentErr != nil {
				return nil, parentErr
			}
			return nil, &ConcurrencyError{
				SlotType:  slotType,
				IsTimeout: true,
			}

		case <-pingCh:
			// Send ping to keep connection alive
			if !*streamStarted {
				c.Header("Content-Type", "text/event-stream")
				c.Header("Cache-Control", "no-cache")
				c.Header("Connection", "keep-alive")
				c.Header("X-Accel-Buffering", "no")
				*streamStarted = true
			}
			written, err := fmt.Fprint(c.Writer, string(pingFormat))
			if err != nil {
				return nil, err
			}
			recordGatewayStreamHeartbeat(c, written)
			flusher.Flush()

		case <-wake:
			// 有槽位刚被释放：立即抢，不打乱退避节奏
			result, err := acquireSlot()
			if err != nil {
				return nil, err
			}
			if result.Acquired {
				return result.ReleaseFunc, nil
			}

		case <-timer.C:
			// Try to acquire slot
			result, err := acquireSlot()
			if err != nil {
				return nil, err
			}

			if result.Acquired {
				return result.ReleaseFunc, nil
			}
			backoff = nextBackoff(backoff)
			timer.Reset(backoff)
		}
	}
}

// AcquireAccountSlotWithWaitTimeout acquires an account slot with a custom timeout (keeps SSE ping).
func (h *ConcurrencyHelper) AcquireAccountSlotWithWaitTimeout(c *gin.Context, accountID int64, maxConcurrency int, timeout time.Duration, isStream bool, streamStarted *bool) (func(), error) {
	return h.waitForSlotWithPingTimeout(c, "account", accountID, maxConcurrency, timeout, isStream, streamStarted, true)
}

// WaitForPlannedAccountSlot 先在计划账号上登记排队计数，再按等待计划等槽位，
// 返回时撤销计数。登记让排队请求计入该账号负载率与 MaxWaiting；队列已满返回
// *WaitQueueFullError，计数本身出错时放行（与 Messages 路径一致的失败开放）。
func (h *ConcurrencyHelper) WaitForPlannedAccountSlot(c *gin.Context, account *service.Account, plan *service.AccountWaitPlan, resolve func(context.Context, *service.Account) (*service.Account, error), isStream bool, streamStarted *bool) (*service.Account, func(), error) {
	if account == nil || plan == nil {
		return account, nil, fmt.Errorf("missing wait-plan account")
	}
	if !plan.ClaudeOAuthScheduling || !service.IsClaudeOAuthSchedulingAccount(account) {
		release, err := h.AcquireAccountSlotWithWaitTimeout(c, account.ID, plan.MaxConcurrency, plan.Timeout, isStream, streamStarted)
		return account, release, err
	}
	counted, err := h.IncrementAccountWaitCount(c.Request.Context(), account.ID, plan.MaxWaiting)
	if err == nil && !counted {
		return account, nil, &WaitQueueFullError{SlotType: "account"}
	}
	if err == nil {
		defer h.DecrementAccountWaitCount(c.Request.Context(), account.ID)
	}
	return h.AcquireSlotFromWaitPlan(c, account, plan, resolve, isStream, streamStarted)
}

// switchToWaitedAccount 在等待计划改用替换账号后，同步选号结果与 ops 上下文，
// 返回此后应使用的账号。
func switchToWaitedAccount(c *gin.Context, reqLog *zap.Logger, selection *service.AccountSelectionResult, planned, acquired *service.Account) *service.Account {
	if acquired == nil || planned == nil {
		return planned
	}
	if acquired.ID == planned.ID {
		selection.Account = acquired
		return acquired
	}
	reqLog.Info("gateway.account_wait_switched",
		zap.Int64("planned_account_id", planned.ID),
		zap.Int64("account_id", acquired.ID),
	)
	selection.Account = acquired
	c.Set("gateway_wait_account_switch_count", c.GetInt("gateway_wait_account_switch_count")+1)
	setOpsSelectedAccount(c, acquired.ID, acquired.Platform)
	return acquired
}

func (h *GatewayHandler) revalidateWaitAlternate(requestedModel string) func(context.Context, *service.Account) (*service.Account, error) {
	return func(ctx context.Context, account *service.Account) (*service.Account, error) {
		return h.gatewayService.RevalidateWaitAlternate(ctx, account, requestedModel)
	}
}

// AcquireSlotFromWaitPlan 按等待计划等待账号槽位。计划带 Alternates 时，每次轮询先试
// 计划账号，再按顺序试替换账号，谁先空出槽位就用谁，返回实际拿到槽位的账号。
// resolve 用于补全替换账号（如 GatewayService.HydrateWaitAlternate）；补全失败的账号
// 立即释放槽位，并在本次等待内不再尝试。超时、断开与 ping 行为与单账号等待一致。
func (h *ConcurrencyHelper) AcquireSlotFromWaitPlan(c *gin.Context, account *service.Account, plan *service.AccountWaitPlan, resolve func(context.Context, *service.Account) (*service.Account, error), isStream bool, streamStarted *bool) (*service.Account, func(), error) {
	if account == nil || plan == nil {
		return account, nil, fmt.Errorf("missing wait-plan account")
	}
	if !plan.ClaudeOAuthScheduling || !service.IsClaudeOAuthSchedulingAccount(account) {
		release, err := h.AcquireAccountSlotWithWaitTimeout(c, account.ID, plan.MaxConcurrency, plan.Timeout, isStream, streamStarted)
		return account, release, err
	}
	if plan.RevalidateAccount != nil {
		resolve = plan.RevalidateAccount
	}

	acquired := account
	skipped := make(map[int64]struct{})
	watch := h.concurrencyService.WatchSlotRelease(service.SlotKindAccount, account.ID)
	defer watch.Close()

	alternateIDs := make([]int64, 0, len(plan.Alternates))
	for _, alt := range plan.Alternates {
		if service.IsClaudeOAuthSchedulingAccount(alt) && alt.ID != account.ID {
			alternateIDs = append(alternateIDs, alt.ID)
		}
	}
	var alternatesOpen atomic.Bool
	openAlternates := func() {
		if alternatesOpen.CompareAndSwap(false, true) {
			watch.Add(service.SlotKindAccount, alternateIDs...)
			watch.Poke()
		}
	}
	if plan.AlternatesAfter <= 0 {
		openAlternates()
	} else {
		graceTimer := time.AfterFunc(plan.AlternatesAfter, openAlternates)
		defer graceTimer.Stop()
	}

	release, err := h.pollSlotWithPing(c, "account", plan.Timeout, isStream, streamStarted, true, watch.C(), func(ctx context.Context) (*service.AcquireResult, error) {
		result := &service.AcquireResult{}
		if _, skip := skipped[account.ID]; !skip {
			var acquireErr error
			result, acquireErr = h.concurrencyService.AcquireAccountSlot(ctx, account.ID, plan.MaxConcurrency)
			if acquireErr != nil {
				return nil, acquireErr
			}
			if result.Acquired {
				resolved := account
				if resolve != nil {
					var resolveErr error
					resolved, resolveErr = resolve(ctx, account)
					if resolveErr != nil || resolved == nil {
						if result.ReleaseFunc != nil {
							result.ReleaseFunc()
						}
						skipped[account.ID] = struct{}{}
						openAlternates()
						result = &service.AcquireResult{}
					} else {
						acquired = resolved
						return result, nil
					}
				} else {
					acquired = resolved
					return result, nil
				}
			}
		}
		if !alternatesOpen.Load() {
			return result, nil
		}
		for _, alt := range plan.Alternates {
			if !service.IsClaudeOAuthSchedulingAccount(alt) || alt.ID == account.ID {
				continue
			}
			if _, skip := skipped[alt.ID]; skip {
				continue
			}
			altResult, altErr := h.concurrencyService.AcquireAccountSlot(ctx, alt.ID, alt.Concurrency)
			if altErr != nil || !altResult.Acquired {
				continue
			}
			resolved := alt
			if resolve != nil {
				var resolveErr error
				resolved, resolveErr = resolve(ctx, alt)
				if resolveErr != nil || resolved == nil {
					if altResult.ReleaseFunc != nil {
						altResult.ReleaseFunc()
					}
					skipped[alt.ID] = struct{}{}
					continue
				}
			}
			acquired = resolved
			return altResult, nil
		}
		viable := false
		if _, invalid := skipped[account.ID]; !invalid {
			viable = true
		}
		for _, alt := range plan.Alternates {
			if !service.IsClaudeOAuthSchedulingAccount(alt) || alt.ID == account.ID {
				continue
			}
			if _, invalid := skipped[alt.ID]; !invalid {
				viable = true
				break
			}
		}
		if !viable {
			return nil, service.ErrNoAvailableAccounts
		}
		return result, nil
	})
	if err != nil {
		return account, nil, err
	}
	return acquired, h.concurrencyService.TrackClaudeOAuthHold(acquired.ID, release), nil
}

// nextBackoff 计算下一次退避时间
// 性能优化：使用指数退避 + 随机抖动，避免惊群效应
// current: 当前退避时间
// 返回值：下一次退避时间（100ms ~ 2s 之间）
func nextBackoff(current time.Duration) time.Duration {
	// 指数退避：当前时间 * 1.5
	next := time.Duration(float64(current) * backoffMultiplier)
	if next > maxBackoff {
		next = maxBackoff
	}
	// 添加 ±20% 的随机抖动（jitter 范围 0.8 ~ 1.2）
	// 抖动可以分散多个请求的重试时间点，避免同时冲击 Redis
	jitter := 0.8 + rand.Float64()*0.4
	jittered := time.Duration(float64(next) * jitter)
	if jittered < initialBackoff {
		return initialBackoff
	}
	if jittered > maxBackoff {
		return maxBackoff
	}
	return jittered
}

func observeGatewayForwardStart(c *gin.Context, now time.Time) {
	if c != nil && c.Request != nil {
		telemetry.FromContext(c.Request.Context()).Forward(now)
	}
}
