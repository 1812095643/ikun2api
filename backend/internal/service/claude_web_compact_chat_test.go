//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type compactTurnResult struct {
	result *ForwardResult
	body   string
	err    error
}

func sendCompactTurn(g *GatewayService, a *Account, client, agent, system string, msgs []any, stream bool) compactTurnResult {
	raw, err := json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_tokens": 128, "messages": msgs, "stream": stream, "system": system})
	if err != nil {
		return compactTurnResult{err: err}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(raw)))
	c.Request.Header.Set("User-Agent", agent)
	if client != "" {
		c.Request.Header.Set("X-Claude-Code-Session-Id", client)
	}
	pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
	if err != nil {
		return compactTurnResult{err: err}
	}
	pr.SessionContext = &SessionContext{APIKeyID: 11}
	ctx, err := g.PrepareClaudeWebSession(c.Request.Context(), c, pr, 42)
	if err != nil {
		return compactTurnResult{err: err}
	}
	c.Request = c.Request.WithContext(ctx)
	r, err := g.Forward(ctx, c, a, pr)
	return compactTurnResult{r, w.Body.String(), err}
}

// 模拟已通过入口准入，等待原会话锁期间管理员修改了账号的情况。
func TestClaudeWebRetiredReplayRechecksAccountPostgres(t *testing.T) {
	_, g, a, up, flags := newClaudeWebProtocolFixture(t)
	group := int64(44)
	a.GroupIDs = []int64{group}
	sid := uuid.NewString()
	const agent = "claude-cli/2.1.333 (external, cli)"
	prepare := func(text string) (*gin.Context, *ParsedRequest, context.Context) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"model": "claude-opus-5-5", "max_tokens": 128, "messages": []any{map[string]any{"role": "user", "content": text}}})
		require.NoError(t, err)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/messages", strings.NewReader(string(body)))
		c.Request.Header.Set("User-Agent", agent)
		c.Request.Header.Set("X-Claude-Code-Session-Id", sid)
		pr, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		require.NoError(t, err)
		pr.GroupID = &group
		pr.SessionContext = &SessionContext{APIKeyID: 11}
		ctx, err := g.PrepareClaudeWebSession(c.Request.Context(), c, pr, 42)
		require.NoError(t, err)
		c.Request = c.Request.WithContext(ctx)
		return c, pr, ctx
	}
	run := func(text string) *ForwardResult {
		t.Helper()
		c, pr, ctx := prepare(text)
		r, err := g.Forward(ctx, c, a, pr)
		require.NoError(t, err)
		return r
	}
	original := run("first")
	run(claudeCodeCompactedPrefix + "\n\nNew summary; continue from it.")
	before := up.completionCalls
	for _, tc := range []struct {
		name   string
		change func() func()
	}{
		{"关闭渠道", func() func() { flags.enabled = false; return func() { flags.enabled = true } }},
		{"移出分组", func() func() { a.GroupIDs = nil; return func() { a.GroupIDs = []int64{group} } }},
		{"更换组织", func() func() {
			old := a.Credentials["org_uuid"]
			a.Credentials["org_uuid"] = "new-org"
			return func() { a.Credentials["org_uuid"] = old }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, pr, ctx := prepare("first")
			undo := tc.change()
			defer undo()
			r, err := g.Forward(ctx, c, a, pr)
			require.Error(t, err)
			require.Nil(t, r)
			require.NotEqual(t, 200, c.Writer.Status())
			require.Equal(t, before, up.completionCalls)
		})
	}
	again := run("first")
	require.Equal(t, original.RequestID, again.RequestID)
	require.Equal(t, before, up.completionCalls)
}

func TestClaudeWebCompactRotatesChatPostgres(t *testing.T) {
	ctx := context.Background()
	db, gateway, account, up, _ := newClaudeWebProtocolFixture(t)
	web := gateway.settingService.claudeWeb
	user := func(t string) map[string]any { return map[string]any{"role": "user", "content": t} }
	wrap := func(t string) map[string]any {
		return user(claudeCodeCompactedPrefix + "\n\n<system-reminder>\n<tools-used-before-summary>Bash</tools-used-before-summary>\n</system-reminder>\n" + t + claudeCodeCompactTranscript + "/home/lab/private.jsonl" + claudeCodeCompactContinue)
	}
	reply := map[string]any{"role": "assistant", "content": "OK confirmed"}
	const agent = "claude-cli/2.1.333 (external, cli)"
	lookup := func(r *ForwardResult) (string, string) {
		t.Helper()
		var id, webID string
		require.NoError(t, db.QueryRow(`SELECT c.id::text,c.web_uuid::text FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id WHERE t.request_id=$1`, r.RequestID).Scan(&id, &webID))
		return id, webID
	}
	t.Run("手动压缩后并发只新建一次且多轮续在新聊天", func(t *testing.T) {
		sid := uuid.NewString()
		firstQ := user("private unretained original text")
		first := sendCompactTurn(gateway, account, sid, agent, "old system", []any{firstQ}, false)
		require.NoError(t, first.err)
		oldID, oldWeb := lookup(first.result)
		old := up.conversations[oldWeb]
		source := []any{firstQ, reply, user(testCompactPrompt)}
		comp := sendCompactTurn(gateway, account, sid, agent, "old system", source, true)
		require.NoError(t, comp.err)
		require.Contains(t, comp.body, "OK confirmed")
		require.Len(t, old.Messages, 4)
		require.Equal(t, old.Messages[1].UUID, old.Messages[2].ParentUUID)
		var hash string
		require.NoError(t, db.QueryRow(`SELECT compact_summary_hash FROM claude_web_turns WHERE request_id=$1`, comp.result.RequestID).Scan(&hash))
		require.NotEmpty(t, hash)
		beforeGen, beforeChats := up.completionCalls, len(up.conversations)
		history := []any{wrap("OK confirmed"), user("continue from summary only")}
		barrier := make(chan struct{})
		out := make(chan compactTurnResult, 2)
		// 用不同实例的内存队列发起同一首轮，只有持久化会话锁能保证跨实例只生成一次。
		secondSettings := &SettingService{settingRepo: gateway.settingService.settingRepo}
		secondSettings.claudeWeb = &ClaudeWebService{db: db, settings: secondSettings, accounts: web.accounts, proxies: web.proxies, upstream: up, encryptor: web.encryptor, hashKey: web.hashKey}
		secondGateway := &GatewayService{settingService: secondSettings, accountRepo: gateway.accountRepo}
		createCount := len(up.createAttempts)
		for i, g := range []*GatewayService{gateway, secondGateway} {
			go func(node *GatewayService, stream bool) {
				<-barrier
				out <- sendCompactTurn(node, account, sid, agent, "new system", history, stream)
			}(g, i == 1)
		}
		close(barrier)
		one, two := <-out, <-out
		require.NoError(t, one.err)
		require.NoError(t, two.err)
		require.Equal(t, one.result.RequestID, two.result.RequestID)
		require.Equal(t, beforeGen+1, up.completionCalls)
		require.Len(t, up.conversations, beforeChats+1)
		require.Len(t, up.createAttempts, createCount+1)
		newID, newWeb := lookup(one.result)
		require.NotEqual(t, oldID, newID)
		require.NotEqual(t, oldWeb, newWeb)
		chat := up.conversations[newWeb]
		require.Len(t, chat.Messages, 2)
		require.Equal(t, claudeWebRootParent, chat.Messages[0].ParentUUID)
		require.Contains(t, chat.Messages[0].Text, "OK confirmed")
		require.Contains(t, chat.Messages[0].Text, "new system")
		require.Contains(t, chat.Messages[0].Text, "continue from summary only")
		require.NotContains(t, chat.Messages[0].Text, "private unretained")
		require.NotContains(t, chat.Messages[0].Text, "old system")
		require.NotContains(t, chat.Messages[0].Text, "private.jsonl")
		require.Len(t, old.Messages, 4)
		late := sendCompactTurn(gateway, account, sid, agent, "old system", source, false)
		require.NoError(t, late.err)
		require.Equal(t, comp.result.RequestID, late.result.RequestID)
		require.Equal(t, beforeGen+1, up.completionCalls)
		followHistory := append(append([]any{}, history...), reply, user("next question"))
		third := sendCompactTurn(gateway, account, sid, agent, "new system", followHistory, false)
		require.NoError(t, third.err)
		require.Equal(t, chat.Messages[1].UUID, chat.Messages[2].ParentUUID)
		require.NotContains(t, chat.Messages[2].Text, claudeCodeCompactedPrefix)
		// 同一个摘要再次真正产生时也是新一代，不能误认作之前的首轮重放。
		secondComp := sendCompactTurn(gateway, account, sid, agent, "new system", append(append([]any{}, followHistory...), reply, user(testCompactPrompt)), false)
		require.NoError(t, secondComp.err)
		firstOfNext := sendCompactTurn(gateway, account, sid, agent, "new system", []any{wrap("OK confirmed"), user("after second compression")}, false)
		require.NoError(t, firstOfNext.err)
		_, lastWeb := lookup(firstOfNext.result)
		require.NotEqual(t, newWeb, lastWeb)
		require.NotEqual(t, oldWeb, lastWeb)
		var activeScope, activeClient string
		require.NoError(t, db.QueryRow(`SELECT scope_hash,client_hash FROM claude_web_conversations WHERE web_uuid=$1`, lastWeb).Scan(&activeScope, &activeClient))
		release, _, err := web.conversationLease(ctx, claudeWebLockIdentity(&claudeWebBinding{Scope: activeScope, Client: activeClient}))
		require.NoError(t, err)
		defer release()
		_, err = db.Exec(`UPDATE claude_web_conversations SET last_request_at=NOW()-interval '21 minutes' WHERE id=$1`, oldID)
		require.NoError(t, err)
		require.NoError(t, web.expireIdleSessions(ctx, webIdleDefaultMinutes))
		var deleted string
		require.NoError(t, db.QueryRow(`SELECT web_uuid::text FROM claude_web_session_deletions WHERE web_uuid=$1`, oldWeb).Scan(&deleted))
		require.Equal(t, oldWeb, deleted)
		var active string
		require.NoError(t, db.QueryRow(`SELECT web_uuid::text FROM claude_web_conversations WHERE web_uuid=$1 AND NOT compact_retired`, lastWeb).Scan(&active))
		require.Equal(t, lastWeb, active)
	})
	t.Run("客户端摘要不匹配仍可隔离新开且核对保留回执", func(t *testing.T) {
		sid := uuid.NewString()
		q := user("source-only secret")
		one := sendCompactTurn(gateway, account, sid, agent, "original", []any{q}, false)
		require.NoError(t, one.err)
		_, oldWeb := lookup(one.result)
		local := sendCompactTurn(gateway, account, sid, agent, "original", []any{q, reply, user(testCompactPrompt)}, false)
		require.NoError(t, local.err)
		sourceReply := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(one.body), &sourceReply))
		wrong := map[string]any{"role": "assistant", "content": "other", "id": "msg_" + uuid.NewString()}
		before := up.completionCalls
		fail := sendCompactTurn(gateway, account, sid, agent, "current", []any{wrap("client summary"), wrong, user("next")}, false)
		require.ErrorIs(t, fail.err, errClaudeWebHistoryConflict)
		require.Equal(t, before, up.completionCalls)
		require.Len(t, up.conversations[oldWeb].Messages, 4)
		empty := sendCompactTurn(gateway, account, sid, agent, "current", []any{wrap("")}, false)
		require.ErrorIs(t, empty.err, errClaudeWebCompactionUnverified)
		otherClient := sendCompactTurn(gateway, account, sid, "ordinary-client", "current", []any{wrap("not a compaction"), user("next")}, false)
		require.Error(t, otherClient.err)
		// 不读原网页；即便原聊天已经不可用了，输入仍能开启完全独立的新聊天。
		delete(up.conversations, oldWeb)
		tailCall := map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": "recent-read", "name": "Read", "input": map[string]any{"path": "notes.txt"}}}}
		tailResult := map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "recent-read", "content": "result from the retained tool"}}}
		history := []any{wrap("client summary"), sourceReply, tailCall, tailResult, user("retained question")}
		account.Schedulable = false
		denied := sendCompactTurn(gateway, account, sid, agent, "current", history, false)
		account.Schedulable = true
		require.Error(t, denied.err)
		require.Equal(t, 503, claudeWebErrorStatus(denied.err, 0))
		require.Equal(t, before, up.completionCalls)
		r := sendCompactTurn(gateway, account, sid, agent, "current", history, false)
		require.NoError(t, r.err)
		id, webID := lookup(r.result)
		require.NotEqual(t, oldWeb, webID)
		chat := up.conversations[webID]
		require.Len(t, chat.Messages, 2)
		require.Contains(t, chat.Messages[0].Text, "client summary")
		require.Contains(t, chat.Messages[0].Text, "retained question")
		require.Contains(t, chat.Messages[0].Text, "result from the retained tool")
		require.Contains(t, chat.Messages[0].Text, "notes.txt")
		require.NotContains(t, chat.Messages[0].Text, "source-only secret")
		require.NotContains(t, up.conversations, oldWeb)
		savedReply := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(r.body), &savedReply))
		again := sendCompactTurn(gateway, account, sid, agent, "current", append(append([]any{}, history...), savedReply, user("next after retained reply")), false)
		require.NoError(t, again.err)
		require.Equal(t, chat.Messages[1].UUID, chat.Messages[2].ParentUUID)
		replay := sendCompactTurn(gateway, account, sid, agent, "current", history, true)
		require.NoError(t, replay.err)
		require.Equal(t, r.result.RequestID, replay.result.RequestID)
		changed := sendCompactTurn(gateway, account, sid, agent, "current", []any{wrap("another client summary"), user("start second epoch")}, false)
		require.NoError(t, changed.err)
		before = up.completionCalls
		oldRetry := sendCompactTurn(gateway, account, sid, agent, "current", history, false)
		require.NoError(t, oldRetry.err)
		require.Equal(t, r.result.RequestID, oldRetry.result.RequestID)
		require.Equal(t, before, up.completionCalls)
		stale := sendCompactTurn(gateway, account, sid, agent, "current", []any{wrap("client summary"), user("late unsent question")}, false)
		require.ErrorIs(t, stale.err, errClaudeWebCompactionSuperseded)
		require.Equal(t, before, up.completionCalls)
		var retired bool
		require.NoError(t, db.QueryRow(`SELECT compact_retired FROM claude_web_conversations WHERE id=$1`, id).Scan(&retired))
		require.True(t, retired)
	})
	t.Run("建聊响应未知时只核对持久化候选不二次建聊", func(t *testing.T) {
		sid := uuid.NewString()
		seed := sendCompactTurn(gateway, account, sid, agent, "s", []any{user("startup")}, false)
		require.NoError(t, seed.err)
		_, old := lookup(seed.result)
		history := []any{wrap("checkpoint"), user("resume")}
		before := up.completionCalls
		created := len(up.conversations)
		postCount := len(up.createAttempts)
		up.createUnknown = true
		defer func() { up.createUnknown = false }()
		bad := sendCompactTurn(gateway, account, sid, agent, "s", history, false)
		require.Error(t, bad.err)
		require.Equal(t, before, up.completionCalls)
		require.Len(t, up.conversations, created+1)
		up.createUnknown = false
		fixed := sendCompactTurn(gateway, account, sid, agent, "s", history, false)
		require.NoError(t, fixed.err)
		_, newWeb := lookup(fixed.result)
		require.NotEqual(t, old, newWeb)
		require.Len(t, up.conversations, created+1)
		require.Equal(t, before+1, up.completionCalls)
		re := sendCompactTurn(gateway, account, sid, agent, "s", history, true)
		require.NoError(t, re.err)
		require.Equal(t, fixed.result.RequestID, re.result.RequestID)
		require.Len(t, up.createAttempts, postCount+1)
		// 如果第一次创建请求没有到达上游，重试只允许使用原先登记的候选 UUID。
		up.rejectCreate = true
		defer func() { up.rejectCreate = false }()
		history = []any{wrap("next recovered summary"), user("reply again")}
		bad = sendCompactTurn(gateway, account, sid, agent, "s", history, false)
		require.Error(t, bad.err)
		before = up.completionCalls
		up.rejectCreate = false
		fixed = sendCompactTurn(gateway, account, sid, agent, "s", history, true)
		require.NoError(t, fixed.err)
		require.Equal(t, before+1, up.completionCalls)
		require.Len(t, up.createAttempts, postCount+3)
		require.Equal(t, up.createAttempts[postCount+1], up.createAttempts[postCount+2])
		require.Len(t, up.conversations, created+2)
	})
	t.Run("匿名首轮重试和后续历史匹配但相同摘要不串聊天", func(t *testing.T) {
		hist := []any{wrap("anonymous same summary"), user("first anonymous task")}
		a := sendCompactTurn(gateway, account, "", agent, "anonymous", hist, false)
		require.NoError(t, a.err)
		id, webID := lookup(a.result)
		re := sendCompactTurn(gateway, account, "", agent, "anonymous", hist, true)
		require.NoError(t, re.err)
		require.Equal(t, a.result.RequestID, re.result.RequestID)
		r := sendCompactTurn(gateway, account, "", agent, "anonymous", append(append([]any{}, hist...), reply, user("second anonymous turn")), false)
		require.NoError(t, r.err)
		next, _ := lookup(r.result)
		require.Equal(t, id, next)
		chat := up.conversations[webID]
		require.Equal(t, chat.Messages[1].UUID, chat.Messages[2].ParentUUID)
		other := sendCompactTurn(gateway, account, "", agent, "anonymous", []any{wrap("anonymous same summary"), user("different anonymous task")}, false)
		require.NoError(t, other.err)
		otherID, _ := lookup(other.result)
		require.NotEqual(t, id, otherID)
	})
}
