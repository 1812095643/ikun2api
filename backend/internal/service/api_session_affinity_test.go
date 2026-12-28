//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAPISessionAffinity_ExplicitPrecedenceAndOwnerIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bodies := []struct {
		name string
		body string
	}{
		{"cache_key", `{"prompt_cache_key":"cache-session","metadata":{"session_id":"metadata-session"},"messages":[{"role":"user","content":"hello"}]}`},
		{"metadata", `{"metadata":{"session_id":"metadata-session"},"messages":[{"role":"user","content":"hello"}]}`},
		{"claude_metadata", `{"metadata":{"user_id":"user_device_account__session_123e4567-e89b-12d3-a456-426614174000"},"messages":[{"role":"user","content":"hello"}]}`},
		{"content", `{"messages":[{"role":"user","content":"hello"}]}`},
	}
	for _, tc := range bodies {
		t.Run(tc.name, func(t *testing.T) {
			claude := &GatewayService{}
			openai := &OpenAIGatewayService{}
			var claudeHashes, openaiHashes [2]string
			for i, owner := range []int64{11, 22} {
				parsed := mustParseSessionHashRequest(t, tc.body, &SessionContext{APIKeyID: owner})
				claudeHashes[i] = claude.GenerateSessionHash(parsed)
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				c.Set("api_key", &APIKey{ID: owner})
				openaiHashes[i] = openai.GenerateSessionHash(c, []byte(tc.body))
				c.Request.Header.Set("session_id", "header-session")
				parsed.SessionContext.SessionID = ExplicitSessionIDFromHeaders(c)
				require.Equal(t, claude.hashContent(scopeSessionSeed("header-session", owner)), claude.GenerateSessionHash(parsed))
				want, _ := deriveOpenAISessionHashes(scopeSessionSeed("header-session", owner))
				require.Equal(t, want, openai.GenerateSessionHash(c, []byte(tc.body)))
			}
			require.NotEqual(t, claudeHashes[0], claudeHashes[1])
			require.NotEqual(t, openaiHashes[0], openaiHashes[1])
		})
	}
	body := []byte(bodies[0].body)
	require.Equal(t, "cache-session", explicitBodySessionID(body), "prompt_cache_key precedes metadata")
}

func TestAPISessionAffinity_AppendedHistories(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, first, later string
	}{
		{"claude", `{"system":"stable","messages":[{"role":"user","content":[{"type":"text","text":"hello","cache_control":{"type":"ephemeral"}}]}]}`, `{"system":"stable","messages":[{"role":"user","content":[{"type":"text","text":"hello"}]},{"role":"assistant","content":"hi"},{"role":"user","content":[{"type":"text","text":"next","cache_control":{"type":"ephemeral"}}]}]}`},
		{"chat", `{"model":"gpt-5.1","messages":[{"role":"system","content":"stable"},{"role":"user","content":"hello"}]}`, `{"model":"gpt-5.1","messages":[{"role":"system","content":"stable"},{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"user","content":"next"}]}`},
		{"responses", `{"model":"gpt-5.1","input":[{"role":"user","content":"hello"}]}`, `{"model":"gpt-5.1","input":[{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"developer","content":"later reminder"},{"role":"user","content":"next"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := &SessionContext{APIKeyID: 11}
			gateway := &GatewayService{}
			protocol := "responses"
			if tc.name != "responses" {
				protocol = PlatformAnthropic
			}
			first, err := ParseGatewayRequest(NewRequestBodyRef([]byte(tc.first)), protocol)
			require.NoError(t, err)
			later, err := ParseGatewayRequest(NewRequestBodyRef([]byte(tc.later)), protocol)
			require.NoError(t, err)
			first.SessionContext, later.SessionContext = owner, owner
			require.Equal(t, gateway.GenerateSessionHash(first), gateway.GenerateSessionHash(later))
			if tc.name == "claude" {
				return
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Set("api_key", &APIKey{ID: 11})
			svc := &OpenAIGatewayService{}
			require.Equal(t, svc.GenerateSessionHash(c, []byte(tc.first)), svc.GenerateSessionHash(c, []byte(tc.later)))
		})
	}
}

func TestAPISessionAffinity_OpenAISaturationAndFailure(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "weighted"} {
		t.Run(mode, func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			ctx := context.Background()
			groupID := int64(11)
			accounts := []Account{
				{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 100, GroupIDs: []int64{groupID}},
				{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 0, GroupIDs: []int64{groupID}},
			}
			cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:session": 1}}
			var acquired []int64
			concurrency := schedulerTestConcurrencyCache{
				acquireResults: map[int64]bool{1: false, 2: true},
				waitCounts:     map[int64]int{1: 999}, acquiredIDs: &acquired,
				loadMap: map[int64]*AccountLoadInfo{1: {AccountID: 1, LoadRate: 100}, 2: {AccountID: 2, LoadRate: 0}},
			}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cfg.Gateway.Scheduling.LoadBatchEnabled = true
			cfg.Gateway.Scheduling.StickySessionMaxWaiting = 1
			cfg.Gateway.Scheduling.StickySessionWaitTimeout = time.Second
			cfg.Gateway.OpenAIScheduler.StickyEscapeEnabled = true
			cfg.Gateway.OpenAIScheduler.StickyEscapeTTFTMs = 1
			cfg.Gateway.OpenAIWS.LBTopK = 1
			enabled, weighted := "false", "false"
			if mode != "legacy" {
				enabled = "true"
			}
			if mode == "weighted" {
				weighted = "true"
			}
			svc := &OpenAIGatewayService{
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cache: cache, cfg: cfg,
				rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService(enabled, weighted),
				concurrencyService: NewConcurrencyService(concurrency), openaiAccountStats: newOpenAIAccountRuntimeStats(),
			}
			slow := 100000
			svc.openaiAccountStats.report(1, true, &slow)
			selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", "session", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.Equal(t, int64(2), selection.Account.ID)
			require.True(t, selection.Acquired)
			require.Nil(t, selection.WaitPlan)
			require.Contains(t, acquired, int64(2))
			require.Equal(t, int64(2), cache.sessionBindings["openai:session"])
			selection.ReleaseFunc()

			cache.sessionBindings["openai:session"] = 1

			selection, _, err = svc.SelectAccountWithScheduler(ctx, &groupID, "", "session", "gpt-5.1", map[int64]struct{}{1: {}}, OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.Equal(t, int64(2), selection.Account.ID)
			require.True(t, selection.Acquired)
			require.Equal(t, int64(2), cache.sessionBindings["openai:session"], "failed account must rebind")
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		})
	}
}

func TestAPISessionAffinity_ClaudeSaturationAndFailure(t *testing.T) {
	for _, routed := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "model_route"}[routed], func(t *testing.T) {
			groupID := int64(11)
			group := &Group{ID: groupID, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true}
			if routed {
				group.ModelRoutingEnabled = true
				group.ModelRouting = map[string][]int64{"claude-sonnet-4-6": {1, 2}}
			}
			accounts := []Account{
				{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 100, GroupIDs: []int64{groupID}},
				{ID: 2, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 0, GroupIDs: []int64{groupID}},
			}
			repo := &mockAccountRepoForPlatform{accounts: accounts, accountsByID: map[int64]*Account{1: &accounts[0], 2: &accounts[1]}}
			cache := &mockGatewayCacheForPlatform{sessionBindings: map[string]int64{"session": 1}}
			var acquired []int64
			concurrency := schedulerTestConcurrencyCache{acquireResults: map[int64]bool{1: false, 2: true}, waitCounts: map[int64]int{1: 999}, acquiredIDs: &acquired}
			cfg := testConfig()
			cfg.Gateway.Scheduling.LoadBatchEnabled = true
			cfg.Gateway.Scheduling.StickySessionMaxWaiting = 1
			svc := &GatewayService{accountRepo: repo, groupRepo: &mockGroupRepoForGateway{groups: map[int64]*Group{groupID: group}}, cache: cache, cfg: cfg, concurrencyService: NewConcurrencyService(concurrency)}
			ctx := context.WithValue(context.Background(), ctxkey.Group, group)
			selection, err := svc.SelectAccountWithLoadAwareness(ctx, &groupID, "session", "claude-sonnet-4-6", nil, "", 0)
			require.NoError(t, err)
			require.Equal(t, int64(2), selection.Account.ID)
			require.True(t, selection.Acquired)
			require.Nil(t, selection.WaitPlan)
			require.Contains(t, acquired, int64(2))
			require.Equal(t, int64(2), cache.sessionBindings["session"])
			selection.ReleaseFunc()

			cache.sessionBindings["session"] = 1
			selection, err = svc.SelectAccountWithLoadAwareness(ctx, &groupID, "session", "claude-sonnet-4-6", map[int64]struct{}{1: {}}, "", 0)
			require.NoError(t, err)
			require.Equal(t, int64(2), selection.Account.ID)
			require.True(t, selection.Acquired)
			require.Equal(t, int64(2), cache.sessionBindings["session"])
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		})
	}
}

func TestAPISessionAffinity_ContentDoesNotIdentifyWSState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set("api_key", &APIKey{ID: 11})
	svc := &OpenAIGatewayService{}
	body := []byte(`{"model":"gpt-5.1","input":[{"role":"user","content":"same task"}]}`)
	require.NotEmpty(t, svc.GenerateSessionHash(c, body), "history is an account-routing hint")
	require.Empty(t, svc.GenerateExplicitSessionHash(c, body), "history must not identify retained WS state")
	require.Empty(t, svc.openAIWSLineageSessionHashFromContext(c, body))
	scope, thread := resolveOpenAIWSExecutionScope(c, body, 11)
	require.Empty(t, scope)
	require.Empty(t, thread)

	body = []byte(`{"prompt_cache_key":"explicit-session","input":"same task"}`)
	hash := svc.GenerateExplicitSessionHash(c, body)
	want, _ := deriveOpenAISessionHashes(scopeSessionSeed("explicit-session", 11))
	require.Equal(t, want, hash, "HTTP-to-WS raw cache-key fallback must use the same owner namespace")
	require.Equal(t, hash, svc.openAIWSLineageSessionHashFromContext(c, body))
	c.Set("api_key", &APIKey{ID: 22})
	require.NotEqual(t, hash, svc.GenerateExplicitSessionHash(c, body))
}

func TestAPISessionAffinity_GuardianUsesParentOwnerNamespace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set("api_key", &APIKey{ID: 11})
	c.Request.Header.Set(openAISubagentHeader, "guardian")
	c.Request.Header.Set(codexParentThreadIDHeader, "parent-session")
	ctx := WithOpenAIGuardianParentAffinity(context.Background(), c, nil, codexAutoReviewModel)
	affinity, ok := openAIGuardianParentAffinityFromContext(ctx)
	require.True(t, ok)
	c.Request.Header.Set("session_id", "parent-session")
	require.Equal(t, (&OpenAIGatewayService{}).GenerateSessionHash(c, nil), affinity.currentSessionHash)
	c.Set("api_key", &APIKey{ID: 22})
	other, ok := openAIGuardianParentAffinityFromContext(WithOpenAIGuardianParentAffinity(context.Background(), c, nil, codexAutoReviewModel))
	require.True(t, ok)
	require.NotEqual(t, affinity.currentSessionHash, other.currentSessionHash)
}
