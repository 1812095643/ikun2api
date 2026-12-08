//go:build unit

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	gocache "github.com/patrickmn/go-cache"
	"github.com/stretchr/testify/require"
)

type webTestSettings struct {
	SettingRepository
	enabled   bool
	updatedAt time.Time
}

func (r *webTestSettings) GetValue(context.Context, string) (string, error) {
	if r.enabled {
		return "true", nil
	}
	return "false", nil
}

func (r *webTestSettings) Get(ctx context.Context, key string) (*Setting, error) {
	value, err := r.GetValue(ctx, key)
	return &Setting{Value: value, UpdatedAt: r.updatedAt}, err
}

func (r *webTestSettings) SetMultiple(_ context.Context, values map[string]string) error {
	if value, ok := values[SettingKeyClaudeWebEnabled]; ok {
		r.enabled = value == "true"
	}
	return nil
}

type webTestAccounts struct {
	AccountRepository
	created    []*Account
	duplicates []Account
	current    *Account
}

func (r *webTestAccounts) GetByID(context.Context, int64) (*Account, error) {
	return r.current, nil
}

func (r *webTestAccounts) FindByExtraField(context.Context, string, any) ([]Account, error) {
	return r.duplicates, nil
}
func (r *webTestAccounts) Create(_ context.Context, a *Account) error {
	a.ID = int64(len(r.created) + 1)
	r.created = append(r.created, a)
	return nil
}

type webTestProxies struct{ ProxyRepository }

func (*webTestProxies) GetByID(context.Context, int64) (*Proxy, error) {
	return &Proxy{ID: 1, Protocol: "http", Host: "127.0.0.1", Port: 19876, Status: StatusActive}, nil
}

type webTestEncryption struct{}

func (webTestEncryption) Encrypt(s string) (string, error) {
	return base64.RawStdEncoding.EncodeToString([]byte(s)), nil
}
func (webTestEncryption) Decrypt(s string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(s)
	return string(raw), err
}

type webTestUpstream struct {
	quota     string
	calls     int
	t         *testing.T
	rotations []string
}

func (u *webTestUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	u.calls++
	if req.Method != http.MethodGet {
		u.t.Fatal("adding an account generated a write request")
	}
	if proxy != "http://127.0.0.1:19876" {
		u.t.Fatalf("account proxy not reused: %s", proxy)
	}
	body := u.quota
	if req.URL.Path == "/api/account" {
		body = `{"email_address":"test@example.invalid","memberships":[{"organization":{"uuid":"org-test","analytics_subscription_plan":"claude_pro","capabilities":["chat"],"claude_ai_bootstrap_models_config":[{"model":"claude-sonnet-4-6","name":"Sonnet","inactive":false}]}}]}`
	}
	header := make(http.Header)
	if u.calls <= len(u.rotations) {
		if u.calls > 1 {
			cookie, err := req.Cookie("sessionKey")
			if err != nil || cookie.Value != u.rotations[u.calls-2] {
				u.t.Fatal("额度查询未沿用账号接口换发的凭据")
			}
		}
		header.Add("Set-Cookie", (&http.Cookie{Name: "sessionKey", Value: u.rotations[u.calls-1], Path: "/", Secure: true}).String())
	}
	return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}
func (u *webTestUpstream) DoWithTLS(r *http.Request, p string, id int64, c int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(r, p, id, c)
}

func TestClaudeWebCreationQuotaAndInitialScheduling(t *testing.T) {
	for _, test := range []struct {
		name      string
		batch     bool
		quota     string
		created   bool
		scheduled bool
	}{
		{"available single", false, `{"five_hour":{"utilization":0},"seven_day":{"utilization":20}}`, true, true},
		{"exhausted single", false, `{"five_hour":{"utilization":0},"seven_day":{"utilization":100}}`, false, false},
		{"missing weekly batch", true, `{"five_hour":{"utilization":0}}`, true, false},
		{"exhausted batch", true, `{"five_hour":{"utilization":100},"seven_day":{"utilization":20}}`, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if test.created {
				mock.ExpectExec("SELECT pg_advisory_lock_shared").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("SELECT pg_advisory_unlock_shared").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			accounts := &webTestAccounts{}
			settings := &SettingService{settingRepo: &webTestSettings{enabled: true}}
			finalKey := "sk-ant-sid01-" + strings.Repeat("y", 40)
			upstream := &webTestUpstream{t: t, quota: test.quota, rotations: []string{"temporary-cookie", finalKey}}
			cfg := &config.Config{}
			cfg.JWT.Secret = "local-unit-test-key"
			settings.claudeWeb = NewClaudeWebService(db, settings, accounts, &webTestProxies{}, upstream, cfg, webTestEncryption{})
			admin := &adminServiceImpl{accountRepo: accounts, settingService: settings}
			proxy := int64(1)
			key := "sk-ant-sid01-" + strings.Repeat("x", 40)
			account, err := admin.CreateAccount(context.Background(), &CreateAccountInput{Name: "Web test", Platform: PlatformAnthropic, Type: AccountTypeWeb, Credentials: map[string]any{"session_key": key}, ProxyID: &proxy, Concurrency: 2, AllowUnverifiedClaudeWeb: test.batch})
			if test.created {
				if err != nil {
					t.Fatal(err)
				}
				if len(accounts.created) != 1 || account.Schedulable != test.scheduled {
					t.Fatalf("initial persisted scheduling=%v, want %v", account.Schedulable, test.scheduled)
				}
				sealed := account.GetCredential("session_key")
				plain, decryptErr := (webTestEncryption{}).Decrypt(sealed)
				if sealed == key || sealed == finalKey || decryptErr != nil || plain != finalKey {
					t.Fatal("没有加密保存验证后换发的最终凭据")
				}
				if account.Extra[claudeWebIdentityKey] != settings.claudeWeb.hash([]byte(finalKey)) || len(account.GroupIDs) != 0 {
					t.Fatal("保存的身份摘要没有更新，或未选分组时被自动绑定")
				}
			} else if err == nil || len(accounts.created) != 0 {
				t.Fatal("single invalid quota created an account")
			}
			if upstream.calls != 2 {
				t.Fatalf("verification calls=%d, want account + usage", upstream.calls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClaudeWebClosedSkipsQueriesAndKeepsOAuth(t *testing.T) {
	settings := &SettingService{settingRepo: &webTestSettings{enabled: false}}
	gateway := &GatewayService{settingService: settings}
	web := &Account{ID: 2, Platform: PlatformAnthropic, Type: AccountTypeWeb}
	oauth := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeOAuth}
	if gateway.isModelSupportedByAccountWithContext(context.Background(), web, "claude-sonnet-4-6") {
		t.Fatal("closed Web was selectable")
	}
	if !gateway.isModelSupportedByAccountWithContext(context.Background(), oauth, "claude-sonnet-4-6") {
		t.Fatal("closing Web affected OAuth")
	}
	called := 0
	settings.stopClaudeWebAccounts = func(ctx context.Context) error {
		if settings.IsClaudeWebEnabled(ctx) {
			t.Fatal("停调前必须先关闭 Web 准入")
		}
		called++
		return nil
	}
	for _, updates := range []map[string]string{nil, {SettingKeyClaudeWebEnabled: "true"}, {SettingKeyClaudeWebEnabled: "false"}} {
		if err := settings.persistSystemSettings(context.Background(), updates); err != nil {
			t.Fatal(err)
		}
	}
	if called != 1 {
		t.Fatalf("persisted stop calls=%d, want 1", called)
	}
}

func TestClaudeWebEnableRevalidatesMissingAccountMetadata(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	settings := &SettingService{settingRepo: &webTestSettings{enabled: true}}
	upstream := &webTestUpstream{
		t: t, quota: `{"five_hour":{"utilization":0},"seven_day":{"utilization":3}}`,
		rotations: []string{"temporary-cookie", "final-cookie"},
	}
	web := NewClaudeWebService(db, settings, nil, &webTestProxies{}, upstream, &config.Config{}, webTestEncryption{})
	proxy := int64(1)
	original, _ := web.encryptor.Encrypt("old-cookie")
	rotated, _ := web.encryptor.Encrypt("final-cookie")
	account := &Account{ID: 5, ProxyID: &proxy, Platform: PlatformAnthropic, Type: AccountTypeWeb, Credentials: map[string]any{"session_key": original}}
	want, _ := json.Marshal(map[string]any{
		"email": "test@example.invalid", "org_uuid": "org-test", "session_key": rotated,
		"model_mapping": map[string]any{"claude-sonnet-4-6": "claude-sonnet-4-6"},
	})
	mock.ExpectExec("UPDATE accounts SET extra").WithArgs(sqlmock.AnyArg(), nil, account.ID, original, proxy, SchedulerOutboxEventAccountChanged, want, []byte("null")).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := web.validateEnable(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeWebScopeWithoutHistorySkipsProtocolParsing(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	web := &ClaudeWebService{db: db, hashKey: []byte("new-scope")}
	parsed := &ParsedRequest{SessionContext: &SessionContext{APIKeyID: 5}, Body: NewRequestBodyRef([]byte(`{"messages":[1]}`))}
	ctx := context.WithValue(context.Background(), claudeWebUserScopeKey{}, int64(3))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	mock.ExpectQuery("SELECT EXISTS").WithArgs(web.hash([]byte("3:5:0"))).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	binding, err := web.binding(ctx, c, parsed, true)
	if err != nil || binding == nil || binding.AccountID != 0 || binding.Config != "" {
		t.Fatalf("没有 Web 历史时不应解析协议：绑定=%+v，错误=%v", binding, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeWebSyncModelCatalogRefreshesDefaultMappingWithoutTouchingAllowlist(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "默认目录", true: "手工映射"}[custom], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			upstream := &webTestUpstream{t: t}
			settings := &SettingService{settingRepo: &webTestSettings{enabled: true}}
			web := NewClaudeWebService(db, settings, nil, &webTestProxies{}, upstream, &config.Config{}, webTestEncryption{})
			settings.claudeWeb = web
			proxy := int64(1)
			sealed, _ := web.encryptor.Encrypt("original")
			previous := []claudeweb.AccountModel{{ID: "claude-old"}}
			mapping := claudeWebIdentityMapping(previous)
			want := []string{"claude-sonnet-4-6"}
			if custom {
				mapping = map[string]any{"private-alias": "claude-sonnet-4-6"}
				want = []string{"private-alias"}
			}
			account := &Account{
				ID: 15, Platform: PlatformAnthropic, Type: AccountTypeWeb, ProxyID: &proxy,
				Credentials: map[string]any{"session_key": sealed, "org_uuid": "org-test", "model_mapping": mapping},
				Extra: map[string]any{
					"claude_web_models":           previous,
					AccountModelAllowlistExtraKey: GroupModelAllowlist{Enabled: true, Models: []string{"claude-old"}},
				},
			}
			expectedExtra, _ := json.Marshal(map[string]any{"claude_web_models": []claudeweb.AccountModel{{ID: "claude-sonnet-4-6", Name: "Sonnet"}}})
			if custom {
				mock.ExpectExec("UPDATE accounts SET extra").
					WithArgs(expectedExtra, nil, account.ID, sealed, proxy, SchedulerOutboxEventAccountChanged, []byte("{}")).
					WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				expectedMapping, _ := json.Marshal(map[string]any{"model_mapping": map[string]any{"claude-sonnet-4-6": "claude-sonnet-4-6"}})
				oldMapping, _ := json.Marshal(mapping)
				mock.ExpectExec("UPDATE accounts SET extra").
					WithArgs(expectedExtra, nil, account.ID, sealed, proxy, SchedulerOutboxEventAccountChanged, expectedMapping, oldMapping).
					WillReturnResult(sqlmock.NewResult(0, 1))
			}
			catalog, err := (&AccountTestService{settingService: settings}).SyncUpstreamModelCatalog(context.Background(), account)
			require.NoError(t, err)
			require.Equal(t, want, catalog.Models)
			require.Equal(t, 1, upstream.calls, "手动同步只查询目录，不探测额度或生成消息")
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestClaudeWebGenerationAdmissionRechecksSettingsAndIdentity(t *testing.T) {
	model := "claude-sonnet-4-6"
	group := int64(3)
	settingsRepo := &webTestSettings{enabled: true}
	account := &Account{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"session_key": "sealed", "org_uuid": "original"},
		GroupIDs:    []int64{group}, Extra: map[string]any{"claude_web_models": []claudeweb.AccountModel{{ID: model}}},
	}
	current := *account
	web := &ClaudeWebService{accounts: &webTestAccounts{current: &current}, settings: &SettingService{settingRepo: settingsRepo}}
	check := func(want int) {
		t.Helper()
		err := web.admitGeneration(context.Background(), account, &group, model)
		if want == 0 {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || claudeWebErrorStatus(err, 0) != want {
			t.Fatalf("准入结果=%v，期望状态码=%d", err, want)
		}
	}
	check(0)
	settingsRepo.enabled = false
	check(http.StatusServiceUnavailable)
	settingsRepo.enabled, current.Schedulable = true, false
	check(http.StatusServiceUnavailable)
	current.Schedulable = true
	current.Credentials = map[string]any{"session_key": "changed", "org_uuid": "original"}
	check(http.StatusConflict)
	current.Credentials, current.GroupIDs = account.Credentials, nil
	check(http.StatusForbidden)
	current.GroupIDs = account.GroupIDs
	pausedUntil := time.Now().Add(time.Minute)
	current.RateLimitResetAt = &pausedUntil
	check(http.StatusTooManyRequests)
	err := web.admitGeneration(context.Background(), account, &group, model)
	require.Equal(t, 60, claudeWebRetryAfter(err, pausedUntil.Add(-59500*time.Millisecond)))
	current.Schedulable = false
	check(http.StatusServiceUnavailable)
	current.Schedulable = true
	current.TempUnschedulableUntil = &pausedUntil
	check(http.StatusServiceUnavailable)
	current.RateLimitResetAt = nil
	current.TempUnschedulableUntil = &pausedUntil
	check(http.StatusServiceUnavailable)
	current.TempUnschedulableUntil = nil
	current.Extra = map[string]any{
		"claude_web_models": account.Extra["claude_web_models"],
		"model_rate_limits": map[string]any{
			model: map[string]any{"rate_limit_reset_at": pausedUntil.Format(time.RFC3339)},
		},
	}
	check(http.StatusTooManyRequests)
	delete(current.Extra, "model_rate_limits")
	current.Extra[AccountModelAllowlistExtraKey] = GroupModelAllowlist{Enabled: true, Models: []string{"claude-opus-5-5"}}
	check(http.StatusForbidden)
}

func TestClaudeWebUpstreamErrorUsesExistingTempUnschedScopes(t *testing.T) {
	for _, scope := range []string{TempUnschedScopeModel, TempUnschedScopeAccount} {
		t.Run(scope, func(t *testing.T) {
			repo := &tempUnschedScopeRepoStub{}
			account := newTempUnschedScopeAccount(scope, map[string]any{"error_code": float64(http.StatusTooManyRequests)})
			account.Platform, account.Type = PlatformAnthropic, AccountTypeWeb
			model := "claude-opus-5-5"
			account.Credentials["org_uuid"] = "fixture-org"
			account.Credentials["model_mapping"] = map[string]any{"alias": model}
			svc := &ClaudeWebService{rateLimits: &RateLimitService{accountRepo: repo}}
			svc.applyWebAccountError(context.Background(), account, "alias", &claudeweb.CompletionError{
				StatusCode: http.StatusTooManyRequests, Err: errors.New("HTTP 429"),
				ResponseBody: []byte(`{"error":{"message":"temporarily unavailable"},"session_key":"secret-not-for-storage"}`),
			})
			var reason string
			if scope == TempUnschedScopeModel {
				require.Zero(t, repo.tempCalls)
				require.Len(t, repo.modelRateLimitCalls, 1)
				require.Equal(t, model, repo.modelRateLimitCalls[0].scope)
				reason = repo.modelRateLimitCalls[0].reason
			} else {
				require.Empty(t, repo.modelRateLimitCalls)
				require.Equal(t, 1, repo.tempCalls)
				reason = repo.tempReasons[0]
			}
			var state TempUnschedState
			require.NoError(t, json.Unmarshal([]byte(reason), &state))
			require.Equal(t, scope, state.Scope)
			require.Equal(t, "unavailable", state.MatchedKeyword)
			require.NotContains(t, reason, "secret-not-for-storage")
		})
	}
}

func TestClaudeWebQuotaExhaustionKeepsOrganizationCooldown(t *testing.T) {
	repo := &tempUnschedScopeRepoStub{}
	account := newTempUnschedScopeAccount(TempUnschedScopeModel, map[string]any{"error_code": float64(http.StatusTooManyRequests)})
	account.Platform, account.Type = PlatformAnthropic, AccountTypeWeb
	account.Credentials["org_uuid"] = "fixture-org"
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	svc := &ClaudeWebService{db: db, rateLimits: &RateLimitService{accountRepo: repo}}
	until := time.Now().Add(time.Hour)
	mock.ExpectExec("UPDATE accounts SET rate_limited_at").
		WithArgs(until, "fixture-org", SchedulerOutboxEventAccountChanged).
		WillReturnResult(sqlmock.NewResult(0, 1))
	svc.applyWebAccountError(context.Background(), account, "claude-opus-5-5", &claudeweb.CompletionError{
		StatusCode: http.StatusTooManyRequests, Err: errors.New("HTTP 429"),
		ResponseBody: []byte(`{"error":{"message":"temporarily unavailable"}}`),
		RetryAt:      until, QuotaResetAt: until,
	})
	require.Empty(t, repo.modelRateLimitCalls)
	require.Zero(t, repo.tempCalls)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestClaudeWebEditClearsTempUnschedWithoutReplacingSessionKey(t *testing.T) {
	account := &Account{Platform: PlatformAnthropic, Type: AccountTypeWeb, Credentials: map[string]any{
		"session_key": "existing-sealed-key", "temp_unschedulable_enabled": true,
	}}
	input := &UpdateAccountInput{Credentials: map[string]any{}}
	require.NoError(t, (&adminServiceImpl{}).prepareClaudeWebAccountEdit(context.Background(), account, input))
	require.Equal(t, map[string]any{"session_key": "existing-sealed-key"}, input.Credentials)
}

type webSchedulingSessionCache struct {
	SessionLimitCache
	active string
}

func (c *webSchedulingSessionCache) RegisterSession(_ context.Context, _ int64, id string, max int, _ time.Duration) (bool, error) {
	if max != 1 || (c.active != "" && c.active != id) {
		return false, nil
	}
	c.active = id
	return true, nil
}

func (c *webSchedulingSessionCache) UnregisterSession(_ context.Context, _ int64, id string) error {
	if c.active == id {
		c.active = ""
	}
	return nil
}

func TestClaudeWebSharedSchedulingControls(t *testing.T) {
	ctx := context.Background()
	account := &Account{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb,
		Extra: map[string]any{"max_sessions": 1, "base_rpm": 3, "rpm_sticky_buffer": 1, "window_cost_limit": 10, "window_cost_sticky_reserve": 2}}
	s := &GatewayService{sessionLimitCache: &webSchedulingSessionCache{}}
	windowEnd := time.Now().Add(time.Hour)
	account.SessionWindowEnd = &windowEnd
	require.Equal(t, windowEnd.Add(-5*time.Hour), account.GetCurrentWindowStartTime())
	capped := context.WithValue(ctx, windowCostPrefetchContextKey, map[int64]float64{account.ID: 11})
	require.False(t, s.isAccountSchedulableForWindowCost(capped, account, false))
	require.True(t, s.isAccountSchedulableForWindowCost(capped, account, true))
	bound := context.WithValue(capped, claudeWebBindingKey{}, &claudeWebBinding{AccountID: account.ID})
	require.True(t, s.isAccountSchedulableForWindowCost(bound, account, false))
	capped = context.WithValue(ctx, rpmPrefetchContextKey, map[int64]int{account.ID: 4})
	require.False(t, s.isAccountSchedulableForRPM(capped, account, true))

	firstBinding := &claudeWebBinding{Client: "scoped-session"}
	firstBinding.NewID = "first-database-id"
	first := context.WithValue(ctx, claudeWebBindingKey{}, firstBinding)
	replay := context.WithValue(ctx, claudeWebBindingKey{}, &claudeWebBinding{ID: firstBinding.NewID, Client: firstBinding.Client})
	concurrent := context.WithValue(ctx, claudeWebBindingKey{}, &claudeWebBinding{NewID: "different-candidate", Client: firstBinding.Client})
	require.Equal(t, claudeWebSchedulingSessionID(first), claudeWebSchedulingSessionID(concurrent))
	second := context.WithValue(ctx, claudeWebBindingKey{}, &claudeWebBinding{NewID: "another-chat"})
	require.True(t, s.checkAndRegisterSession(first, account, "first-message-hash"))
	require.True(t, s.checkAndRegisterSession(replay, account, "follow-up-message-hash"))
	require.False(t, s.checkAndRegisterSession(second, account, "new-chat-hash"))
	s.ReleaseAccountSession(context.WithoutCancel(first), account, "")
	require.True(t, s.checkAndRegisterSession(second, account, "new-chat-hash"))
}

func TestClaudeWebModelsCacheFollowsFeatureSwitch(t *testing.T) {
	group := int64(4)
	model := "claude-sonnet-4-6"
	accounts := []Account{
		{Platform: PlatformAnthropic, Type: AccountTypeWeb,
			Credentials: map[string]any{"model_mapping": map[string]any{"web-alias": model}},
			Extra:       map[string]any{"claude_web_models": []claudeweb.AccountModel{{ID: model}}},
		},
		{Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"api-alias": model}}},
	}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{group: accounts}}
	settingsRepo := &webTestSettings{enabled: true}
	gateway := &GatewayService{accountRepo: repo, settingService: &SettingService{settingRepo: settingsRepo}, modelsListCache: gocache.New(0, 0)}
	now := time.Now()
	for _, tc := range []struct {
		enabled bool
		version time.Time
		want    string
	}{
		{true, now, "api-alias,web-alias"}, {false, now, "api-alias"}, {false, now, "api-alias"},
		{true, now.Add(time.Second), "api-alias"}, {true, now.Add(time.Second), "api-alias"},
	} {
		settingsRepo.enabled, settingsRepo.updatedAt = tc.enabled, tc.version
		if !tc.version.Equal(now) {
			repo.byGroup[group] = accounts[1:]
		}
		if got := strings.Join(gateway.GetAvailableModels(context.Background(), &group, PlatformAnthropic), ","); got != tc.want {
			t.Fatalf("Web 开关=%v，目录=%q，期望=%q", tc.enabled, got, tc.want)
		}
	}
	if calls := repo.listByGroupCalls.Load(); calls != 3 {
		t.Fatalf("同一开关状态未复用目录缓存：查询 %d 次", calls)
	}
	gateway.InvalidateAvailableModelsCache(&group, PlatformAnthropic)
	if len(gateway.modelsListCache.Items()) != 0 {
		t.Fatal("账号变化未清除目录缓存")
	}
}

func TestClaudeWebBillingReplayUsesOriginalEventID(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "new-client-request")
	ctx = context.WithValue(ctx, ctxkey.RequestID, "new-local-request")
	if got := resolveUsageBillingRequestID(ctx, "claude_web:original-turn"); got != "claude_web:original-turn" {
		t.Fatalf("replay generated a new billing ID: %s", got)
	}
}

func TestClaudeWebStreamPreservesToolIDsAndEventOrder(t *testing.T) {
	response := map[string]any{"id": "msg_same", "model": "claude-sonnet-4-6", "content": []map[string]any{{"type": "tool_use", "id": "toolu_stable", "name": "Read", "input": map[string]any{"path": "a"}}}, "stop_reason": "tool_use", "usage": map[string]any{"input_tokens": 10, "output_tokens": 5}}
	render := func() string {
		writer := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(writer)
		if err := deliverClaudeWeb(c, true, response, nil); err != nil {
			t.Fatal(err)
		}
		return writer.Body.String()
	}
	first, second := render(), render()
	if first != second {
		t.Fatal("replay changed SSE payload or tool ID")
	}
	names := []string{}
	for _, line := range strings.Split(first, "\n") {
		if strings.HasPrefix(line, "event: ") {
			names = append(names, strings.TrimPrefix(line, "event: "))
		}
		if strings.HasPrefix(line, "data: ") && !json.Valid([]byte(strings.TrimPrefix(line, "data: "))) {
			t.Fatal("SSE payload is not JSON")
		}
	}
	want := "message_start,content_block_start,content_block_delta,content_block_stop,message_delta,message_stop"
	if strings.Join(names, ",") != want || !strings.Contains(first, "toolu_stable") {
		t.Fatalf("SSE order: %v", names)
	}
}

func TestClaudeWebUnknownTurnRecoversRefusalReadOnly(t *testing.T) {
	web := &ClaudeWebService{hashKey: []byte("scope-unit-test")}
	binding := &claudeWebBinding{WebID: "10000000-0000-4000-8000-000000000001", Parent: "00000000-0000-4000-8000-000000000000"}
	prompt := "Original prompt"
	turn := &claudeWebTurn{PromptHash: web.hash([]byte(prompt))}
	client := claudeweb.NewClient(context.Background(), "test-session", "org", func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet {
			t.Fatal("recovery regenerated a request")
		}
		body := `{"uuid":"10000000-0000-4000-8000-000000000001","chat_messages":[{"uuid":"human","parent_message_uuid":"00000000-0000-4000-8000-000000000000","sender":"human","text":"Original prompt"},{"uuid":"assistant","parent_message_uuid":"human","sender":"assistant","stop_reason":"refusal","content":[{"type":"text","text":"I cannot help with that.","start_timestamp":"start","stop_timestamp":"stop"}]}]}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	text, err := web.recoverTurn(context.Background(), client, binding, turn, nil)
	if err != nil || text != "I cannot help with that." || turn.StopReason != "refusal" {
		t.Fatalf("refusal recovery: text=%q, stop=%q, error=%v", text, turn.StopReason, err)
	}
}
