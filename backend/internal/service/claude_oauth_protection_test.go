//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const claude429Body = `{"type":"error","error":{"type":"rate_limit_error","message":"Error"}}`

func TestClaudeOAuth429RollingCooldown(t *testing.T) {
	account := newAnthropicOAuthAccountForPartialUsageTest()
	repo := &anthropicWindowLimitRepo{}
	svc := NewRateLimitService(repo, nil, nil, nil, nil)
	hit := func(requestID string, headers http.Header) {
		ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, requestID)
		svc.HandleUpstreamError(ctx, account, 429, headers, []byte(claude429Body), "claude-sonnet-4-6")
	}
	now := time.Now()
	hit("a", nil)
	hit("a", nil)
	require.WithinDuration(t, now.Add(5*time.Second), repo.lastRateLimitReset, time.Second)
	hit("b", nil)
	require.WithinDuration(t, now.Add(5*time.Minute), repo.lastRateLimitReset, time.Second)
	hit("c", http.Header{"retry-after": {"600"}})
	require.WithinDuration(t, now.Add(10*time.Minute), repo.lastRateLimitReset, time.Second)
	require.Zero(t, repo.sessionWindowCalls)

	account.ID++
	account.Extra = map[string]any{"claude_429_window_minutes": 10, "claude_429_threshold": 3, "claude_429_cooldown_minutes": 12}
	hit("a", nil)
	hit("b", nil)
	require.WithinDuration(t, now.Add(5*time.Second), repo.lastRateLimitReset, time.Second)
	hit("c", nil)
	require.WithinDuration(t, now.Add(12*time.Minute), repo.lastRateLimitReset, time.Second)
	require.Equal(t, 10*time.Minute, claude429Settings(account).window)
	account.Extra = map[string]any{"claude_429_window_minutes": 0, "claude_429_threshold": -1, "claude_429_cooldown_minutes": 10000}
	require.Equal(t, claude429Policy{2, 5 * time.Minute, 5 * time.Minute}, claude429Settings(account))
	var p claudeOAuthProtection
	require.Equal(t, 1, p.recordLocal(1, "a", now, 5*time.Minute))
	require.Equal(t, 1, p.recordLocal(1, "b", now.Add(5*time.Minute), 5*time.Minute))
}

func TestGetClaudeOAuthProtectionSettingsLimitsOutputToOAuthControls(t *testing.T) {
	account := newAnthropicOAuthAccountForPartialUsageTest()
	account.Extra = map[string]any{
		"claude_429_threshold": 3, "claude_429_window_minutes": 8, "claude_429_cooldown_minutes": 15,
		"max_sessions": 5, "session_idle_timeout_minutes": 7, "base_rpm": 20, "rpm_strategy": "sticky_exempt",
		"api_key": "must-not-be-returned",
	}
	settings := GetClaudeOAuthProtectionSettings(account)
	require.True(t, settings.Applicable)
	require.Equal(t, 3, settings.Threshold)
	require.Equal(t, 8, settings.WindowMinutes)
	require.Equal(t, 15, settings.CooldownMinutes)
	require.True(t, settings.SessionLimitEnabled)
	require.Equal(t, 5, settings.MaxSessions)
	require.Equal(t, 7, settings.SessionIdleTimeoutMin)
	require.True(t, settings.RPMEnabled)
	require.Equal(t, 20, settings.BaseRPM)
	require.Equal(t, "sticky_exempt", settings.RPMStrategy)

	apiKey := newAnthropicAPIKeyAccountForTest()
	apiKey.Extra = map[string]any{"claude_429_threshold": 9, "max_sessions": 9, "api_key": "private"}
	require.Equal(t, ClaudeOAuthProtectionSettings{}, GetClaudeOAuthProtectionSettings(apiKey))
}

func TestClaudeOAuthFable51PauseAndIsolation(t *testing.T) {
	for _, body := range []string{
		`{"error":{"details":{"error_code":"credits_required"}}}`,
		`{"error":{"type":"rate_limit_error","message":"Usage credits are required for this model."}}`,
		"Usage credits are required for this model.",
	} {
		account := newAnthropicOAuthAccountForPartialUsageTest()
		repo := &anthropicWindowLimitRepo{}
		limits := NewRateLimitService(repo, nil, nil, nil, nil)
		gateway := &GatewayService{rateLimitService: limits}
		ctx := context.Background()
		failure := gateway.handleClaudeOAuthFailure(ctx, nil, account, 429, nil, []byte(body), claudeFable51, "failover")
		require.False(t, failure.ShouldRetryNextAccount())
		require.EqualValues(t, claudeFableCredits, failure.Reason)
		require.Zero(t, repo.rateLimitCalls)
		require.Empty(t, limits.claudeGuard.recent)
		account.ID++
		blocked := gateway.claudeModelPaused(ctx, account, "claude-fable-5-1[1m]")
		require.NotNil(t, blocked)
		require.InDelta(t, 1800, blocked.UpstreamRetryAfter.Seconds(), 1)
		require.False(t, blocked.ShouldRetryNextAccount())
		for _, model := range []string{"claude-opus-5", "claude-fable-5-2", "claude-fable-5-10", "claude-fable-5"} {
			require.Nil(t, gateway.claudeModelPaused(ctx, account, model))
		}
		require.Nil(t, gateway.claudeModelPaused(ctx, newAnthropicAPIKeyAccountForTest(), claudeFable51))
		limits.claudeGuard.fableUntil.Store(time.Now().Add(-time.Second).UnixMilli())
		require.Nil(t, gateway.claudeModelPaused(ctx, account, claudeFable51))
	}
}

func TestClaudeOAuthWindowAndErrorDomains(t *testing.T) {
	ctx := context.Background()
	account := newAnthropicOAuthAccountForPartialUsageTest()
	repo := &anthropicWindowLimitRepo{}
	gateway := &GatewayService{rateLimitService: NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	headers := http.Header{"anthropic-ratelimit-unified-5h-status": {"rejected"}, "anthropic-ratelimit-unified-5h-reset": {strconv.FormatInt(reset.Unix(), 10)}}
	f := gateway.handleClaudeOAuthFailure(ctx, nil, account, 429, headers, []byte(claude429Body), "claude-sonnet-4-6", "failover")
	require.True(t, f.ShouldRetryNextAccount())
	require.EqualValues(t, claudeSharedWindow, f.Reason)
	require.Equal(t, reset, repo.lastRateLimitReset)
	require.Empty(t, gateway.rateLimitService.claudeGuard.recent)
	headers["x-should-retry"] = []string{"false"}
	require.False(t, claudeOAuthFailure(account, 429, headers, nil, "").ShouldRetryNextAccount())
	for _, status := range []int{400, 401, 403, 503, 529} {
		require.False(t, claudeOAuthFailure(account, status, headers, nil, "").ShouldRetryNextAccount())
	}
	require.NotEqual(t, claudeOAuthFailure(account, 503, nil, nil, "").Reason, claudeOAuthFailure(account, 529, nil, nil, "").Reason)
	account.Extra = map[string]any{"session_window_utilization": 1.0}
	account.SessionWindowEnd = &reset
	require.EqualValues(t, claudeSharedWindow, claudeOAuthFailure(account, 429, nil, nil, "").Reason)
	headers["anthropic-ratelimit-unified-5h-status"] = []string{"allowed"}
	require.EqualValues(t, claudeGeneric429, claudeOAuthFailure(account, 429, headers, []byte(claude429Body), "").Reason)
	require.False(t, claudeGenericRateLimit([]byte(`{"type":"error","error":{"message":"another rejection"}}`)))
	require.True(t, claudeGenericRateLimit([]byte("Error")))
	require.False(t, claudeGenericRateLimit([]byte(`{"error":{"type":"overloaded_error"}}`)))
}

func TestClaudeOAuthStreamAndPersistenceBoundaries(t *testing.T) {
	account := newAnthropicOAuthAccountForPartialUsageTest()
	ctx := context.Background()
	repo := &opsRateLimitFailureRepo{err: io.ErrClosedPipe}
	gateway := &GatewayService{rateLimitService: NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
	quota := http.Header{"anthropic-ratelimit-unified-7d-status": {"rejected"}}
	failure := gateway.handleClaudeOAuthFailure(ctx, nil, account, 429, quota, []byte(claude429Body), "claude-sonnet-4-6", "failover")
	require.False(t, failure.ShouldRetryNextAccount(), "写入冷却未成功时不能尝试备用账号")
	frame := gateway.sseStreamErrorEventFailover(ctx, nil, account, &http.Response{StatusCode: 200}, claude429Body, "claude-sonnet-4-6", false)
	require.Equal(t, 429, frame.StatusCode)
	require.False(t, frame.ShouldRetryNextAccount())
	require.Empty(t, gateway.rateLimitService.claudeGuard.recent)
}

func TestClaudeOAuthPausedModelStopsBeforeSend(t *testing.T) {
	account := newAnthropicOAuthAccountForPartialUsageTest()
	upstream := &anthropicHTTPUpstreamRecorder{err: io.ErrUnexpectedEOF}
	svc := newForwardPartialUsageServiceForTest(upstream)
	svc.rateLimitService.pauseClaudeFable51(context.Background(), account, time.Now())
	account.ID++
	for _, path := range []string{"messages", "chat/completions", "responses", "messages/count_tokens"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/v1/"+path, nil)
			body := []byte(`{"model":"claude-fable-5-1","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
			require.NoError(t, err)
			switch path {
			case "messages":
				_, err = svc.Forward(c.Request.Context(), c, account, parsed)
			case "chat/completions":
				_, err = svc.ForwardAsChatCompletions(c.Request.Context(), c, account, body, nil)
			case "responses":
				_, err = svc.ForwardAsResponses(c.Request.Context(), c, account, []byte(`{"model":"claude-fable-5-1","input":"hello"}`), nil)
			case "messages/count_tokens":
				err = svc.ForwardCountTokens(c.Request.Context(), c, account, parsed)
			}
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.Equal(t, 429, failure.StatusCode)
			require.False(t, failure.ShouldRetryNextAccount())
			require.Nil(t, upstream.lastReq)
		})
	}
}

type claudeRPMCounter struct {
	RPMCache
	calls int
}

func (r *claudeRPMCounter) IncrementRPM(context.Context, int64) (int, error) {
	r.calls++
	return r.calls, nil
}

func TestClaudeOAuthForwardDoesNotReplayGeneric429(t *testing.T) {
	for _, path := range []string{"messages", "chat/completions", "responses"} {
		t.Run(path, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/"+path, nil)
			upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{
				StatusCode: 429, Header: http.Header{"Retry-After": {"63"}}, Body: io.NopCloser(strings.NewReader(claude429Body))}}
			svc := newForwardPartialUsageServiceForTest(upstream)
			repo := &anthropicWindowLimitRepo{}
			svc.rateLimitService = NewRateLimitService(repo, nil, svc.cfg, nil, nil)
			counter := &claudeRPMCounter{}
			svc.rpmCache = counter
			account := newAnthropicOAuthAccountForPartialUsageTest()
			account.Extra = map[string]any{"base_rpm": 10}
			body := []byte(`{"model":"claude-sonnet-4-6","max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`)
			var err error
			switch path {
			case "messages":
				parsed, e := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
				require.NoError(t, e)
				_, err = svc.Forward(c.Request.Context(), c, account, parsed)
			case "chat/completions":
				_, err = svc.ForwardAsChatCompletions(c.Request.Context(), c, account, body, nil)
			case "responses":
				_, err = svc.ForwardAsResponses(c.Request.Context(), c, account, []byte(`{"model":"claude-sonnet-4-6","input":"hello"}`), nil)
			}
			var f *UpstreamFailoverError
			require.ErrorAs(t, err, &f)
			require.Equal(t, 1, counter.calls)
			require.False(t, f.ShouldRetryNextAccount())
			require.Equal(t, 429, f.StatusCode)
			require.Equal(t, claude429Body, string(f.ResponseBody))
			require.Equal(t, 63*time.Second, f.UpstreamRetryAfter)
			require.WithinDuration(t, time.Now().Add(63*time.Second), repo.lastRateLimitReset, time.Second)
		})
	}
}

func TestClaudeOAuthRequest400DoesNotPenalizeAccount(t *testing.T) {
	account := newAnthropicOAuthAccountForPartialUsageTest()
	account.Credentials["temp_unschedulable_enabled"] = true
	account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{"error_code": float64(400), "keywords": []any{"tool_choice"}, "duration_minutes": float64(10)}}
	for _, message := range []string{"tool_choice not supported", "temperature is deprecated", "unknown", "Invalid thinking signature", "content policy"} {
		repo := &anthropicWindowLimitRepo{}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		body := `{"type":"error","error":{"type":"invalid_request_error","message":"` + message + `"}}`
		upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 400, Header: http.Header{"X-Should-Retry": {"false"}}, Body: io.NopCloser(strings.NewReader(body))}}
		svc := newForwardPartialUsageServiceForTest(upstream)
		svc.cfg.Gateway.FailoverOn400 = true
		svc.rateLimitService = NewRateLimitService(repo, nil, svc.cfg, nil, nil)
		parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"hello"}]}`)), PlatformAnthropic)
		require.NoError(t, err)
		_, err = svc.Forward(c.Request.Context(), c, account, parsed)
		require.Error(t, err)
		var f *UpstreamFailoverError
		require.NotErrorAs(t, err, &f)
		require.Equal(t, 400, rec.Code)
		require.JSONEq(t, body, rec.Body.String())
		require.Zero(t, repo.tempUnschedCalls)
		require.Zero(t, repo.rateLimitCalls)
	}
}
