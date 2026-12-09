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

func TestClaudeWebAutomaticHistoryRecoveryPostgres(t *testing.T) {
	db, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
	user := func(text string) map[string]any { return map[string]any{"role": "user", "content": text} }
	assistant := func(text string) map[string]any { return map[string]any{"role": "assistant", "content": text} }
	var readyToForward func()
	send := func(session string, history []map[string]any, stream bool) (*ForwardResult, string, error) {
		raw, err := json.Marshal(map[string]any{"model": "claude-opus-5-5", "stream": stream, "max_tokens": 128, "messages": history})
		if err != nil {
			return nil, "", err
		}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(raw)))
		c.Request.Header.Set("X-Claude-Code-Session-Id", session)
		pr, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
		if err != nil {
			return nil, "", err
		}
		pr.SessionContext = &SessionContext{APIKeyID: 92}
		ctx, err := gateway.PrepareClaudeWebSession(c.Request.Context(), c, pr, 91)
		if err != nil {
			return nil, "", err
		}
		c.Request = c.Request.WithContext(ctx)
		if readyToForward != nil {
			readyToForward()
		}
		res, err := gateway.Forward(ctx, c, account, pr)
		return res, rec.Body.String(), err
	}
	t.Run("编辑中间和首条消息并切回原分支", func(t *testing.T) {
		session := uuid.NewString()
		before := upstream.completionCalls
		type msg = map[string]any
		ask := func(history []msg) msg {
			t.Helper()
			_, body, err := send(session, history, false)
			require.NoError(t, err)
			var reply msg
			require.NoError(t, json.Unmarshal([]byte(body), &reply))
			return reply
		}
		plain := func(reply msg) msg { return msg{"role": "assistant", "content": reply["content"]} }
		q1, q2, q3 := user("共同起点"), user("确定约束"), user("旧问题：用 Java 举例")
		a1 := ask([]msg{q1})
		a2 := ask([]msg{q1, plain(a1), q2})
		var webID string
		require.NoError(t, db.QueryRow(`SELECT c.web_uuid FROM claude_web_turns t JOIN claude_web_conversations c ON c.id=t.conversation_id WHERE t.id=$1`, strings.TrimPrefix(a2["id"].(string), "msg_")).Scan(&webID))
		chat := upstream.conversations[webID]
		require.NotNil(t, chat)
		tip2 := chat.Messages[3].UUID
		original := []msg{q1, plain(a1), q2, plain(a2), q3}
		a3 := ask(original)
		tipOld := chat.Messages[5].UUID
		oldTail := user("旧分支的后续")
		ask(append(original, plain(a3), oldTail))
		require.Equal(t, tipOld, chat.Messages[6].ParentUUID)
		saved := append([]claudeweb.WebMessage(nil), chat.Messages...)
		edited := []msg{q1, a1, q2, a2, user("改过的问题：用 Go 举例")}
		editedReply := ask(edited)
		require.Equal(t, tip2, chat.Messages[8].ParentUUID, "编辑第三个问题应从第二个回答分支")
		require.Contains(t, chat.Messages[8].Text, "用 Go 举例")
		require.NotContains(t, chat.Messages[8].Text, "共同起点")
		require.NotContains(t, chat.Messages[8].Text, "旧分支的后续")
		tipNew := chat.Messages[9].UUID
		// 两条分支刻意返回同样的回答文本，通过客户端所选历史、上游父节点与持久轮次区分。
		require.Equal(t, a3["content"], editedReply["content"])
		require.NotEqual(t, a3["id"], editedReply["id"])
		follow := user("再举一例")
		ask(append(edited, editedReply, follow))
		require.Equal(t, tipNew, chat.Messages[10].ParentUUID)
		ask(append(original, plain(a3), follow))
		require.Equal(t, tipOld, chat.Messages[12].ParentUUID)
		replay, _, err := send(session, edited, true)
		require.NoError(t, err)
		require.Equal(t, editedReply["id"], "msg_"+strings.TrimPrefix(replay.RequestID, "claude_web:"))
		require.Equal(t, before+7, upstream.completionCalls)
		ask([]msg{user("编辑后的第一条消息")})
		require.Equal(t, claudeWebRootParent, chat.Messages[14].ParentUUID)
		require.Equal(t, saved, chat.Messages[:len(saved)])
		require.Equal(t, before+8, upstream.completionCalls)
	})
	t.Run("升级前已保存的完整回复信封仍可在原位置编辑", func(t *testing.T) {
		session := uuid.NewString()
		first := user("旧数据中的第一条问题")
		second := user("修改这里的下一条问题")
		_, body, err := send(session, []map[string]any{first}, false)
		require.NoError(t, err)
		var a1, a2 map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &a1))
		_, body, err = send(session, []map[string]any{first, a1, second}, false)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal([]byte(body), &a2))
		id := strings.TrimPrefix(a2["id"].(string), "msg_")
		oldPrefix := []map[string]any{first, a1, second, {"role": "assistant", "content": a2["content"]}}
		var oldHistory []json.RawMessage
		for _, m := range oldPrefix {
			data, err := json.Marshal(m)
			require.NoError(t, err)
			canonical, err := claudeweb.CanonicalMessage(data)
			require.NoError(t, err)
			oldHistory = append(oldHistory, canonical)
		}
		oldHash := gateway.settingService.claudeWeb.historyHash(oldHistory)
		var actualParent, webID string
		require.NoError(t, db.QueryRow(`UPDATE claude_web_turns t SET history_hash=$1 FROM claude_web_conversations c WHERE t.id=$2 AND c.id=t.conversation_id RETURNING t.assistant_uuid,c.web_uuid`, oldHash, id).Scan(&actualParent, &webID))
		chat := upstream.conversations[webID]
		require.NotNil(t, chat)
		history := []map[string]any{first, a1, second, a2, user("第三条问题的初稿")}
		_, _, err = send(session, history, false)
		require.NoError(t, err)
		history[4] = user("第三条问题的修订稿")
		_, _, err = send(session, history, true)
		require.NoError(t, err)
		require.Equal(t, actualParent, chat.Messages[4].ParentUUID)
		require.Equal(t, actualParent, chat.Messages[6].ParentUUID)
		require.Contains(t, chat.Messages[6].Text, "修订稿")
		require.NotContains(t, chat.Messages[6].Text, "初稿")
	})
	t.Run("从裁剪窗口接回原父节点并从修改历史自动分支", func(t *testing.T) {
		session := uuid.NewString()
		first, body, err := send(session, []map[string]any{user("first private topic")}, false)
		require.NoError(t, err)
		var reply map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &reply))
		var localID, webID string
		require.NoError(t, db.QueryRow(`SELECT c.id::text,c.web_uuid::text FROM claude_web_turns t JOIN claude_web_conversations c ON c.id=t.conversation_id WHERE t.request_id=$1`, first.RequestID).Scan(&localID, &webID))
		chat := upstream.conversations[webID]
		originalTip := chat.Messages[1].UUID
		before, reads := upstream.completionCalls, upstream.treeReads
		clipped := []map[string]any{reply, user("continue from the previous answer")}
		next, _, err := send(session, clipped, true)
		require.NoError(t, err)
		require.Equal(t, originalTip, chat.Messages[2].ParentUUID)
		require.NotContains(t, chat.Messages[2].Text, "OK confirmed")
		require.Equal(t, reads, upstream.treeReads)
		replay, _, err := send(session, clipped, false)
		require.NoError(t, err)
		require.Equal(t, next.RequestID, replay.RequestID)
		require.Equal(t, before+1, upstream.completionCalls)
		edited := []map[string]any{user("edited topic"), assistant("edited answer"), user("continue with the correction")}
		branch, body, err := send(session, edited, false)
		require.NoError(t, err)
		require.Contains(t, body, "OK confirmed")
		require.Equal(t, claudeWebRootParent, chat.Messages[4].ParentUUID)
		require.Contains(t, chat.Messages[4].Text, "edited answer")
		require.NotContains(t, chat.Messages[4].Text, "first private topic")
		require.Equal(t, originalTip, chat.Messages[1].UUID)
		replay, _, err = send(session, edited, true)
		require.NoError(t, err)
		require.Equal(t, branch.RequestID, replay.RequestID)
		edited = append(edited, assistant("OK confirmed"), user("next turn after repair"))
		_, _, err = send(session, edited, true)
		require.NoError(t, err)
		require.Equal(t, chat.Messages[5].UUID, chat.Messages[6].ParentUUID)
		require.Equal(t, before+3, upstream.completionCalls)
		var delivered, distinctEvents int
		require.NoError(t, db.QueryRow(`SELECT count(*),count(DISTINCT request_id) FROM claude_web_turns WHERE conversation_id=$1 AND state='delivered'`, localID).Scan(&delivered, &distinctEvents))
		require.Equal(t, 4, delivered)
		require.Equal(t, delivered, distinctEvents)
		foreign := uuid.NewString()
		_, body, err = send(foreign, []map[string]any{user("another client conversation")}, false)
		require.NoError(t, err)
		var foreignReply map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &foreignReply))
		before = upstream.completionCalls
		_, _, err = send(session, []map[string]any{foreignReply, user("continue")}, false)
		require.ErrorIs(t, err, errClaudeWebHistoryConflict)
		prefixWithForeignReply := []map[string]any{user("first private topic"), reply, user("changed"), foreignReply, user("continue")}
		_, _, err = send(session, prefixWithForeignReply, false)
		require.ErrorIs(t, err, errClaudeWebHistoryConflict)
		tool := map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "name": "Read", "id": "unfinished", "input": map[string]any{}}}}
		_, _, err = send(session, []map[string]any{tool, user("continue with changed history")}, false)
		require.ErrorIs(t, err, errClaudeWebHistoryConflict)
		_, err = db.Exec(`UPDATE claude_web_conversations SET closed_at=NOW() WHERE id=$1`, localID)
		require.NoError(t, err)
		_, _, err = send(session, edited, true)
		require.ErrorIs(t, err, errClaudeWebSessionClosed)
		require.Equal(t, before, upstream.completionCalls)
	})
	t.Run("同一修复请求并发只生成一轮", func(t *testing.T) {
		session := uuid.NewString()
		_, _, err := send(session, []map[string]any{user("concurrency seed")}, false)
		require.NoError(t, err)
		history := []map[string]any{user("edited prefix for concurrent requests"), assistant("client copy"), user("current question")}
		before := upstream.completionCalls
		warmed, release := make(chan struct{}, 1), make(chan struct{})
		ready := make(chan struct{}, 2)
		readyToForward = func() { ready <- struct{}{} }
		upstream.warmupStatus = func() int {
			select {
			case warmed <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-time.After(5 * time.Second):
			}
			return http.StatusOK
		}
		defer func() { readyToForward = nil; upstream.warmupStatus = nil }()
		type outcome struct {
			result *ForwardResult
			err    error
		}
		out := make(chan outcome, 2)
		goSend := func(stream bool) { res, _, err := send(session, history, stream); out <- outcome{res, err} }
		go goSend(true)
		select {
		case <-warmed:
		case <-time.After(5 * time.Second):
			t.Fatal("未进入首个生成请求")
		}
		go goSend(false)
		for range 2 {
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				t.Fatal("并发请求没有进入相同会话")
			}
		}
		close(release)
		a, b := <-out, <-out
		require.NoError(t, a.err)
		require.NoError(t, b.err)
		require.Equal(t, a.result.RequestID, b.result.RequestID)
		require.Equal(t, a.result.Usage, b.result.Usage)
		require.Equal(t, before+1, upstream.completionCalls)
	})
	t.Run("空回复后在原会话继续", func(t *testing.T) {
		session := uuid.NewString()
		upstream.streamBody = func(a, h string) io.ReadCloser {
			return io.NopCloser(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\ndata: {\"type\":\"message_stop\"}\n\n", a, h)))
		}
		defer func() { upstream.streamBody = nil }()
		original := user("学过 Java，现在从哪里开始学 Go？")
		_, _, err := send(session, []map[string]any{original}, true)
		require.Error(t, err)
		before := upstream.completionCalls
		upstream.streamBody = nil
		continued, _, err := send(session, []map[string]any{original, assistant(""), user("请接着讲")}, true)
		require.NoError(t, err)
		replay, _, err := send(session, []map[string]any{original, assistant(""), user("请接着讲")}, false)
		require.NoError(t, err)
		require.Equal(t, continued.RequestID, replay.RequestID)
		require.Equal(t, before+1, upstream.completionCalls)
	})
	t.Run("长历史断流后只读恢复并区分同根附件", func(t *testing.T) {
		session := uuid.NewString()
		long := strings.Repeat("original section ", 850)
		first, _, err := send(session, []map[string]any{user(long)}, false)
		require.NoError(t, err)
		var webID string
		require.NoError(t, db.QueryRow(`SELECT c.web_uuid::text FROM claude_web_turns t JOIN claude_web_conversations c ON c.id=t.conversation_id WHERE t.request_id=$1`, first.RequestID).Scan(&webID))
		chat := upstream.conversations[webID]
		history := []map[string]any{user(long + " edited"), assistant("previous visible answer"), user("continue")}
		before := upstream.completionCalls
		upstream.streamBody = func(a, h string) io.ReadCloser {
			chat.Messages[len(chat.Messages)-1].StopReason = ""
			return io.NopCloser(io.MultiReader(strings.NewReader(fmt.Sprintf("data: {\"type\":\"message_start\",\"message\":{\"uuid\":%q,\"parent_uuid\":%q}}\n\n", a, h)), diagnosticFailedReader{}))
		}
		defer func() { upstream.streamBody = nil }()
		_, _, err = send(session, history, true)
		require.Error(t, err)
		require.Len(t, chat.Messages, 4)
		require.Equal(t, claudeWebRootParent, chat.Messages[2].ParentUUID)
		require.NotEqual(t, chat.Messages[0].Text, chat.Messages[2].Text)
		upstream.streamBody = nil
		otherBranch := []map[string]any{user("unrelated edit"), assistant("old content"), user("try again")}
		oldReply := chat.Messages[3]
		oldReply.StopReason = "end_turn"
		chat.Messages = chat.Messages[:3]
		_, msg, err := send(session, otherBranch, false)
		require.ErrorIs(t, err, errClaudeWebTurnNotVisible)
		require.NotContains(t, msg, "start a new conversation")
		require.Equal(t, before+1, upstream.completionCalls)
		chat.Messages = append(chat.Messages, oldReply)
		fresh, _, err := send(session, otherBranch, false)
		require.NoError(t, err)
		require.Equal(t, before+2, upstream.completionCalls)
		require.Equal(t, claudeWebRootParent, chat.Messages[4].ParentUUID)
		require.NotContains(t, chat.Messages[4].Text, "original section")
		freshReplay, _, err := send(session, otherBranch, true)
		require.NoError(t, err)
		require.Equal(t, fresh.RequestID, freshReplay.RequestID)
		recovered, body, err := send(session, history, false)
		require.NoError(t, err)
		require.Contains(t, body, "OK confirmed")
		replay, _, err := send(session, history, true)
		require.NoError(t, err)
		require.Equal(t, recovered.RequestID, replay.RequestID)
		require.Equal(t, before+2, upstream.completionCalls)
	})
}

func TestClaudeWebDelayedConversationReadIsBounded(t *testing.T) {
	web := &ClaudeWebService{hashKey: []byte("local-fixture")}
	binding := &claudeWebBinding{WebID: uuid.NewString(), Parent: claudeWebRootParent}
	for _, tc := range []struct {
		name                 string
		visibleAt, wantReads int
	}{{"第二次可见", 2, 2}, {"持续不可见", 4, 3}, {"请求取消", 0, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reads := 0
			client := claudeweb.NewClient(ctx, "fixture", "org", func(req *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodGet, req.Method)
				reads++
				conversation := claudeweb.WebConversation{UUID: binding.WebID}
				if tc.visibleAt == 0 {
					cancel()
				} else if reads >= tc.visibleAt {
					conversation.Messages = []claudeweb.WebMessage{{Sender: "human", UUID: "h", ParentUUID: binding.Parent, Text: "one"}, {Sender: "assistant", UUID: "a", ParentUUID: "h", StopReason: "end_turn", Content: []claudeweb.WebContentBlock{{Type: "text", Text: "original", StartTimestamp: "start", StopTimestamp: "end"}}}}
				}
				body, err := json.Marshal(conversation)
				require.NoError(t, err)
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body)))}, nil
			})
			result, err := web.recoverTurn(ctx, client, binding, &claudeWebTurn{PromptHash: web.hash([]byte("one"))}, nil)
			switch tc.visibleAt {
			case 2:
				require.NoError(t, err)
				require.Equal(t, "original", result)
			case 0:
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.ErrorIs(t, err, errClaudeWebTurnNotVisible)
			}
			require.Equal(t, tc.wantReads, reads)
		})
	}
}
