package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	im "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestFeishuGroupMentionAndReply(t *testing.T) {
	ctx := t.Context()
	var lookups, replies, updates atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		if req.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"local","expire":7200}`)
			return
		}
		if req.Header.Get("Authorization") != "Bearer local" {
			t.Error("未使用当前应用的租户凭证")
		}
		switch req.Method + " " + req.URL.RequestURI() {
		case "GET /open-apis/bot/v3/info":
			lookups.Add(1)
			fmt.Fprint(w, `{"code":0,"bot":{"open_id":"ou_bot"}}`)
		case "POST /open-apis/im/v1/messages/om_event/reply":
			replies.Add(1)
			msg := gjson.ParseBytes(raw)
			if msg.Get("uuid").String() != "om_event" || msg.Get("msg_type").String() != "interactive" || msg.Get("receive_id").Exists() {
				t.Error("未按原消息回复或缺少去重标识")
			}
			card := gjson.Parse(msg.Get("content").String())
			if !card.Get("config.update_multi").Bool() || card.Get("config.enable_forward").Bool() || card.Get("elements.#").Int() != 1 {
				t.Error("进度卡片不应有操作按钮或转发能力")
			}
			fmt.Fprint(w, `{"code":0,"data":{"message_id":"om_card"}}`)
		case "PATCH /open-apis/im/v1/messages/om_card":
			updates.Add(1)
			fmt.Fprint(w, `{"code":0}`)
		default:
			t.Errorf("非预期的请求：%s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	channel := domain.Channel{ID: "app", Kind: "feishu_app", Settings: map[string]string{"app_id": "cli_test", "tenant_id": "tenant", "assistant_im": "true"}}
	var received []IMEvent
	p := NewPrivateIM(&Center{Sender: &Sender{Client: &http.Client{Transport: routeTransport{u, http.DefaultTransport}}}}, channel, map[string]string{"app_secret": "local"}, func(_ context.Context, e IMEvent) error {
		received = append(received, e)
		return nil
	})
	defer p.Close()
	p.ready.Store(true)
	send := func(app, tenant, kind, chat, sender, openID, mentionedType, text string) {
		t.Helper()
		content, _ := json.Marshal(map[string]string{"text": text})
		msg := map[string]any{"message_id": "om_event", "message_type": "text", "chat_type": chat, "chat_id": "oc_group", "create_time": fmt.Sprint(time.Now().UnixMilli()), "content": string(content)}
		if openID != "" {
			msg["mentions"] = []any{map[string]any{"key": "@_user_1", "id": map[string]string{"open_id": openID}, "mentioned_type": mentionedType, "tenant_key": "tenant"}}
		}
		raw, err := json.Marshal(map[string]any{"schema": "2.0", "header": map[string]string{"app_id": app, "tenant_key": "tenant"}, "event": map[string]any{"sender": map[string]any{"sender_id": map[string]string{"open_id": sender}, "sender_type": kind, "tenant_key": tenant}, "message": msg}})
		require.NoError(t, err)
		var event im.P2MessageReceiveV1
		require.NoError(t, json.Unmarshal(raw, &event))
		require.NoError(t, p.feishuMessage(ctx, &event))
	}
	const command = "@_user_1 煤胶羊 查今日流水"
	send("other", "tenant", "user", "group", "ou_owner", "ou_bot", "bot", command)
	send("cli_test", "foreign", "user", "group", "ou_owner", "ou_bot", "bot", command)
	send("cli_test", "tenant", "bot", "group", "ou_owner", "ou_bot", "bot", command)
	send("cli_test", "tenant", "user", "group", "ou_owner", "", "", command)
	send("cli_test", "tenant", "user", "p2p", "ou_owner", "", "", "私聊消息")
	require.Equal(t, int32(0), lookups.Load())
	send("cli_test", "tenant", "user", "group", "ou_owner", "ou_other", "bot", command)
	send("cli_test", "tenant", "user", "group", "ou_bot", "ou_bot", "bot", command)
	send("cli_test", "tenant", "user", "group", "ou_owner", "ou_bot", "user", command)
	send("cli_test", "tenant", "user", "group", "ou_owner", "ou_bot", "bot", "@_user_10 查流水")
	send("cli_test", "tenant", "user", "group", "ou_owner", "ou_bot", "bot", "@ikunai 助理 查流水")
	send("cli_test", "tenant", "user", "group", "ou_owner", "ou_bot", "bot", command)
	require.Equal(t, int32(1), lookups.Load())
	require.Len(t, received, 2)
	require.False(t, received[0].Group)
	require.True(t, received[1].Group)
	require.Equal(t, "煤胶羊 查今日流水", received[1].Text)
	require.Equal(t, "ou_owner", received[1].Sender)
	post := IMPost{Title: "煤胶羊", Body: "正在处理", ReplyTo: received[1].ID}
	res, err := p.ReplyGroup(ctx, post)
	require.NoError(t, err)
	require.Equal(t, "om_card", res.MessageID)
	post.Previous = res.MessageID
	post.Body = "已完成"
	res, err = p.ReplyGroup(ctx, post)
	require.NoError(t, err)
	require.Equal(t, "om_card", res.MessageID)
	_, err = p.SendPrivate(ctx, "ou_owner", post)
	require.Error(t, err)
	for _, bad := range []IMPost{{ReplyTo: "om_bad/path"}, {ReplyTo: "om_event", Action: "approve"}, {ReplyTo: "om_event", URL: "https://example.com"}, {ReplyTo: "om_event", Previous: "oc_group"}} {
		_, err = p.ReplyGroup(ctx, bad)
		require.Error(t, err)
	}
	require.Equal(t, int32(1), replies.Load())
	require.Equal(t, int32(1), updates.Load())
}
