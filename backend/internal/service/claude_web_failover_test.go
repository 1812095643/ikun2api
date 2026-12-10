//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type webFailoverAccounts struct {
	AccountRepository
	accounts map[int64]*Account
}

func (r *webFailoverAccounts) ListModelAvailabilityCandidates(_ context.Context, group *int64, _ []string, _ bool) ([]Account, error) {
	var candidates []Account
	for _, account := range r.accounts {
		if account.IsActive() && account.Schedulable && account.matchesSchedulingGroup(group) {
			candidates = append(candidates, *account)
		}
	}
	return candidates, nil
}

type webFailoverSnapshot struct {
	transientExpirySnapshotCache
	repo *webFailoverAccounts
}

func (c *webFailoverSnapshot) GetAccount(ctx context.Context, id int64) (*Account, error) {
	return c.repo.GetByID(ctx, id)
}

func TestClaudeWebUpdatePlanCorrectionPostgres(t *testing.T) {
	const bad = `<tool_calls>[{"name":"mcp__ccd_turn__update_plan","arguments":{"scope":"first_task","items":["str"]}}]</tool_calls>`
	const good = `<tool_calls>[{"name":"mcp__ccd_turn__update_plan","arguments":{"scope":"first_task","items":[{"content":"Implement the fix","status":"in_progress"}]}}]</tool_calls>`
	for _, mode := range []string{"new", "stored", "interrupted", "rejected_twice"} {
		t.Run(mode, func(t *testing.T) {
			db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
			web := gateway.settingService.claudeWeb
			sid := uuid.NewString()
			raw := []byte(`{"model":"claude-opus-5-5","stream":true,"max_tokens":512,"tools":[{"name":"mcp__ccd_turn__update_plan","input_schema":{"type":"object","properties":{"scope":{"type":"string"},"items":{"type":"array","items":{"type":"object","properties":{"content":{"type":"string"},"status":{"type":"string","enum":["pending","in_progress","completed"]}},"required":["content","status"],"additionalProperties":false}}},"required":["scope","items"],"additionalProperties":false}}],"tool_choice":{"type":"tool","name":"mcp__ccd_turn__update_plan"},"messages":[{"role":"user","content":"Update the task plan."}]}`)
			send := func() (*ForwardResult, *httptest.ResponseRecorder, error) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(raw)))
				c.Request.Header.Set("X-Claude-Code-Session-Id", sid)
				parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
				require.NoError(t, err)
				parsed.SessionContext = &SessionContext{APIKeyID: 11}
				ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
				if err != nil {
					return nil, w, err
				}
				c.Request = c.Request.WithContext(ctx)
				result, err := gateway.Forward(ctx, c, account, parsed)
				return result, w, err
			}
			upstream.streamBody = func(a, h string) io.ReadCloser {
				text := good
				if mode == "rejected_twice" || (mode != "stored" && upstream.completionCalls == 1) {
					text = bad
				}
				for _, chat := range upstream.conversations {
					last := len(chat.Messages) - 1
					if last >= 0 && chat.Messages[last].UUID == a {
						chat.Messages[last].Content = []claudeweb.WebContentBlock{{Type: "text", Text: text, StartTimestamp: "start", StopTimestamp: "end"}}
					}
				}
				delta, _ := json.Marshal(map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": text}})
				wire := fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: %s\n\n", a, h, delta)
				if mode == "interrupted" && upstream.completionCalls == 1 {
					return io.NopCloser(io.MultiReader(strings.NewReader(wire), diagnosticFailedReader{}))
				}
				return io.NopCloser(strings.NewReader(wire + "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n"))
			}
			if mode == "stored" {
				_, _, err := send()
				require.NoError(t, err)
				var chatID string
				require.NoError(t, db.QueryRow(`SELECT web_uuid::text FROM claude_web_conversations`).Scan(&chatID))
				chat := upstream.conversations[chatID]
				chat.Messages[len(chat.Messages)-1].Content[0].Text = bad
				_, err = db.Exec(`UPDATE claude_web_turns SET state='invalid_output',response_cipher='',history_hash='',error_message=$1`, claudeweb.ToolArgumentsSchemaMismatch+"mcp__ccd_turn__update_plan")
				require.NoError(t, err)
			}
			result, w, err := send()
			if mode == "rejected_twice" {
				var signal *claudeWebAccountSwitch
				require.ErrorAs(t, err, &signal)
				require.Nil(t, result)
				require.Equal(t, 2, upstream.completionCalls)
				require.NotContains(t, w.Body.String(), "event: message_start")
				_, _, retryErr := send()
				require.ErrorAs(t, retryErr, &signal)
				require.Equal(t, 2, upstream.completionCalls)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, 2, upstream.completionCalls)
			require.Contains(t, w.Body.String(), "in_progress")
			require.Contains(t, w.Body.String(), "mcp__ccd_turn__update_plan")
			require.Equal(t, 1, strings.Count(w.Body.String(), "event: message_start\n"))
			require.NotContains(t, w.Body.String(), "event: error")
			var recoveryParent, recoveryHash, state string
			require.NoError(t, db.QueryRow(`SELECT recovery_parent,recovery_prompt_hash,state FROM claude_web_turns`).Scan(&recoveryParent, &recoveryHash, &state))
			require.NotEmpty(t, recoveryParent)
			require.NotEmpty(t, recoveryHash)
			require.Equal(t, "delivered", state)
			var rawResponse string
			require.NoError(t, db.QueryRow(`SELECT response_cipher FROM claude_web_turns`).Scan(&rawResponse))
			plain, err := web.encryptor.Decrypt(rawResponse)
			require.NoError(t, err)
			require.Contains(t, plain, "Implement the fix")
			replay, _, err := send()
			require.NoError(t, err)
			require.Equal(t, result.RequestID, replay.RequestID)
			require.Equal(t, 2, upstream.completionCalls)
		})
	}
}

func (r *webFailoverAccounts) GetByID(_ context.Context, id int64) (*Account, error) {
	if account := r.accounts[id]; account != nil {
		return account, nil
	}
	return nil, ErrAccountNotFound
}

func TestClaudeWebAccountSelectionRecoversStaleSnapshotPostgres(t *testing.T) {
	for _, mode := range []string{"restored", "quarantined_after_preflight", "cooldown_without_alternate", "unknown_replay"} {
		t.Run(mode, func(t *testing.T) {
			db, gateway, original, upstream, _ := newClaudeWebProtocolFixture(t)
			group := int64(95)
			original.GroupIDs = []int64{group}
			alternate := *original
			alternate.ID = 2
			_, err := db.Exec(`INSERT INTO accounts(id,platform,type) VALUES(2,'anthropic','web')`)
			require.NoError(t, err)
			repo := &webFailoverAccounts{accounts: map[int64]*Account{original.ID: original, alternate.ID: &alternate}}
			gateway.accountRepo = repo
			gateway.settingService.claudeWeb.accounts = repo
			gateway.settingService.claudeWeb.upstream = &webFailoverUpstream{HTTPUpstream: upstream, firstID: original.ID}
			gateway.groupRepo = &mockGroupRepoForGateway{groups: map[int64]*Group{
				group: {ID: group, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true},
			}}
			cache := &webFailoverSnapshot{transientExpirySnapshotCache: transientExpirySnapshotCache{hit: true}, repo: repo}
			gateway.schedulerSnapshot = newFallbackCoalesceService(cache, repo)
			sid := uuid.NewString()
			request := func(messages string) (*gin.Context, *ParsedRequest, context.Context) {
				t.Helper()
				raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"messages":` + messages + `}`)
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
				c.Request.Header.Set("X-Claude-Code-Session-Id", sid)
				parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
				require.NoError(t, err)
				parsed.GroupID, parsed.SessionContext = &group, &SessionContext{APIKeyID: 11}
				ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
				require.NoError(t, err)
				c.Request = c.Request.WithContext(ctx)
				return c, parsed, ctx
			}
			seed := `[{"role":"user","content":"Remember cedar."}]`
			c, parsed, ctx := request(seed)
			_, err = gateway.Forward(ctx, c, original, parsed)
			require.NoError(t, err)
			next := `[{"role":"user","content":"Remember cedar."},{"role":"assistant","content":"OK confirmed"},{"role":"user","content":"Continue cedar."}]`
			if mode == "unknown_replay" {
				_, err = db.Exec(`UPDATE claude_web_turns SET state='unknown',response_cipher=''`)
				require.NoError(t, err)
				next = seed
			}
			c, parsed, ctx = request(next)
			require.Equal(t, original.ID, claudeWebBoundAccount(ctx))
			if mode == "quarantined_after_preflight" || mode == "unknown_replay" {
				original.Extra = shallowCopyMap(original.Extra)
				original.Extra[ProxyFailureGuardExtraKey] = map[string]any{"generation": "test"}
			} else if mode == "cooldown_without_alternate" {
				until := time.Now().Add(time.Minute)
				original.RateLimitResetAt = &until
				alternate.Schedulable = false
			}
			if alternate.Schedulable {
				cache.accounts = []*Account{&alternate}
			}
			selection, selectedCtx, err := gateway.SelectAccountWithClaudeWebRecovery(c, ctx, &group, "", parsed.Model, nil, "", 42)
			switch mode {
			case "cooldown_without_alternate":
				var cooldown *claudeWebCooldown
				require.ErrorAs(t, err, &cooldown)
				status, kind, _, handled := ClaudeWebSelectionError(c, err)
				require.True(t, handled)
				require.Equal(t, http.StatusTooManyRequests, status)
				require.Equal(t, "rate_limit_error", kind)
				require.NotEmpty(t, c.Writer.Header().Get("Retry-After"))
			case "unknown_replay":
				require.ErrorIs(t, err, ErrProxyQuarantined)
				require.Contains(t, c.GetString(OpsUpstreamErrorDetailKey), "会话换号检查")
				require.Equal(t, 1, upstream.completionCalls)
			default:
				require.NoError(t, err)
				defer selection.ReleaseFunc()
				want := original.ID
				if mode == "quarantined_after_preflight" {
					want = alternate.ID
				}
				require.Equal(t, want, selection.Account.ID)
				c.Request = c.Request.WithContext(selectedCtx)
				_, err = gateway.Forward(selectedCtx, c, selection.Account, parsed)
				require.NoError(t, err)
				var pinned int64
				require.NoError(t, db.QueryRow(`SELECT account_id FROM claude_web_conversations WHERE NOT compact_retired`).Scan(&pinned))
				require.Equal(t, want, pinned)
			}
		})
	}
}

func TestClaudeWebInterruptedStreamRecoversOnlyMatchingSuffixPostgres(t *testing.T) {
	for _, prefix := range []string{"OK", "different", ""} {
		t.Run(fmt.Sprintf("prefix=%q", prefix), func(t *testing.T) {
			db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
			upstream.streamBody = func(assistant, human string) io.ReadCloser {
				wire := fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\n", assistant, human)
				if prefix != "" {
					wire += fmt.Sprintf("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":%q}}\n\n", prefix)
				}
				return io.NopCloser(io.MultiReader(strings.NewReader(wire), diagnosticFailedReader{}))
			}
			raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"Reply OK confirmed"}]}`)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
			c.Request.Header.Set("X-Claude-Code-Session-Id", uuid.NewString())
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
			require.NoError(t, err)
			parsed.SessionContext = &SessionContext{APIKeyID: 11}
			ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
			require.NoError(t, err)
			c.Request = c.Request.WithContext(ctx)
			_, err = gateway.Forward(ctx, c, account, parsed)
			require.Equal(t, 1, upstream.completionCalls, "断流恢复只能读取原节点")
			var state string
			require.NoError(t, db.QueryRow(`SELECT state FROM claude_web_turns`).Scan(&state))
			if prefix == "different" {
				require.ErrorContains(t, err, "恢复结果与已交付流不一致")
				require.Contains(t, w.Body.String(), "event: error")
				require.NotContains(t, w.Body.String(), "event: message_stop")
				require.Equal(t, "completed", state)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "delivered", state)
			require.Contains(t, w.Body.String(), "event: message_stop")
			require.NotContains(t, w.Body.String(), "event: error")
			var text strings.Builder
			for _, line := range strings.Split(w.Body.String(), "\n") {
				data, found := strings.CutPrefix(line, "data: ")
				if !found {
					continue
				}
				var event struct {
					Type  string `json:"type"`
					Delta struct {
						Text string `json:"text"`
					} `json:"delta"`
				}
				require.NoError(t, json.Unmarshal([]byte(data), &event))
				if event.Type == "content_block_delta" {
					text.WriteString(event.Delta.Text)
				}
			}
			require.Equal(t, "OK confirmed", text.String())
		})
	}
}

type webFailoverUpstream struct {
	HTTPUpstream
	firstID    int64
	status     int
	transport  error
	streamErr  string
	retryAfter string
	attempts   []int64
}

func (u *webFailoverUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/completion") {
		u.attempts = append(u.attempts, id)
		if id == u.firstID && u.status != 0 {
			header := make(http.Header)
			if u.retryAfter != "" {
				header.Set("Retry-After", u.retryAfter)
			}
			body := `{"error":{"message":"temporary unavailable"}}`
			if u.streamErr != "" {
				header.Set("Content-Type", "text/event-stream")
				body = u.streamErr
			}
			return &http.Response{StatusCode: u.status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		if id == u.firstID && u.transport != nil {
			return nil, u.transport
		}
	}
	return u.HTTPUpstream.Do(req, proxy, u.firstID, concurrency)
}

func TestClaudeWebProxyQuarantineBeforeDispatchSwitchesWithoutResending(t *testing.T) {
	db, gateway, first, upstream, _ := newClaudeWebProtocolFixture(t)
	second := *first
	second.ID = 2
	group := int64(95)
	first.GroupIDs, second.GroupIDs = []int64{group}, []int64{group}
	_, err := db.Exec(`INSERT INTO accounts(id,platform,type) VALUES(2,'anthropic','web')`)
	require.NoError(t, err)
	repo := &webFailoverAccounts{accounts: map[int64]*Account{first.ID: first, second.ID: &second}}
	gateway.accountRepo, gateway.settingService.claudeWeb.accounts = repo, repo
	observed := &webFailoverUpstream{HTTPUpstream: upstream, firstID: first.ID, transport: ErrProxyQuarantinedBeforeDispatch}
	gateway.settingService.claudeWeb.upstream = observed
	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"Reply OK."}]}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
	c.Request.Header.Set("X-Claude-Code-Session-Id", uuid.NewString())
	parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
	require.NoError(t, err)
	parsed.GroupID, parsed.SessionContext = &group, &SessionContext{APIKeyID: 11}
	ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
	require.NoError(t, err)
	_, err = gateway.Forward(ctx, c, first, parsed)
	var switchErr *claudeWebAccountSwitch
	require.ErrorAs(t, err, &switchErr)
	require.Equal(t, []int64{first.ID}, observed.attempts, "本地已拦截的请求无需再向原账号重试")
	require.False(t, IsResponseCommitted(c))
	var state string
	require.NoError(t, db.QueryRow(`SELECT state FROM claude_web_turns`).Scan(&state))
	require.Equal(t, "prepared", state)

	ctx = WithClaudeWebAccountSwitch(ctx, err)
	c.Request = c.Request.WithContext(ctx)
	observed.transport = nil
	result, err := gateway.Forward(ctx, c, &second, parsed)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, []int64{first.ID, second.ID}, observed.attempts)
	var accountID int64
	require.NoError(t, db.QueryRow(`SELECT account_id FROM claude_web_conversations WHERE NOT compact_retired`).Scan(&accountID))
	require.Equal(t, second.ID, accountID)
}

func TestClaudeWebAccountFailoverBeforeChatReservationPostgres(t *testing.T) {
	db, gateway, first, upstream, _ := newClaudeWebProtocolFixture(t)
	web := gateway.settingService.claudeWeb
	second := *first
	second.ID = 2
	group := int64(95)
	first.GroupIDs, second.GroupIDs = []int64{group}, []int64{group}
	_, err := db.Exec(`INSERT INTO accounts(id,platform,type) VALUES(2,'anthropic','web')`)
	require.NoError(t, err)
	repo := &webFailoverAccounts{accounts: map[int64]*Account{first.ID: first, second.ID: &second}}
	gateway.accountRepo, web.accounts = repo, repo
	observed := &webFailoverUpstream{HTTPUpstream: upstream, firstID: first.ID}
	web.upstream = observed

	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"Reply OK."}]}`)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
	c.Request.Header.Set("X-Claude-Code-Session-Id", uuid.NewString())
	parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
	require.NoError(t, err)
	parsed.GroupID, parsed.SessionContext = &group, &SessionContext{APIKeyID: 11}
	ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
	require.NoError(t, err)

	first.Schedulable = false
	c.Request = c.Request.WithContext(ctx)
	_, err = gateway.Forward(ctx, c, first, parsed)
	var switchErr *claudeWebAccountSwitch
	require.ErrorAs(t, err, &switchErr)
	require.Empty(t, switchErr.binding.ID)
	ctx = WithClaudeWebAccountSwitch(ctx, err)
	c.Request = c.Request.WithContext(ctx)

	result, err := gateway.Forward(ctx, c, &second, parsed)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, []int64{second.ID}, observed.attempts)
	require.Contains(t, recorder.Body.String(), "event: message_stop")
	var accountID int64
	require.NoError(t, db.QueryRow(`SELECT account_id FROM claude_web_conversations`).Scan(&accountID))
	require.Equal(t, second.ID, accountID)
}

func TestClaudeWebAccountFailoverPostgres(t *testing.T) {
	db, gateway, first, upstream, _ := newClaudeWebProtocolFixture(t)
	web := gateway.settingService.claudeWeb
	second := *first
	second.ID = 2
	_, err := db.Exec(`INSERT INTO accounts(id,platform,type) VALUES(2,'anthropic','web')`)
	require.NoError(t, err)
	repo := &webFailoverAccounts{accounts: map[int64]*Account{1: first, 2: &second}}
	gateway.accountRepo, web.accounts = repo, repo
	fault := &webFailoverUpstream{HTTPUpstream: upstream, firstID: first.ID}
	web.upstream = fault
	group := int64(95)
	first.GroupIDs, second.GroupIDs = []int64{group}, []int64{group}

	for _, scenario := range []struct {
		name       string
		status     int
		streamErr  string
		retryAfter string
		tries      int
	}{
		{name: "http_503", status: http.StatusServiceUnavailable, tries: 2},
		{name: "http_429", status: http.StatusTooManyRequests, retryAfter: "120", tries: 1},
		{name: "sse_429", status: http.StatusOK, retryAfter: "120", tries: 1,
			streamErr: "data: {\"type\":\"ping\"}\n\ndata: {\"type\":\"error\",\"error\":{\"type\":\"rate_limit_error\"}}\n\n"},
	} {
		for _, protocol := range []string{"messages", "chat_completions", "responses"} {
			for _, streaming := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%t", scenario.name, protocol, streaming), func(t *testing.T) {
					sid := uuid.NewString()
					messages := []any{map[string]any{"role": "user", "content": "Remember cedar."}}
					request := func() (*gin.Context, *ParsedRequest, context.Context) {
						payload := map[string]any{"model": "claude-opus-5-5", "max_tokens": 128, "messages": messages, "stream": streaming}
						if protocol == "responses" {
							delete(payload, "messages")
							payload["input"] = messages
						}
						raw, err := json.Marshal(payload)
						require.NoError(t, err)
						c, _ := gin.CreateTestContext(httptest.NewRecorder())
						c.Request = httptest.NewRequest("POST", "/v1/"+protocol, strings.NewReader(string(raw)))
						c.Request.Header.Set("X-Claude-Code-Session-Id", sid)
						parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
						require.NoError(t, err)
						parsed.GroupID, parsed.SessionContext = &group, &SessionContext{APIKeyID: 11}
						var ctx context.Context
						if protocol == "messages" {
							ctx, err = gateway.PrepareClaudeWebSession(c.Request.Context(), c, parsed, 42)
						} else {
							ctx, err = gateway.PrepareClaudeWebCompatibleSession(c.Request.Context(), c, parsed, 42, protocol)
						}
						require.NoError(t, err)
						c.Request = c.Request.WithContext(ctx)
						return c, parsed, ctx
					}
					forward := func(ctx context.Context, c *gin.Context, a *Account, parsed *ParsedRequest) (*ForwardResult, error) {
						c.Request = c.Request.WithContext(ctx)
						if protocol == "messages" {
							return gateway.Forward(ctx, c, a, parsed)
						}
						return gateway.forwardClaudeWebCompatible(ctx, c, a, parsed.Body.Bytes(), parsed, protocol)
					}
					c, parsed, ctx := request()
					seed, err := forward(ctx, c, first, parsed)
					require.NoError(t, err)
					messages = append(messages, map[string]any{"role": "assistant", "content": "OK confirmed"}, map[string]any{"role": "user", "content": "Continue cedar."})
					c, parsed, ctx = request()
					before := len(fault.attempts)
					fault.status, fault.streamErr, fault.retryAfter = scenario.status, scenario.streamErr, scenario.retryAfter
					result, err := forward(ctx, c, first, parsed)
					require.Nil(t, result)
					var switchErr *claudeWebAccountSwitch
					require.ErrorAs(t, err, &switchErr)
					require.Equal(t, scenario.tries, len(fault.attempts)-before)
					for _, attempted := range fault.attempts[before:] {
						require.Equal(t, first.ID, attempted)
					}
					if scenario.retryAfter != "" {
						require.Equal(t, http.StatusTooManyRequests, switchErr.signal.StatusCode)
						require.Equal(t, scenario.retryAfter, switchErr.signal.ResponseHeaders.Get("Retry-After"))
					}
					require.False(t, IsResponseCommitted(c), "可安全重选的拒绝不能提前交付终止错误")
					ctx = WithClaudeWebAccountSwitch(ctx, err)
					require.False(t, claudeWebAccountMatchesBinding(ctx, first))
					require.False(t, claudeWebAccountMatchesBinding(ctx, &Account{ID: 3, Type: AccountTypeOAuth, Platform: PlatformAnthropic}))
					require.True(t, claudeWebAccountMatchesBinding(ctx, &second))
					fault.status = 0
					result, err = forward(ctx, c, &second, parsed)
					require.NoError(t, err)
					require.NotNil(t, result)
					require.Equal(t, second.ID, fault.attempts[len(fault.attempts)-1])
					var oldID, newID, oldChat, newChat string
					require.NoError(t, db.QueryRow(`SELECT conversation_id::text FROM claude_web_turns WHERE request_id=$1`, seed.RequestID).Scan(&oldID))
					require.NoError(t, db.QueryRow(`SELECT conversation_id::text FROM claude_web_turns WHERE request_id=$1`, result.RequestID).Scan(&newID))
					require.NotEqual(t, oldID, newID)
					require.NoError(t, db.QueryRow(`SELECT web_uuid::text FROM claude_web_conversations WHERE id=$1 AND compact_retired AND account_replaced`, oldID).Scan(&oldChat))
					require.NoError(t, db.QueryRow(`SELECT web_uuid::text FROM claude_web_conversations WHERE id=$1 AND account_id=2 AND NOT compact_retired`, newID).Scan(&newChat))
					require.NotEqual(t, oldChat, newChat)
					require.Contains(t, upstream.conversations[newChat].Messages[0].Text, "Remember cedar.")
					c, parsed, ctx = request()
					replay, err := forward(ctx, c, &second, parsed)
					require.NoError(t, err)
					require.Equal(t, result.RequestID, replay.RequestID)
					messages = append(messages, map[string]any{"role": "assistant", "content": "OK confirmed"}, map[string]any{"role": "user", "content": "Third round."})
					until := time.Now().Add(time.Hour)
					second.RateLimitResetAt = &until
					c, parsed, ctx = request()
					require.True(t, claudeWebAccountMatchesBinding(ctx, first))
					second.RateLimitResetAt = nil
					_, err = forward(ctx, c, first, parsed)
					require.NoError(t, err)
				})
			}
		}
	}
}
