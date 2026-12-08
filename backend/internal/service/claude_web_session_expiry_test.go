//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type idleDeleteUpstream struct {
	HTTPUpstream
	send func(*http.Request, string, int64) (*http.Response, error)
}

func (u *idleDeleteUpstream) Do(r *http.Request, proxy string, id int64, _ int) (*http.Response, error) {
	return u.send(r, proxy, id)
}

func TestClaudeWebIdleSessionsPostgres(t *testing.T) {
	db, gateway, account, _, settings := newClaudeWebProtocolFixture(t)
	ctx := context.Background()
	web := gateway.settingService.claudeWeb
	insert := func(age int) idleWebSession {
		t.Helper()
		b := idleWebSession{id: uuid.NewString(), webID: uuid.NewString(), scope: "scope", client: uuid.NewString(), accountID: account.ID}
		err := db.QueryRow(`INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid,last_request_at) VALUES($1,$2,$3,'config',$4,'org',$5,NOW()-$6*interval '1 minute') RETURNING last_request_at`, b.id, b.scope, b.client, b.accountID, b.webID, age).Scan(&b.activity)
		require.NoError(t, err)
		return b
	}
	exists := func(id string) bool {
		t.Helper()
		var present bool
		require.NoError(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM claude_web_conversations WHERE id=$1)`, id).Scan(&present))
		return present
	}
	binding := func(b idleWebSession) *claudeWebBinding {
		return &claudeWebBinding{ID: b.id, Client: b.client, Scope: b.scope, WebID: b.webID, AccountID: b.accountID}
	}
	old, recent, active, queued, touched := insert(21), insert(19), insert(25), insert(25), insert(25)
	oldTurn := uuid.NewString()
	_, err := db.Exec(`INSERT INTO claude_web_turns(id,conversation_id,parent_uuid,request_hash,prompt_hash,state,request_id) VALUES($1,$2,'parent','request','prompt','delivered','test-turn')`, oldTurn, old.id)
	require.NoError(t, err)
	sessions, _, err := web.ListAccountSessions(ctx, account, old.id, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.True(t, old.activity.Equal(sessions[0].LastActivityAt))
	_, _, err = web.ListAccountSessionTurns(ctx, account, uuid.MustParse(old.id), 10, 0)
	require.NoError(t, err)
	require.NoError(t, web.touchSessionRequest(ctx, binding(touched)))
	removed, err := web.expireIdleSession(ctx, touched)
	require.NoError(t, err)
	require.False(t, removed, "扫描后收到的新请求不能误删")
	other := &ClaudeWebService{db: db}
	release, _, err := other.conversationLease(ctx, claudeWebLockIdentity(binding(active)))
	require.NoError(t, err)
	defer release()
	unlock, _, err := web.enterConversationQueue(ctx, claudeWebAdvisoryKey(claudeWebLockIdentity(binding(queued))))
	require.NoError(t, err)
	defer unlock()
	result, err := web.UpdateAccountSessions(ctx, account, "close", []uuid.UUID{uuid.MustParse(old.id)})
	require.NoError(t, err)
	require.Equal(t, "updated", result[0].Status)
	settings.enabled = false
	require.NoError(t, web.runIdleSessionCleanup(ctx))
	settings.enabled = true
	require.False(t, exists(old.id))
	for _, b := range []idleWebSession{recent, active, queued, touched} {
		require.True(t, exists(b.id))
	}
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM claude_web_turns WHERE id=$1`, oldTurn).Scan(&count))
	require.Zero(t, count)
	newWeb := uuid.NewString()
	_, err = db.Exec(`INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid) VALUES($1,$2,$3,'config',$4,'org',$5)`, old.id, old.scope, old.client, old.accountID, newWeb)
	require.NoError(t, err)
	removed, err = web.expireIdleSession(ctx, old)
	require.NoError(t, err)
	require.False(t, removed)
	sibling := uuid.NewString()
	_, err = db.Exec(`INSERT INTO claude_web_session_deletions(web_uuid,account_id,org_uuid,next_attempt_at) VALUES($1,$2,'org',clock_timestamp())`, sibling, account.ID)
	require.NoError(t, err)
	calls := 0
	status := http.StatusTooManyRequests
	web.upstream = &idleDeleteUpstream{send: func(req *http.Request, proxy string, id int64) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodDelete, req.Method)
		require.Equal(t, "/api/organizations/org/chat_conversations/"+old.webID, req.URL.Path)
		require.Equal(t, "http://127.0.0.1:19876", proxy)
		require.Equal(t, account.ID, id)
		cookie, err := req.Cookie("sessionKey")
		require.NoError(t, err)
		require.Equal(t, "fixture-session", cookie.Value)
		var body map[string]string
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		require.Equal(t, old.webID, body["uuid"])
		return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": []string{"600"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}}
	worked, err := web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, 1, calls)
	var deferred bool
	require.NoError(t, db.QueryRow(`SELECT next_attempt_at>NOW()+interval '9 minutes' FROM claude_web_session_deletions WHERE web_uuid=$1`, old.webID).Scan(&deferred))
	require.True(t, deferred)
	require.NoError(t, db.QueryRow(`SELECT next_attempt_at>NOW()+interval '9 minutes' FROM claude_web_session_deletions WHERE web_uuid=$1`, sibling).Scan(&deferred))
	require.True(t, deferred)
	worked, err = web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.False(t, worked)
	due := func() {
		_, e := db.Exec(`UPDATE claude_web_session_deletions SET next_attempt_at=NOW() WHERE web_uuid=$1`, old.webID)
		require.NoError(t, e)
	}
	due()
	account.Credentials["org_uuid"] = "different"
	worked, err = web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, 1, calls)
	account.Credentials["org_uuid"] = "org"
	due()
	status = http.StatusNotFound
	worked, err = web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, 2, calls)
	require.True(t, exists(old.id))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM claude_web_session_deletions WHERE web_uuid=$1`, old.webID).Scan(&count))
	require.Zero(t, count)
}

type idlePausedAtLookup struct {
	AccountRepository
	pause func()
}

func (a idlePausedAtLookup) GetByID(ctx context.Context, id int64) (*Account, error) {
	a.pause()
	return a.AccountRepository.GetByID(ctx, id)
}

func TestClaudeWebIdlePolicyChangesPostgres(t *testing.T) {
	db, gateway, account, _, settings := newClaudeWebProtocolFixture(t)
	ctx := context.Background()
	web := gateway.settingService.claudeWeb
	change := func(key, value string) {
		t.Helper()
		_, err := db.Exec(`INSERT INTO settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, key, value)
		require.NoError(t, err)
	}
	b := idleWebSession{id: uuid.NewString(), webID: uuid.NewString(), scope: "idle-policy", client: uuid.NewString(), accountID: account.ID}
	_, err := db.Exec(`INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid,last_request_at) VALUES($1,$2,$3,'config',$4,'org',$5,NOW()-interval '25 minutes')`, b.id, b.scope, b.client, b.accountID, b.webID)
	require.NoError(t, err)
	p, err := web.IdleSessionPolicy(ctx)
	require.NoError(t, err)
	require.Equal(t, ClaudeWebIdlePolicy{Enabled: true, Minutes: 20}, p)
	change(SettingKeyClaudeWebIdleTimeoutMinutes, "60")
	// 旧扫描已选中，但保存了更长时限，应在锁内复核并保留。
	ok, err := web.expireIdleSession(ctx, b)
	require.NoError(t, err)
	require.False(t, ok)
	change(SettingKeyClaudeWebIdleCleanupEnabled, "false")
	change(SettingKeyClaudeWebIdleTimeoutMinutes, "1")
	require.NoError(t, web.runIdleSessionCleanup(ctx))
	ok, err = web.expireIdleSession(ctx, b)
	require.NoError(t, err)
	require.False(t, ok)
	change(SettingKeyClaudeWebIdleCleanupEnabled, "true")
	change(SettingKeyClaudeWebIdleTimeoutMinutes, "bad")
	require.NoError(t, web.runIdleSessionCleanup(ctx))
	ok, err = web.expireIdleSession(ctx, b)
	require.NoError(t, err)
	require.False(t, ok)
	change(SettingKeyClaudeWebIdleTimeoutMinutes, "1")
	settings.enabled = false
	require.NoError(t, web.runIdleSessionCleanup(ctx))
	var attempts int
	require.NoError(t, db.QueryRow(`SELECT attempts FROM claude_web_session_deletions WHERE web_uuid=$1`, b.webID).Scan(&attempts))
	require.Zero(t, attempts)
	settings.enabled = true
	change(SettingKeyClaudeWebIdleCleanupEnabled, "false")
	ok, err = web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	require.NoError(t, db.QueryRow(`SELECT attempts FROM claude_web_session_deletions WHERE web_uuid=$1`, b.webID).Scan(&attempts))
	require.Zero(t, attempts)
	change(SettingKeyClaudeWebIdleCleanupEnabled, "true")
	accounts := web.accounts
	web.accounts = idlePausedAtLookup{accounts, func() { change(SettingKeyClaudeWebIdleCleanupEnabled, "false") }}
	web.upstream = &idleDeleteUpstream{send: func(*http.Request, string, int64) (*http.Response, error) {
		t.Fatal("暂停后不可发起上游删除")
		return nil, nil
	}}
	ok, err = web.deleteNextIdleWebChat(ctx)
	require.NoError(t, err)
	require.False(t, ok)
	web.accounts = accounts
	_, err = db.Exec(`UPDATE claude_web_session_deletions SET next_attempt_at=now() WHERE web_uuid=$1`, b.webID)
	require.NoError(t, err)
	change(SettingKeyClaudeWebIdleCleanupEnabled, "true")
	web.upstream = &idleDeleteUpstream{send: func(r *http.Request, _ string, id int64) (*http.Response, error) {
		require.Equal(t, account.ID, id)
		require.True(t, strings.HasSuffix(r.URL.Path, "/"+b.webID))
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: http.NoBody}, nil
	}}
	require.NoError(t, web.runIdleSessionCleanup(ctx))
	var total int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM claude_web_session_deletions`).Scan(&total))
	require.Zero(t, total)
}

func TestClaudeWebIdleReplayRenewsRequestTimePostgres(t *testing.T) {
	db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
	web := gateway.settingService.claudeWeb
	session := uuid.NewString()
	request := `{"model":"claude-opus-5-5","max_tokens":128,"messages":[{"role":"user","content":"first"}]}`
	prepare := func() (*gin.Context, *ParsedRequest, context.Context) {
		t.Helper()
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(request))
		c.Request.Header.Set("X-Claude-Code-Session-Id", session)
		pr, e := ParseGatewayRequest(NewRequestBodyRef([]byte(request)), PlatformAnthropic)
		require.NoError(t, e)
		pr.SessionContext = &SessionContext{APIKeyID: 42}
		ctx, e := gateway.PrepareClaudeWebSession(context.Background(), c, pr, 44)
		require.NoError(t, e)
		c.Request = c.Request.WithContext(ctx)
		return c, pr, ctx
	}
	c, pr, ctx := prepare()
	r, e := gateway.Forward(ctx, c, account, pr)
	require.NoError(t, e)
	var id string
	require.NoError(t, db.QueryRow(`SELECT conversation_id FROM claude_web_turns WHERE request_id=$1`, r.RequestID).Scan(&id))
	age := func() {
		_, e := db.Exec(`UPDATE claude_web_conversations SET last_request_at=NOW()-interval '25 minutes' WHERE id=$1`, id)
		require.NoError(t, e)
	}
	age()
	c, pr, ctx = prepare()
	require.NoError(t, web.expireIdleSessions(ctx, webIdleDefaultMinutes))
	age()
	again, e := gateway.Forward(ctx, c, account, pr)
	require.NoError(t, e)
	require.Equal(t, r.RequestID, again.RequestID)
	require.Equal(t, 1, upstream.completionCalls)
	var lag float64
	require.NoError(t, db.QueryRow(`SELECT EXTRACT(epoch FROM NOW()-last_request_at) FROM claude_web_conversations WHERE id=$1`, id).Scan(&lag))
	since := time.Duration(lag * float64(time.Second))
	require.Less(t, since, time.Minute)
	require.NoError(t, web.expireIdleSessions(ctx, webIdleDefaultMinutes))
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM claude_web_conversations WHERE id=$1`, id).Scan(&count))
	require.Equal(t, 1, count)
	age()
	require.NoError(t, web.expireIdleSessions(ctx, webIdleDefaultMinutes))
	c, pr, ctx = prepare()
	rebuilt, e := gateway.Forward(ctx, c, account, pr)
	require.NoError(t, e)
	require.NotEqual(t, r.RequestID, rebuilt.RequestID)
	var replacement string
	require.NoError(t, db.QueryRow(`SELECT conversation_id FROM claude_web_turns WHERE request_id=$1`, rebuilt.RequestID).Scan(&replacement))
	require.NotEqual(t, id, replacement)
	stale, e := web.UpdateAccountSessions(ctx, account, "close", []uuid.UUID{uuid.MustParse(id)})
	require.NoError(t, e)
	require.Equal(t, "not_found", stale[0].Status)
}
