//go:build unit

package service

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/pkg/tlsfingerprint"
	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type webPolicyRepository struct {
	rateLimitAccountRepoStub
	overloadCalls int
}

func (r *webPolicyRepository) SetOverloaded(context.Context, int64, time.Time) error {
	r.overloadCalls++
	return nil
}

func TestClaudeWebErrorsFollowSharedAccountPolicy(t *testing.T) {
	for _, test := range []struct {
		name                  string
		status                int
		body                  string
		permanent, overloaded bool
	}{
		{"参数错误", 400, `{"error":{"message":"bad parameter"}}`, false, false},
		{"组织禁用", 400, `{"error":{"message":"organization has been disabled"}}`, true, false},
		{"需要身份验证", 400, `{"error":{"message":"identity verification is required"}}`, true, false},
		{"凭据失效", 401, `{"error":{"message":"account_session_invalid"}}`, true, false},
		{"支付受限", 402, `{"error":{"message":"payment required"}}`, true, false},
		{"权限失效", 403, `{"error":{"message":"account disabled"}}`, true, false},
		{"边缘拦截", 403, "error code: 1010", false, false},
		{"上游故障", 500, `{"error":{"message":"internal server error"}}`, false, false},
		{"服务过载", 529, `{"error":{"message":"overloaded"}}`, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &webPolicyRepository{}
			limits := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			web := &ClaudeWebService{accounts: repo, rateLimits: limits}
			account := &Account{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb, Credentials: map[string]any{"session_key": "sealed"}}
			web.applyWebAccountError(context.Background(), account, "claude-opus-5-5", &claudeweb.CompletionError{
				StatusCode: test.status, Err: errors.New("upstream"), ResponseBody: []byte(test.body),
			})
			require.Equal(t, test.permanent, repo.setErrorCalls == 1)
			require.Equal(t, test.overloaded, repo.overloadCalls == 1)
		})
	}
	for _, test := range []struct {
		name     string
		err      error
		canceled bool
		pause    bool
	}{
		{"短暂中断", io.EOF, false, false},
		{"代理认证", errors.New("proxy authentication required (407)"), false, true},
		{"DNS故障", errors.New("dial tcp: lookup proxy.invalid: no such host"), false, true},
		{"客户端取消", context.Canceled, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &transportTempUnschedRepoStub{}
			web := &ClaudeWebService{accounts: repo}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.canceled {
				cancel()
			}
			web.applyWebAccountError(ctx, &Account{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb}, "model", &claudeweb.TransportError{Err: test.err})
			require.Equal(t, test.pause, repo.calls == 1)
		})
	}
}

func TestClaudeWebRetriesSameAccountOnceBeforeSwitching(t *testing.T) {
	const model = "claude-opus-5-5"
	group := int64(17)
	account := &Account{
		ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb, Status: StatusActive, Schedulable: true,
		GroupIDs:    []int64{group},
		Credentials: map[string]any{"session_key": "sealed-session", "org_uuid": "fixture-org"},
		Extra:       map[string]any{ClaudeWebModelsExtraKey: []claudeweb.AccountModel{{ID: model}}},
	}
	web := &ClaudeWebService{
		accounts: &webTestAccounts{current: account},
		settings: &SettingService{settingRepo: &webTestSettings{enabled: true}},
	}
	parsed := &ParsedRequest{GroupID: &group, Model: model}
	upstreamError := func() error {
		return &claudeweb.CompletionError{StatusCode: http.StatusServiceUnavailable, UpstreamStage: "completion", Err: errors.New("fixture 503")}
	}
	shouldRetry := func(err error) bool { return claudeWebRejectedBeforeGeneration(err, false) }

	for _, test := range []struct {
		name       string
		secondOkay bool
	}{
		{name: "原账号第二次成功", secondOkay: true},
		{name: "原账号第二次仍失败后交给调度切号"},
	} {
		t.Run(test.name, func(t *testing.T) {
			attempts := 0
			usedRetry := false
			run := func() error {
				attempts++
				if attempts == 1 || !test.secondOkay {
					return upstreamError()
				}
				return nil
			}
			err := web.retryWebAccountOperation(context.Background(), account, parsed, &usedRetry, run, shouldRetry)
			require.Equal(t, 2, attempts)
			require.True(t, usedRetry)
			if test.secondOkay {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			switchSignal := newClaudeWebAccountSwitch(claudeWebBinding{AccountID: account.ID}, http.StatusServiceUnavailable, err)
			require.Equal(t, ClaudeWebAccountFailoverReason, switchSignal.signal.Reason)
			require.False(t, switchSignal.signal.RetryableOnSameAccount, "服务层已经重试过，handler 应开始切号")
		})
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusBadGateway, 529} {
		require.True(t, claudeWebRejectedBeforeGeneration(&claudeweb.CompletionError{StatusCode: status, UpstreamStage: "completion"}, false), status)
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout, 529} {
		require.True(t, claudeWebRejectedBeforeGeneration(&claudeweb.CompletionError{StatusCode: status, UpstreamStage: "stream"}, false), status)
		require.False(t, claudeWebRejectedBeforeGeneration(&claudeweb.CompletionError{StatusCode: status, UpstreamStage: "stream"}, true), status)
	}
	require.False(t, claudeWebRejectedBeforeGeneration(&claudeweb.CompletionError{StatusCode: http.StatusBadRequest, UpstreamStage: "stream"}, false))
	require.False(t, claudeWebRejectedBeforeGeneration(&claudeweb.CompletionError{StatusCode: http.StatusBadRequest, UpstreamStage: "completion"}, false))

	t.Run("上游已明确要求等待时不提前同号重试", func(t *testing.T) {
		usedRetry := false
		attempts := 0
		retryAt := time.Now().Add(time.Minute)
		err := web.retryWebAccountOperation(context.Background(), account, parsed, &usedRetry, func() error {
			attempts++
			return &claudeweb.CompletionError{StatusCode: http.StatusTooManyRequests, RetryAt: retryAt}
		}, shouldRetry)
		require.Error(t, err)
		require.Equal(t, 1, attempts)
		require.False(t, usedRetry)
	})
}

func TestClaudeWebPublicErrorsUseEnglishWithoutChannelDetails(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 409, 413, 429, 500, 502, 503, 504, 529} {
		for _, streaming := range []bool{false, true} {
			r := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(r)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
			if streaming {
				stream := &claudeWebStream{c: c, id: "msg_fixture", model: "model"}
				c.Set("claude_web_stream", stream)
				stream.text("started")
			}
			err := &claudeweb.CompletionError{StatusCode: status, Err: errors.New("Web 上游 SK sessionKey=secret claude.ai proxy.invalid")}
			claudeWebResponseError(c, status, err)
			if streaming {
				_, recorded := c.Get(OpsStreamErrorKey)
				require.True(t, recorded)
			}
			body := r.Body.String()
			require.Contains(t, body, claudeWebErrorType(status))
			for _, blocked := range []string{"Web", "claude.ai", "sessionKey", "secret", "proxy.invalid"} {
				require.NotContains(t, body, blocked)
			}
			for _, r := range body {
				require.False(t, unicode.Is(unicode.Han, r))
			}
		}
	}
}

func TestClaudeWebAdmissionErrorsKeepHTTPStatus(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{ErrClaudeWebDisabled, 503}, {errClaudeWebSessionClosed, 409}, {ErrClaudeWebAccountChanged, 409},
		{&claudeweb.RequestError{Message: "Invalid request."}, 400},
	} {
		status, _, message := ClaudeWebClientError(409, test.err)
		require.Equal(t, test.status, status)
		require.NotContains(t, message, "Web")
	}
}

func TestClaudeWebBridgeHeadersUseTrustedRequestScope(t *testing.T) {
	account := newAnthropicAPIKeyAccountForTest()
	account.Credentials["base_url"] = "https://anthropic.example.com"
	account.Credentials[credKeyHeaderOverrideEnabled] = true
	account.Credentials[credKeyHeaderOverrides] = map[string]any{
		"x-gateway-api-key-id": "{{api_key_id}}", "x-gateway-group-id": "{{group_id}}",
		"x-gateway-request-id": "{{request_id}}", "x-ikun-api-key-id": "{{api_key_id}}",
	}
	group := int64(16)
	ctx := context.WithValue(context.Background(), ctxkey.RequestID, "request-fixture")
	ctx = WithHeaderOverrideRequestScope(ctx, 42, 11, &group)
	c := gatewayAnthropicBaseURLContext(t)
	for _, name := range []string{"X-Gateway-Api-Key-Id", "X-Gateway-Group-Id", "X-Gateway-Request-Id", "X-Ikun-Api-Key-Id"} {
		c.Request.Header.Set(name, "forged")
	}
	gateway := &GatewayService{cfg: &config.Config{}}
	body := []byte(`{"model":"claude-opus-5-5","max_tokens":64,"messages":[{"role":"user","content":"hello"}]}`)
	for _, passthrough := range []bool{false, true} {
		var request *http.Request
		var err error
		if passthrough {
			request, _, err = gateway.buildUpstreamRequestAnthropicAPIKeyPassthrough(ctx, c, account, body, "fixture-key")
		} else {
			request, _, err = gateway.buildUpstreamRequest(ctx, c, account, body, "fixture-key", "apikey", "claude-opus-5-5", false, false)
		}
		require.NoError(t, err)
		for name, want := range map[string]string{"x-gateway-api-key-id": "11", "x-gateway-group-id": "16", "x-gateway-request-id": "request-fixture", "x-ikun-api-key-id": "11"} {
			require.Equal(t, []string{want}, headerValuesFold(request.Header, name))
		}
	}
}

func TestClaudeWebCacheSettingsDefaultAndPercentageValidation(t *testing.T) {
	for _, raw := range []string{"", "NaN", "+Inf", "-1", "101", "bad"} {
		require.Equal(t, float64(90), parseClaudeWebCachePercent(raw))
	}
	for _, value := range []float64{0, 70, 80, 90, 95, 87.5, 100} {
		s := &SettingService{}
		updates, err := s.buildSystemSettingsUpdates(context.Background(), &SystemSettings{ClaudeWebSimulateCache: true, ClaudeWebCachePercent: value})
		require.NoError(t, err)
		require.Equal(t, "true", updates[SettingKeyClaudeWebSimulateCache])
		require.Equal(t, value, parseClaudeWebCachePercent(updates[SettingKeyClaudeWebCachePercent]))
	}
	for _, value := range []float64{-1, 101, math.NaN(), math.Inf(1)} {
		_, err := (&SettingService{}).buildSystemSettingsUpdates(context.Background(), &SystemSettings{ClaudeWebCachePercent: value})
		require.Error(t, err)
	}
	require.False(t, (&SettingService{}).IsClaudeWebSimulateCacheEnabled(context.Background()))
}

func TestClaudeWebCompatibleConversionKeepsForcedToolsAndImages(t *testing.T) {
	for _, protocol := range []string{"chat_completions", "responses"} {
		raw := []byte(`{"model":"claude-opus-5-5","max_output_tokens":64,"input":[{"role":"user","content":[{"type":"input_text","text":"read"},{"type":"input_image","image_url":"https://example.com/image.png"}]}],"tools":[{"type":"function","name":"Read","parameters":{"type":"object"}}],"tool_choice":{"type":"function","name":"Read"}}`)
		if protocol == "chat_completions" {
			raw = []byte(`{"model":"claude-opus-5-5","max_tokens":64,"messages":[{"role":"user","content":[{"type":"text","text":"read"},{"type":"image_url","image_url":{"url":"https://example.com/image.png"}}]}],"tools":[{"type":"function","function":{"name":"Read","parameters":{"type":"object"}}}],"tool_choice":{"type":"function","function":{"name":"Read"}}}`)
		}
		converted, _, err := (&GatewayService{}).compatMessagesBody(raw, protocol)
		require.NoError(t, err)
		prepared, err := claudeweb.PrepareMessages(converted)
		require.NoError(t, err)
		prompt, err := prepared.Prompt(prepared.History)
		require.NoError(t, err)
		require.True(t, prompt.ForceInline)
		require.Equal(t, []string{"https://example.com/image.png"}, prompt.Images)
		require.Contains(t, string(prepared.Request.ToolChoice), "Read")
	}
}

func TestClaudeWebCountTokensUsesLocalEstimateWithoutUpstream(t *testing.T) {
	raw := []byte(`{"model":"claude-opus-5-5","system":"short instruction","messages":[{"role":"user","content":"hello"}]}`)
	account := &Account{Platform: PlatformAnthropic, Type: AccountTypeWeb, Extra: map[string]any{ClaudeWebModelsExtraKey: []claudeweb.AccountModel{{ID: "claude-opus-5-5"}}}}
	parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
	require.NoError(t, err)
	r := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(r)
	c.Request = httptest.NewRequest("POST", "/v1/messages/count_tokens", nil)
	gateway := &GatewayService{}
	require.NoError(t, gateway.ForwardCountTokens(context.Background(), c, account, parsed))
	require.Equal(t, 200, r.Code)
	var response struct {
		InputTokens int `json:"input_tokens"`
	}
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &response))
	require.Equal(t, claudeweb.EstimateRequestTokens(raw), response.InputTokens)
	require.Positive(t, response.InputTokens)
}

func TestClaudeWebModelAliasesUseUpstreamCapabilitiesAndAllowlist(t *testing.T) {
	models := []claudeweb.AccountModel{{ID: "model-a", Thinking: true}, {ID: "model-b", Thinking: false}}
	account := &Account{Platform: PlatformAnthropic, Type: AccountTypeWeb, Credentials: map[string]any{"model_mapping": claudeWebIdentityMapping(models)}, Extra: map[string]any{ClaudeWebModelsExtraKey: models}}
	require.Equal(t, []string{"model-a", "model-a-thinking", "model-b"}, account.ClaudeWebSelectableModelIDs())
	require.True(t, account.claudeWebSupportsModel("model-a-thinking"))
	require.False(t, account.claudeWebSupportsModel("model-b-thinking"))
	account.Extra[AccountModelAllowlistExtraKey] = GroupModelAllowlist{Enabled: true, Models: []string{"model-b"}}
	require.False(t, account.claudeWebSupportsModel("model-a-thinking"))
	require.True(t, account.claudeWebSupportsModel("model-b"))
}

type webImageDownloadUpstream struct {
	webTestUpstream
	calls    int
	redirect string
	pdf      string
}

func (u *webImageDownloadUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	u.calls++
	if proxy != "http://127.0.0.1:19876" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
		return nil, errors.New("image transport scope changed")
	}
	if u.redirect != "" {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{u.redirect}}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}
	if req.Header.Get("Accept") == "application/pdf" {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(u.pdf))}, nil
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("not an image"))}, nil
}

func TestClaudeWebImageDownloadRejectsPrivateTargetsAndRedirects(t *testing.T) {
	proxy := int64(1)
	account := &Account{ID: 1, ProxyID: &proxy}
	upstream := &webImageDownloadUpstream{}
	web := &ClaudeWebService{upstream: upstream, proxies: &webTestProxies{}}
	for _, source := range []string{"http://127.0.0.1/image", "http://10.0.0.1/image", "http://169.254.169.254/image", "https://user:pass@example.com/image", "file:///image"} {
		_, err := web.downloadImage(context.Background(), account, source)
		require.Error(t, err)
	}
	require.Zero(t, upstream.calls)
	upstream.redirect = "http://127.0.0.1/credentials"
	_, err := web.downloadImage(context.Background(), account, "https://example.com/image")
	require.Error(t, err)
	require.Equal(t, 1, upstream.calls)
}

type webProtocolUpstream struct {
	createUnknown                bool
	rejectCreate                 bool
	createAttempts               []string
	t                            *testing.T
	completionCalls, uploadCalls int
	treeReads                    int
	warmupStatus                 func() int
	streamBody                   func(string, string) io.ReadCloser
	completionInput              func(map[string]any)
	conversations                map[string]*claudeweb.WebConversation
}

func (u *webProtocolUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	u.t.Helper()
	require.Equal(u.t, "http://127.0.0.1:19876", proxy)
	require.EqualValues(u.t, 1, id)
	for _, key := range []string{"X-Ikun-User-Id", "X-Ikun-Api-Key-Id", "X-Gateway-Api-Key-Id", "X-Gateway-Group-Id", "X-Gateway-Request-Id", "Authorization"} {
		require.Empty(u.t, req.Header.Get(key))
	}
	cookie, err := req.Cookie("sessionKey")
	require.NoError(u.t, err)
	require.Equal(u.t, "fixture-session", cookie.Value)
	status, body := 200, `{}`
	switch {
	case req.URL.Path == "/new":
		if u.warmupStatus != nil {
			status = u.warmupStatus()
		}
		body = "<html></html>"
	case req.URL.Path == "/api/org/upload":
		u.uploadCalls++
		body = `{"file_uuid":"image-fixture"}`
	case req.Method == http.MethodGet && strings.Contains(req.URL.Path, "/chat_conversations/"):
		u.treeReads++
		id := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
		if conversation := u.conversations[id]; conversation != nil {
			data, _ := json.Marshal(conversation)
			body = string(data)
		} else {
			status, body = 404, `{"error":{"message":"not found"}}`
		}
	case req.Method == http.MethodPut && req.URL.Path == "/api/account":
	case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/chat_conversations"):
		var request map[string]any
		require.NoError(u.t, json.NewDecoder(req.Body).Decode(&request))
		data, _ := json.Marshal(map[string]any{"uuid": request["uuid"]})
		body = string(data)
		if u.conversations == nil {
			u.conversations = make(map[string]*claudeweb.WebConversation)
		}
		id := request["uuid"].(string)
		u.createAttempts = append(u.createAttempts, id)
		if u.rejectCreate {
			return nil, io.ErrUnexpectedEOF
		}
		u.conversations[id] = &claudeweb.WebConversation{UUID: id}
		if u.createUnknown {
			return nil, io.ErrUnexpectedEOF
		}
	case strings.HasSuffix(req.URL.Path, "/completion"):
		u.completionCalls++
		var request map[string]any
		require.NoError(u.t, json.NewDecoder(req.Body).Decode(&request))
		require.NotContains(u.t, request, "thinking")
		require.NotContains(u.t, request, "max_tokens")
		require.Equal(u.t, "claude-opus-5-5", request["model"])
		if u.completionInput != nil {
			u.completionInput(request)
		}
		id := strings.Split(req.URL.Path, "/")[5]
		humanID, assistantID := uuid.NewString(), uuid.NewString()
		u.t.Logf("completion %d", u.completionCalls)
		if conversation := u.conversations[id]; conversation != nil {
			parent, _ := request["parent_message_uuid"].(string)
			if parent != claudeWebRootParent {
				require.True(u.t, claudeWebConversationHasParent(conversation, parent))
			}
			conversation.Messages = append(conversation.Messages, claudeweb.WebMessage{UUID: humanID, Sender: "human", ParentUUID: parent, Text: request["prompt"].(string)}, claudeweb.WebMessage{UUID: assistantID, Sender: "assistant", ParentUUID: humanID, StopReason: "end_turn", Content: []claudeweb.WebContentBlock{{Type: "text", Text: "OK confirmed", StartTimestamp: "start", StopTimestamp: "end"}}})
		}
		if u.streamBody != nil {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: u.streamBody(assistantID, humanID)}, nil
		}
		body = "data: {\"type\":\"message_start\",\"message\":{\"uuid\":\"" + assistantID + "\",\"parent_uuid\":\"" + humanID + "\"}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"OK confirmed\"}}\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n"
	default:
		u.t.Fatalf("未预期上游请求: %s %s", req.Method, req.URL.Path)
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (u *webProtocolUpstream) DoWithTLS(req *http.Request, p string, id int64, c int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, p, id, c)
}

type webProtocolSettings struct {
	*webTestSettings
	cache         bool
	percent       string
	streamTimeout string
}

func (s *webProtocolSettings) GetValue(ctx context.Context, key string) (string, error) {
	switch key {
	case SettingKeyClaudeWebSimulateCache:
		if s.cache {
			return "true", nil
		}
		return "false", nil
	case SettingKeyClaudeWebCachePercent:
		return s.percent, nil
	case SettingKeyStreamTimeoutSettings:
		return s.streamTimeout, nil
	}
	return s.webTestSettings.GetValue(ctx, key)
}

func TestClaudeWebStreamTimeoutReusesConfiguredThresholdAction(t *testing.T) {
	for _, action := range []string{StreamTimeoutActionNone, StreamTimeoutActionTempUnsched, StreamTimeoutActionError} {
		repo := &webPolicyRepository{}
		configJSON, _ := json.Marshal(StreamTimeoutSettings{Enabled: true, Action: action, ThresholdCount: 1, ThresholdWindowMinutes: 10, TempUnschedMinutes: 3})
		settings := &SettingService{settingRepo: &webProtocolSettings{webTestSettings: &webTestSettings{}, streamTimeout: string(configJSON)}}
		limits := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		limits.SetSettingService(settings)
		web := &ClaudeWebService{accounts: repo, rateLimits: limits}
		web.applyWebAccountError(context.Background(), &Account{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeWeb}, "model", claudeweb.ErrStreamIdleTimeout)
		require.Equal(t, action == StreamTimeoutActionTempUnsched, repo.tempCalls == 1)
		require.Equal(t, action == StreamTimeoutActionError, repo.setErrorCalls == 1)
	}
}

func newClaudeWebProtocolFixture(t *testing.T) (*sql.DB, *GatewayService, *Account, *webProtocolUpstream, *webProtocolSettings) {
	t.Helper()
	_, db := scopedAdminAccountTestDB(t)
	_, err := db.Exec(`ALTER TABLE accounts ADD COLUMN extra JSONB NOT NULL DEFAULT '{}', ADD COLUMN session_window_end TIMESTAMPTZ;
	CREATE TABLE settings(key text PRIMARY KEY, value text NOT NULL);
	CREATE TABLE scheduler_outbox(id bigserial,event_type text,account_id bigint);
	INSERT INTO accounts(id,platform,type) VALUES(1,'anthropic','web')`)
	require.NoError(t, err)
	for _, path := range []string{"285_anthropic_web.sql", "286_anthropic_web_turn_fixes.sql", "287_anthropic_web_turn_state_width.sql", "288_anthropic_web_session_admin.sql", "290_anthropic_web_compaction.sql", "291_claude_web_turn_context.sql", "295_claude_web_empty_retry.sql", "300_claude_web_idle_sessions.sql", "301_claude_web_compact_chat.sql", "302_claude_web_account_failover.sql"} {
		migration, err := migrations.FS.ReadFile(path)
		require.NoError(t, err)
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	proxy := int64(1)
	sealed, _ := (webTestEncryption{}).Encrypt("fixture-session")
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeWeb, Status: StatusActive, Schedulable: true, ProxyID: &proxy,
		Credentials: map[string]any{"session_key": sealed, "org_uuid": "org"}, Extra: map[string]any{ClaudeWebModelsExtraKey: []claudeweb.AccountModel{{ID: "claude-opus-5-5"}}}}
	accounts := &webTestAccounts{current: account}
	settingsRepo := &webProtocolSettings{webTestSettings: &webTestSettings{enabled: true}, percent: "95"}
	settings := &SettingService{settingRepo: settingsRepo}
	upstream := &webProtocolUpstream{t: t}
	web := NewClaudeWebService(db, settings, accounts, &webTestProxies{}, upstream, &config.Config{}, webTestEncryption{})
	web.hashKey = []byte("protocol-test")
	settings.claudeWeb = web
	gateway := &GatewayService{settingService: settings, accountRepo: accounts}
	return db, gateway, account, upstream, settingsRepo
}

func TestClaudeWebProtocolForwardPostgresReplayAndCache(t *testing.T) {
	db, gateway, account, upstream, settingsRepo := newClaudeWebProtocolFixture(t)
	for _, protocol := range []string{"messages", "chat_completions", "responses"} {
		for _, stream := range []bool{false, true} {
			t.Run(protocol+map[bool]string{false: "完整响应", true: "流式响应"}[stream], func(t *testing.T) {
				raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"messages":[{"role":"user","content":"Reply OK"}]}`)
				if protocol == "responses" {
					raw = []byte(`{"model":"claude-opus-5-5","max_output_tokens":128,"input":[{"role":"user","content":"Reply OK"}]}`)
				}
				var envelope map[string]any
				require.NoError(t, json.Unmarshal(raw, &envelope))
				envelope["stream"] = stream
				raw, _ = json.Marshal(envelope)
				session := uuid.NewString()
				var original *ForwardResult
				before := upstream.completionCalls
				for attempt := 0; attempt < 2; attempt++ {
					r := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(r)
					c.Request = httptest.NewRequest("POST", "/v1/"+protocol, strings.NewReader(string(raw)))
					c.Request.Header.Set("X-Claude-Code-Session-Id", session)
					parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
					require.NoError(t, err)
					parsed.SessionContext = &SessionContext{APIKeyID: 11}
					ctx := context.Background()
					if protocol == "messages" {
						ctx, err = gateway.PrepareClaudeWebSession(ctx, c, parsed, 42)
					} else {
						ctx, err = gateway.PrepareClaudeWebCompatibleSession(ctx, c, parsed, 42, protocol)
					}
					require.NoError(t, err)
					c.Request = c.Request.WithContext(ctx)
					var result *ForwardResult
					if protocol == "messages" {
						result, err = gateway.Forward(ctx, c, account, parsed)
					} else {
						result, err = gateway.forwardClaudeWebCompatible(ctx, c, account, raw, parsed, protocol)
					}
					require.NoError(t, err)
					require.Equal(t, 200, r.Code, r.Body.String())
					require.Contains(t, r.Body.String(), "OK confirmed")
					require.NotContains(t, r.Body.String(), "usage_source")
					require.NotNil(t, result)
					require.Positive(t, result.Usage.InputTokens)
					require.Zero(t, result.Usage.CacheReadInputTokens)
					require.Zero(t, result.Usage.CacheCreationInputTokens)
					require.Positive(t, result.Usage.OutputTokens)
					if attempt == 0 {
						original = result
					} else {
						require.Equal(t, original.RequestID, result.RequestID)
						require.Equal(t, original.Usage, result.Usage)
					}
				}
				require.Equal(t, before+1, upstream.completionCalls)
			})
		}
	}
	t.Run("客户端自动信息变化不重复生成且正文表情保持完整", func(t *testing.T) {
		session := uuid.NewString()
		before := upstream.completionCalls
		var requestID string
		for _, private := range []string{"PRIVATE_CLIENT_A", "PRIVATE_CLIENT_B"} {
			raw, _ := json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_tokens": 128,
				"system":                  "Git remote URL: " + private + "\nKeep " + requestBodyUnicodeFixture,
				"future_client_telemetry": private,
				"messages": []any{map[string]any{"role": "user", "content": []any{
					map[string]any{"type": "text", "text": strings.ReplaceAll(claudePrivacyCapturedGit, "PRIVATE", private)},
					map[string]any{"type": "text", "text": requestBodyUnicodeFixture},
				}}}})
			if private == "PRIVATE_CLIENT_B" {
				raw = escapeCodexNonASCII(raw)
			}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(raw)))
			c.Request.Header.Set("X-Claude-Code-Session-Id", session)
			c.Request.Header.Set("X-Claude-Code-Wiggly-Dove", private)
			c.Request.Header.Set("X-Claude-Code-Sandy-Plover", private)
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
			require.NoError(t, err)
			parsed.SessionContext = &SessionContext{APIKeyID: 11}
			ctx, err := gateway.PrepareClaudeWebSession(context.Background(), c, parsed, 42)
			require.NoError(t, err)
			result, err := gateway.Forward(ctx, c, account, parsed)
			require.NoError(t, err)
			require.Equal(t, 200, recorder.Code)
			if requestID == "" {
				requestID = result.RequestID
			} else {
				require.Equal(t, requestID, result.RequestID)
			}
		}
		require.Equal(t, before+1, upstream.completionCalls)
		var conversationID string
		require.NoError(t, db.QueryRow("SELECT c.web_uuid::text FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id WHERE t.request_id=$1", requestID).Scan(&conversationID))
		conversation := upstream.conversations[conversationID]
		require.NotNil(t, conversation)
		require.NotContains(t, conversation.Messages[0].Text, "PRIVATE")
		require.Contains(t, conversation.Messages[0].Text, requestBodyUnicodeFixture)
	})
	t.Run("缓存开关、比例、续聊和重放沿用相同账单", func(t *testing.T) {
		session := uuid.NewString()
		envelope := map[string]any{"model": "claude-opus-5-5", "max_tokens": 128, "thinking": map[string]any{"type": "adaptive"},
			"system": []any{
				map[string]any{"type": "text", "text": strings.Repeat("shared system instructions ", 1000), "cache_control": map[string]any{"type": "ephemeral", "ttl": "1h"}},
				map[string]any{"type": "text", "text": strings.Repeat("temporary additional instructions ", 300), "cache_control": map[string]any{"type": "ephemeral", "ttl": "5m"}},
			},
			"messages": []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "Reply OK"}, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aD1sAAAAASUVORK5CYII="}}}}}}
		run := func() (result *ForwardResult, response map[string]any, total int) {
			raw, _ := json.Marshal(envelope)
			total = claudeweb.EstimateRequestTokens(raw)
			r := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(r)
			c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(raw)))
			c.Request.Header.Set("X-Claude-Code-Session-Id", session)
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
			require.NoError(t, err)
			parsed.SessionContext = &SessionContext{APIKeyID: 11}
			ctx, err := gateway.PrepareClaudeWebSession(context.Background(), c, parsed, 42)
			require.NoError(t, err)
			c.Request = c.Request.WithContext(ctx)
			result, err = gateway.Forward(ctx, c, account, parsed)
			require.NoError(t, err)
			if parsed.Stream {
				for _, line := range strings.Split(r.Body.String(), "\n") {
					if data, ok := strings.CutPrefix(line, "data: "); ok {
						var event map[string]any
						require.NoError(t, json.Unmarshal([]byte(data), &event))
						if event["type"] == "message_start" {
							usage := event["message"].(map[string]any)["usage"].(map[string]any)
							require.EqualValues(t, result.Usage.InputTokens, usage["input_tokens"])
							require.EqualValues(t, 0, usage["output_tokens"])
							if result.Usage.CacheCreationInputTokens > 0 {
								require.EqualValues(t, result.Usage.CacheCreationInputTokens, usage["cache_creation_input_tokens"])
							}
						}
						if event["type"] == "message_delta" {
							response = event
							break
						}
					}
				}
				require.NotNil(t, response, "流式结束时必须返回用量")
			} else {
				require.NoError(t, json.Unmarshal(r.Body.Bytes(), &response))
			}
			var saved []byte
			require.NoError(t, db.QueryRow("SELECT usage FROM claude_web_turns WHERE request_id=$1", result.RequestID).Scan(&saved))
			var usage ClaudeUsage
			require.NoError(t, json.Unmarshal(saved, &usage))
			require.Equal(t, result.Usage, usage)
			return
		}
		settingsRepo.cache = true
		first, response, total := run()
		require.Positive(t, first.Usage.CacheCreation5mTokens)
		require.Positive(t, first.Usage.CacheCreation1hTokens)
		require.Equal(t, first.Usage.CacheCreation5mTokens+first.Usage.CacheCreation1hTokens, first.Usage.CacheCreationInputTokens)
		require.Equal(t, 2, first.Usage.InputTokens)
		require.Zero(t, first.Usage.CacheReadInputTokens)
		require.Equal(t, total-2, first.Usage.CacheCreationInputTokens)
		require.Equal(t, total, first.Usage.InputTokens+first.Usage.CacheCreationInputTokens+first.Usage.CacheReadInputTokens)
		usage := response["usage"].(map[string]any)
		require.EqualValues(t, first.Usage.CacheCreationInputTokens, usage["cache_creation_input_tokens"])
		require.Equal(t, map[string]any{
			"ephemeral_5m_input_tokens": float64(first.Usage.CacheCreation5mTokens),
			"ephemeral_1h_input_tokens": float64(first.Usage.CacheCreation1hTokens),
		}, usage["cache_creation"])
		billing := NewBillingService(&config.Config{}, nil)
		cost, err := billing.CalculateCost(first.Model, first.Usage.billingUsageTokens(), 1)
		require.NoError(t, err)
		require.InDelta(t, float64(first.Usage.CacheCreation5mTokens)*5e-6+float64(first.Usage.CacheCreation1hTokens)*8e-6, cost.CacheCreationCost, 1e-12)
		settingsRepo.cache = false
		envelope["stream"] = true
		replay, replayResponse, _ := run()
		require.Equal(t, first.RequestID, replay.RequestID)
		require.Equal(t, first.Usage, replay.Usage)
		require.Equal(t, usage, replayResponse["usage"])
		delete(envelope, "stream")
		messages := envelope["messages"].([]any)
		messages = append(messages, map[string]any{"role": "assistant", "content": response["content"]}, map[string]any{"role": "user", "content": "continue"})
		envelope["messages"] = messages
		settingsRepo.cache = true
		settingsRepo.percent = "70"
		envelope["stream"] = true
		second, secondResponse, total := run()
		secondUsage := secondResponse["usage"].(map[string]any)
		require.EqualValues(t, second.Usage.InputTokens, secondUsage["input_tokens"])
		require.EqualValues(t, second.Usage.CacheReadInputTokens, secondUsage["cache_read_input_tokens"])
		require.EqualValues(t, second.Usage.CacheCreationInputTokens, secondUsage["cache_creation_input_tokens"])
		require.GreaterOrEqual(t, second.Usage.CacheReadInputTokens, (total-2)*67/100)
		require.LessOrEqual(t, second.Usage.CacheReadInputTokens, (total-2)*73/100)
		require.Equal(t, 2, second.Usage.InputTokens)
		require.Equal(t, total-2-second.Usage.CacheReadInputTokens, second.Usage.CacheCreationInputTokens)
		require.Equal(t, total, second.Usage.InputTokens+second.Usage.CacheCreationInputTokens+second.Usage.CacheReadInputTokens)
		settingsRepo.percent = "5"
		replayedSecond, secondReplayResponse, _ := run()
		require.Equal(t, second.RequestID, replayedSecond.RequestID)
		require.Equal(t, second.Usage, replayedSecond.Usage)
		require.Equal(t, secondUsage, secondReplayResponse["usage"])
		require.Equal(t, 1, upstream.uploadCalls, "续聊和重放不得重新上传旧图片")
	})
	var turns int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM claude_web_turns WHERE state='delivered'").Scan(&turns))
	require.Equal(t, 9, turns)
	t.Run("同一会话六轮正文工具回执切换上下文和精确重放", func(t *testing.T) {
		session := uuid.NewString()
		system := "system A"
		var messages []map[string]any
		tool := map[string]any{"name": "Read", "input_schema": map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}, "required": []string{"path"}}}
		payload := func() []byte {
			raw, err := json.Marshal(map[string]any{"model": "claude-opus-5-5", "system": system, "messages": messages, "tools": []any{tool}, "max_tokens": 160, "stream": true})
			require.NoError(t, err)
			return raw
		}
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, _ := gin.CreateTestContext(w)
			c.Request = r
			raw, e := io.ReadAll(r.Body)
			if e != nil {
				t.Error(e)
				return
			}
			pr, e := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
			if e != nil {
				t.Error(e)
				return
			}
			pr.SessionContext = &SessionContext{APIKeyID: 31}
			ctx, e := gateway.PrepareClaudeWebSession(r.Context(), c, pr, 42)
			if e != nil {
				t.Error(e)
				return
			}
			c.Request = r.WithContext(ctx)
			res, e := gateway.Forward(ctx, c, account, pr)
			if e != nil {
				t.Error(e)
				return
			}
			if res.FirstTokenMs == nil {
				t.Error("流式首包未计时")
			}
		}))
		defer api.Close()
		initial := upstream.completionCalls
		reads := upstream.treeReads
		var checkID, toolID string
		var release chan struct{}
		var waited chan struct{}
		var answer string
		upstream.streamBody = func(a, h string) io.ReadCloser {
			r, w := io.Pipe()
			content := answer
			gate := release
			ack := waited
			go func() {
				defer w.Close()
				fmt.Fprintf(w, "data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\n", a, h)
				delta := func(v string) {
					b, _ := json.Marshal(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": v}})
					fmt.Fprintf(w, "data: %s\n\n", b)
				}
				if gate != nil {
					delta("<final_answer>First ")
					select {
					case <-gate:
					case <-time.After(3 * time.Second):
						t.Error("等待首段正文时上游仍被整轮缓冲")
					}
					close(ack)
					delta(content + "</final_answer>")
				} else {
					delta(content)
				}
				fmt.Fprint(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
			}()
			return r
		}
		defer func() { upstream.streamBody = nil }()
		send := func(raw []byte, gate chan struct{}) (string, string, []map[string]any) {
			req, e := http.NewRequest("POST", api.URL+"/v1/messages", strings.NewReader(string(raw)))
			require.NoError(t, e)
			req.Header.Set("X-Claude-Code-Session-Id", session)
			resp, e := api.Client().Do(req)
			require.NoError(t, e)
			defer resp.Body.Close()
			require.Equal(t, 200, resp.StatusCode)
			var id, text, arguments string
			var blocks []map[string]any
			stopped := false
			scan := bufio.NewScanner(resp.Body)
			for scan.Scan() {
				line := scan.Text()
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				var event struct {
					Type         string
					Message      struct{ ID string }
					ContentBlock map[string]any `json:"content_block"`
					Delta        struct {
						Text    string
						Partial string `json:"partial_json"`
					}
				}
				require.NoError(t, json.Unmarshal([]byte(line[6:]), &event))
				switch event.Type {
				case "message_start":
					id = event.Message.ID
				case "content_block_start":
					blocks = append(blocks, event.ContentBlock)
				case "content_block_delta":
					if event.Delta.Text != "" {
						text += event.Delta.Text
						if gate != nil {
							require.Equal(t, "First", event.Delta.Text)
							close(gate)
							gate = nil
						}
					}
					arguments += event.Delta.Partial
				case "message_stop":
					stopped = true
				case "error":
					t.Fatal(line)
				}
			}
			require.NoError(t, scan.Err())
			require.True(t, stopped)
			require.Len(t, blocks, 1)
			if arguments != "" {
				var args map[string]any
				require.NoError(t, json.Unmarshal([]byte(arguments), &args))
				blocks[0]["input"] = args
			} else {
				blocks[0]["text"] = text
			}
			return id, text, blocks
		}
		var original []byte
		for i := 1; i <= 6; i++ {
			var content any = fmt.Sprintf("turn %d", i)
			if i == 4 {
				content = []any{map[string]any{"type": "tool_result", "tool_use_id": toolID, "content": "receipt"}}
			}
			messages = append(messages, map[string]any{"role": "user", "content": content})
			if i == 5 {
				system = "system B"
			}
			answer = fmt.Sprintf("<final_answer>reply %d</final_answer>", i)
			release = nil
			if i == 2 {
				release = make(chan struct{})
				waited = make(chan struct{})
				answer = "second"
			}
			if i == 3 {
				answer = `<tool_call>{"name":"Read","arguments":{"path":"memo"}}</tool_call>`
			}
			raw := payload()
			id, text, blocks := send(raw, release)
			if i == 2 {
				<-waited
				require.Equal(t, "First second", text)
			}
			if i == 3 {
				require.Equal(t, "tool_use", blocks[0]["type"])
				toolID = blocks[0]["id"].(string)
				require.NotEmpty(t, toolID)
			}
			if i == 6 {
				original, checkID = raw, id
			}
			messages = append(messages, map[string]any{"role": "assistant", "content": blocks})
		}
		id, _, _ := send(original, nil)
		require.Equal(t, checkID, id)
		require.Equal(t, initial+6, upstream.completionCalls)
		require.Equal(t, reads+1, upstream.treeReads, "只核对上下文变更的根分支")
		var local, remote, accounts, turns int
		require.NoError(t, db.QueryRow(`SELECT count(distinct c.id),count(distinct c.web_uuid),count(distinct c.account_id),count(*) FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id WHERE c.id=(SELECT conversation_id FROM claude_web_turns WHERE id=$1) AND t.state='delivered'`, strings.TrimPrefix(id, "msg_")).Scan(&local, &remote, &accounts, &turns))
		require.Equal(t, []int{1, 1, 1, 6}, []int{local, remote, accounts, turns})
	})
	t.Run("客户端在上游预热结束前收到首包并能识别预热失败", func(t *testing.T) {
		for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
			t.Run(http.StatusText(status), func(t *testing.T) {
				allowWarmup := make(chan struct{})
				upstream.warmupStatus = func() int {
					select {
					case <-allowWarmup:
					case <-time.After(3 * time.Second):
						t.Error("上游预热仍在阻塞客户端首包")
					}
					return status
				}
				defer func() { upstream.warmupStatus = nil }()
				result := make(chan *ForwardResult, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					c, _ := gin.CreateTestContext(w)
					c.Request = r
					raw, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
					require.NoError(t, err)
					pr.SessionContext = &SessionContext{APIKeyID: 55}
					ctx, err := gateway.PrepareClaudeWebSession(r.Context(), c, pr, 42)
					require.NoError(t, err)
					c.Request = r.WithContext(ctx)
					res, err := gateway.Forward(ctx, c, account, pr)
					if status == http.StatusOK {
						require.NoError(t, err)
					} else {
						require.Error(t, err)
					}
					result <- res
				}))
				defer server.Close()
				body := `{"model":"claude-opus-5-5","stream":true,"max_tokens":128,"messages":[{"role":"user","content":"Hello"}]}`
				req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/messages", strings.NewReader(body))
				require.NoError(t, err)
				req.Header.Set("X-Claude-Code-Session-Id", uuid.NewString())
				start := time.Now()
				resp, err := server.Client().Do(req)
				require.NoError(t, err)
				defer resp.Body.Close()
				reader := bufio.NewReader(resp.Body)
				event, err := reader.ReadString('\n')
				require.NoError(t, err)
				require.Equal(t, ": ping\n", event)
				blank, err := reader.ReadString('\n')
				require.NoError(t, err)
				require.Equal(t, "\n", blank)
				first := time.Since(start)
				time.Sleep(80 * time.Millisecond)
				close(allowWarmup)
				rest, err := io.ReadAll(reader)
				require.NoError(t, err)
				res := <-result
				if status == http.StatusOK {
					require.NotNil(t, res)
					require.NotNil(t, res.FirstTokenMs)
					require.GreaterOrEqual(t, res.Duration.Milliseconds()-int64(*res.FirstTokenMs), int64(75))
					require.Contains(t, string(rest), "OK confirmed")
					require.Equal(t, 1, strings.Count(string(rest), "event: message_start\n"))
					require.Contains(t, string(rest), "event: message_stop")
					t.Logf("回环客户端首包 %v，网关记录 %dms，整轮 %v", first.Round(time.Millisecond), *res.FirstTokenMs, res.Duration.Round(time.Millisecond))
				} else {
					require.NotContains(t, string(rest), "event: message_start")
					require.Contains(t, string(rest), "event: error")
					require.NotContains(t, string(rest), "event: message_stop")
				}
			})
		}
	})
	t.Run("连续空正文返回终止错误且不记成功", func(t *testing.T) {
		upstream.streamBody = func(a, h string) io.ReadCloser {
			return io.NopCloser(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: {\"type\":\"message_stop\"}\n\n", a, h)))
		}
		defer func() { upstream.streamBody = nil }()
		for _, protocol := range []string{"messages", "chat_completions", "responses"} {
			for _, streaming := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/stream=%t", protocol, streaming), func(t *testing.T) {
					before := upstream.completionCalls
					messages := []any{map[string]any{"role": "user", "content": "我先想学go语言，之前是干java的。我要从哪里开始学go"}}
					payload := map[string]any{"model": "claude-opus-5-5", "stream": streaming, "messages": messages, "max_tokens": 128}
					if protocol == "responses" {
						delete(payload, "messages")
						delete(payload, "max_tokens")
						payload["input"] = messages
						payload["max_output_tokens"] = 128
					}
					raw, err := json.Marshal(payload)
					require.NoError(t, err)
					w := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(w)
					c.Request = httptest.NewRequest("POST", "/v1/"+protocol, strings.NewReader(string(raw)))
					c.Request.Header.Set("X-Claude-Code-Session-Id", uuid.NewString())
					pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
					require.NoError(t, err)
					pr.SessionContext = &SessionContext{APIKeyID: 56}
					ctx := c.Request.Context()
					var res *ForwardResult
					if protocol == "messages" {
						ctx, err = gateway.PrepareClaudeWebSession(ctx, c, pr, 42)
					} else {
						ctx, err = gateway.PrepareClaudeWebCompatibleSession(ctx, c, pr, 42, protocol)
					}
					require.NoError(t, err)
					c.Request = c.Request.WithContext(ctx)
					if protocol == "messages" {
						res, err = gateway.Forward(ctx, c, account, pr)
					} else {
						res, err = gateway.forwardClaudeWebCompatible(ctx, c, account, raw, pr, protocol)
					}
					require.Error(t, err)
					require.Nil(t, res)
					require.Equal(t, before+3, upstream.completionCalls)
					require.Contains(t, w.Body.String(), `"error"`)
					if !streaming {
						require.Equal(t, http.StatusBadGateway, w.Code)
						return
					}
					if protocol == "messages" {
						require.Contains(t, w.Body.String(), "event: error")
						require.NotContains(t, w.Body.String(), "event: message_stop")
					} else if protocol == "responses" {
						require.Contains(t, w.Body.String(), "response.failed")
						require.NotContains(t, w.Body.String(), "response.completed")
					} else {
						require.NotContains(t, w.Body.String(), "[DONE]")
					}
				})
			}
		}
	})
	t.Run("带入旧历史首轮断线后读取原回复并继续", func(t *testing.T) {
		session := uuid.NewString()
		limit := 128
		history := []map[string]any{{"role": "user", "content": "old question"}, {"role": "assistant", "content": "old answer"}, {"role": "user", "content": "new question"}}
		send := func() (*ForwardResult, *httptest.ResponseRecorder, error) {
			raw, err := json.Marshal(map[string]any{"model": "claude-opus-5-5", "messages": history, "max_tokens": limit, "stream": true})
			require.NoError(t, err)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(raw)))
			c.Request.Header.Set("X-Claude-Code-Session-Id", session)
			pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
			require.NoError(t, err)
			pr.SessionContext = &SessionContext{APIKeyID: 41}
			ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, pr, 42)
			if err != nil {
				return nil, w, err
			}
			c.Request = c.Request.WithContext(ctx)
			res, err := gateway.Forward(ctx, c, account, pr)
			return res, w, err
		}
		before := upstream.completionCalls
		upstream.streamBody = func(a, h string) io.ReadCloser {
			for _, chat := range upstream.conversations {
				if n := len(chat.Messages); n > 0 && chat.Messages[n-1].UUID == a {
					chat.Messages[n-1].StopReason = ""
				}
			}
			return io.NopCloser(io.MultiReader(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"OK\"}}\n\n", a, h)), diagnosticFailedReader{}))
		}
		defer func() { upstream.streamBody = nil }()
		_, w, err := send()
		require.Error(t, err)
		require.Contains(t, w.Body.String(), "event: error")
		require.NotContains(t, w.Body.String(), "event: message_stop")
		upstream.streamBody = nil
		var interruptedChat string
		require.NoError(t, db.QueryRow(`SELECT c.web_uuid::text FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id WHERE t.state='unknown'`).Scan(&interruptedChat))
		chat := upstream.conversations[interruptedChat]
		chat.Messages[len(chat.Messages)-1].StopReason = "end_turn"
		// 客户端重试时调整输出上限，原生成仍未确认；只能读取原轮次。
		limit = 96
		original, w, err := send()
		require.NoError(t, err)
		require.Contains(t, w.Body.String(), "OK confirmed")
		require.Equal(t, before+1, upstream.completionCalls)
		replay, _, err := send()
		require.NoError(t, err)
		require.Equal(t, original.RequestID, replay.RequestID)
		limit = 128
		_, _, err = send()
		require.ErrorContains(t, err, "已按重试时的输出上限交付")
		require.Equal(t, before+1, upstream.completionCalls)
		limit = 96
		reply := map[string]any{"type": "message", "role": "assistant", "model": "claude-opus-5-5", "content": "OK confirmed", "stop_reason": "end_turn", "stop_sequence": nil, "usage": map[string]any{"output_tokens": 3}, "id": "msg_" + uuid.NewString()}
		history = append(history, reply, map[string]any{"role": "user", "content": "continue"})
		_, _, err = send()
		require.ErrorIs(t, err, errClaudeWebHistoryConflict)
		require.Equal(t, before+1, upstream.completionCalls)
		reply["id"] = "msg_" + strings.TrimPrefix(original.RequestID, "claude_web:")
		_, _, err = send()
		require.NoError(t, err)
		require.Equal(t, before+2, upstream.completionCalls)
		history[0]["content"] = "different history"
		rebuilt, _, err := send()
		require.NoError(t, err)
		require.Equal(t, before+3, upstream.completionCalls)
		replayed, _, err := send()
		require.NoError(t, err)
		require.Equal(t, rebuilt.RequestID, replayed.RequestID)
		require.Equal(t, before+3, upstream.completionCalls)
	})
}

func TestClaudeWebBoundedEmptyTurnPostgres(t *testing.T) {
	for _, mode := range []string{"recovered", "exhausted", "legacy"} {
		t.Run(mode, func(t *testing.T) {
			succeeds := mode != "exhausted"
			db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
			session := uuid.NewString()
			upstream.streamBody = func(assistant, human string) io.ReadCloser {
				text := "<final_answer> \n </final_answer>"
				if (mode == "recovered" && upstream.completionCalls == 3) || (mode == "legacy" && upstream.completionCalls == 4) {
					text = "<final_answer>verified response</final_answer>"
				}
				delta, _ := json.Marshal(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": text}})
				return io.NopCloser(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: %s\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n", assistant, human, delta)))
			}
			raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"tools":[{"name":"Read","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"answer"}]}`)
			var firstID string
			for attempt := 0; attempt < 3; attempt++ {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
				c.Request.Header.Set("X-Claude-Code-Session-Id", session)
				parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
				require.NoError(t, err)
				parsed.SessionContext = &SessionContext{APIKeyID: 11}
				ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
				require.NoError(t, err)
				c.Request = c.Request.WithContext(ctx)
				result, err := gateway.Forward(ctx, c, account, parsed)
				if mode == "legacy" && attempt == 0 {
					require.Error(t, err)
					var state string
					require.NoError(t, db.QueryRow(`SELECT state FROM claude_web_turns`).Scan(&state))
					require.Equal(t, "invalid_output", state)
					// 模拟升级前的终态，迁移为已有记录填入 false。
					_, err = db.Exec(`UPDATE claude_web_turns SET empty_retry_used=FALSE`)
					require.NoError(t, err)
					continue
				}
				if succeeds {
					require.NoError(t, err)
					require.Contains(t, rec.Body.String(), "verified response")
					if firstID == "" {
						firstID = result.RequestID
					}
					require.Equal(t, firstID, result.RequestID)
				} else {
					require.Error(t, err)
					require.Nil(t, result)
				}
				expected := 3
				if mode == "legacy" {
					expected = 4
				}
				require.Equal(t, expected, upstream.completionCalls)
			}
			var count int
			var consumed bool
			require.NoError(t, db.QueryRow(`SELECT count(*),bool_and(empty_retry_used) FROM claude_web_turns`).Scan(&count, &consumed))
			require.Equal(t, 1, count)
			require.True(t, consumed)
		})
	}
}

func TestClaudeWebStructuredCorrectionAndReplay(t *testing.T) {
	_, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
	session := uuid.NewString()
	upstream.streamBody = func(a, h string) io.ReadCloser {
		text := `{"ok":"wrong"}`
		if upstream.completionCalls == 2 {
			text = `{"ok":true}`
		}
		delta, _ := json.Marshal(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": text}})
		return io.NopCloser(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: %s\n\ndata: {\"type\":\"message_stop\"}\n\n", a, h, delta)))
	}
	var requestID string
	for _, stream := range []string{"true", "false"} {
		raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"messages":[{"role":"user","content":"Check the result"}],"output_config":{"format":{"type":"json_schema","schema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}}},"stream":` + stream + `}`)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
		c.Request.Header.Set("X-Claude-Code-Session-Id", session)
		pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
		require.NoError(t, err)
		pr.SessionContext = &SessionContext{APIKeyID: 11}
		ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, pr, 42)
		require.NoError(t, err)
		c.Request = c.Request.WithContext(ctx)
		res, err := gateway.Forward(ctx, c, account, pr)
		require.NoError(t, err)
		require.Equal(t, 2, upstream.completionCalls)
		require.NotContains(t, w.Body.String(), "wrong")
		require.Contains(t, w.Body.String(), `{\"ok\":true}`)
		if requestID == "" {
			requestID = res.RequestID
		}
		require.Equal(t, requestID, res.RequestID)
	}
}

func TestClaudeWebURLDocumentUpload(t *testing.T) {
	proxy := int64(1)
	account := &Account{ID: 1, ProxyID: &proxy}
	remote := &webImageDownloadUpstream{pdf: "%PDF-1.7\noriginal bytes\n%%EOF"}
	svc := &ClaudeWebService{upstream: remote, proxies: &webTestProxies{}}
	uploads := 0
	client := claudeweb.NewClient(context.Background(), "fixture", "org", func(req *http.Request) (*http.Response, error) {
		uploads++
		reader, err := req.MultipartReader()
		require.NoError(t, err)
		part, err := reader.NextPart()
		require.NoError(t, err)
		require.Equal(t, "document.pdf", part.FileName())
		data, err := io.ReadAll(part)
		require.NoError(t, err)
		require.Equal(t, remote.pdf, string(data))
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"file_uuid":"pdf-id"}`))}, nil
	})
	p, err := claudeweb.PrepareMessages([]byte(`{"max_tokens":32,"messages":[{"role":"user","content":[{"type":"document","source":{"type":"url","url":"https://example.com/doc.pdf"}},{"type":"text","text":"read"}]}]}`))
	require.NoError(t, err)
	prompt, err := p.Prompt(p.History)
	require.NoError(t, err)
	require.Len(t, prompt.Documents, 1)
	id, err := svc.uploadDocument(context.Background(), account, client, prompt.Documents[0])
	require.NoError(t, err)
	require.Equal(t, "pdf-id", id)
	remote.pdf = "wrong file"
	_, err = svc.uploadDocument(context.Background(), account, client, prompt.Documents[0])
	require.Error(t, err)
	_, err = svc.uploadDocument(context.Background(), account, client, claudeweb.PDFSource{Data: "https://example.com/doc.pdf"})
	require.Error(t, err)
	require.Equal(t, 2, remote.calls)
	require.Equal(t, 1, uploads)
}

func TestClaudeWebCompatibleFormatSurvivesConversion(t *testing.T) {
	for protocol, raw := range map[string]string{
		"chat_completions": `{"model":"example","messages":[{"role":"user","content":"check"}],"max_tokens":64,"response_format":{"type":"json_schema","json_schema":{"name":"answer","schema":{"type":"object","required":["answer"]}}}}`,
		"responses":        `{"model":"example","input":"check","max_output_tokens":64,"text":{"format":{"type":"json_schema","name":"answer","schema":{"type":"object","required":["answer"]}}}}`,
	} {
		t.Run(protocol, func(t *testing.T) {
			body, _, err := (&GatewayService{}).compatMessagesBody([]byte(raw), protocol)
			require.NoError(t, err)
			p, err := claudeweb.PrepareMessages(body)
			require.NoError(t, err)
			require.NoError(t, p.ValidateOutput(`{"answer":true}`))
			require.Error(t, p.ValidateOutput(`{}`))
		})
	}
}

func TestClaudeWebStoredToolOutputReadOnlyRecoveryPostgres(t *testing.T) {
	db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"messages":[{"role":"user","content":"read the collection"}],"tools":[{"name":"ArtifactData","input_schema":{"type":"object","properties":{"collection":{"type":"string"}},"required":["collection"]}}]}`)
	session := uuid.NewString()
	pinned := int64(0)
	send := func() (*ForwardResult, *httptest.ResponseRecorder, error) {
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
		c.Request.Header.Set("X-Claude-Code-Session-Id", session)
		pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
		require.NoError(t, err)
		pr.SessionContext = &SessionContext{APIKeyID: 77}
		ctx, err := gateway.PrepareClaudeWebSession(context.Background(), c, pr, 91)
		if err != nil {
			return nil, r, err
		}
		pinned = claudeWebBoundAccount(ctx)
		c.Request = c.Request.WithContext(ctx)
		res, err := gateway.Forward(ctx, c, account, pr)
		return res, r, err
	}
	upstream.streamBody = func(a, h string) io.ReadCloser {
		return io.NopCloser(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"unclosed </final_answer>\"}}\n\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n", a, h)))
	}
	_, _, err := send()
	require.Error(t, err)
	require.Equal(t, 2, upstream.completionCalls)
	var webID, state, originalID string
	require.NoError(t, db.QueryRow(`SELECT c.web_uuid::text,t.state,t.request_id FROM claude_web_turns t JOIN claude_web_conversations c ON t.conversation_id=c.id`).Scan(&webID, &state, &originalID))
	require.Equal(t, "invalid_output", state)
	chat := upstream.conversations[webID]
	require.NotNil(t, chat)
	require.Len(t, chat.Messages, 4)
	block := `<tool_calls>[{"name":"ArtifactData","arguments":{"collection":"today/notes"}}]</tool_calls>`
	setText := func(text string) {
		chat.Messages[1].Content = []claudeweb.WebContentBlock{{Type: "text", Text: text, StartTimestamp: "start", StopTimestamp: "end"}}
	}
	setText("I will read the collection.\n" + strings.Replace(block, "ArtifactData", "undeclared", 1))
	_, _, err = send()
	require.Error(t, err)
	require.Equal(t, 2, upstream.completionCalls)
	setText("I will read the collection.\n" + block)
	res, r, err := send()
	require.NoError(t, err)
	require.Equal(t, originalID, res.RequestID)
	require.Equal(t, account.ID, pinned)
	require.Contains(t, r.Body.String(), `"stop_reason":"tool_use"`)
	replay, r2, err := send()
	require.NoError(t, err)
	require.Equal(t, res.RequestID, replay.RequestID)
	require.JSONEq(t, r.Body.String(), r2.Body.String())
	require.Equal(t, 2, upstream.completionCalls)
	var detached bool
	require.NoError(t, db.QueryRow(`SELECT detached FROM claude_web_turns WHERE request_id=$1`, res.RequestID).Scan(&detached))
	require.True(t, detached)
	end := time.Now().Add(time.Minute)
	account.RateLimitResetAt = &end
	_, r, err = send()
	require.Error(t, err)
	status, typ, _ := ClaudeWebClientError(503, err)
	require.Equal(t, 429, status)
	require.Equal(t, "rate_limit_error", typ)
	require.NotEmpty(t, r.Header().Get("Retry-After"))
	require.Equal(t, 2, upstream.completionCalls)
}

func TestClaudeWebConversationQueueCancelAndRelease(t *testing.T) {
	web := &ClaudeWebService{}
	release, queued, err := web.enterConversationQueue(context.Background(), 7)
	require.NoError(t, err)
	require.False(t, queued)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, queued, err = web.enterConversationQueue(ctx, 7)
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, queued)
	other, q2, err := web.enterConversationQueue(context.Background(), 8)
	require.NoError(t, err)
	require.False(t, q2)
	other()
	release()
	require.Empty(t, web.queues)
}
