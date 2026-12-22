package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/payload"
	"github.com/stretchr/testify/require"
)

func TestWeComPrivateMessagesRejectGroupAndForeignTenant(t *testing.T) {
	received := []IMEvent{}
	p := &PrivateIM{Channel: domain.Channel{Kind: "wecom_bot", Settings: map[string]string{"app_id": "bot", "tenant_id": "corp"}}, incoming: func(_ context.Context, e IMEvent) error { received = append(received, e); return nil }, slots: make(chan struct{}, 2)}
	p.ready.Store(true)
	send := func(id, chat, corp string) error {
		raw, _ := json.Marshal(map[string]any{"cmd": "aibot_msg_callback", "body": map[string]any{"aibotid": "bot", "chattype": chat, "msgtype": "text", "msgid": id, "create_time": time.Now().Unix(), "from": map[string]string{"userid": "admin", "corpid": corp}, "text": map[string]string{"content": "查看今天流水"}}})
		return p.wecomFrame(context.Background(), raw)
	}
	require.NoError(t, send("group", "group", "corp"))
	require.NoError(t, send("foreign", "single", "other"))
	require.NoError(t, send("private", "single", "corp"))
	require.Len(t, received, 1)
	require.Equal(t, "admin", received[0].Sender)
	require.Equal(t, "admin", received[0].Chat)
	require.Equal(t, "查看今天流水", received[0].Text)
}

func TestDingTalkStreamRejectsGroupAndForeignTenant(t *testing.T) {
	received := []IMEvent{}
	p := &PrivateIM{Channel: domain.Channel{Kind: "dingtalk", Settings: map[string]string{"app_id": "app", "tenant_id": "corp", "robot_code": "robot"}}, incoming: func(_ context.Context, e IMEvent) error { received = append(received, e); return nil }, slots: make(chan struct{}, 2)}
	p.ready.Store(true)
	send := func(id, conv, corp string) *payload.DataFrame {
		body, _ := json.Marshal(map[string]any{"msgtype": "text", "msgId": id, "createAt": time.Now().UnixMilli(), "conversationType": conv, "conversationId": "conversation", "chatbotCorpId": "corp", "senderCorpId": corp, "senderStaffId": "admin", "senderId": "admin", "chatbotUserId": "robot", "robotCode": "robot", "text": map[string]string{"content": "查询今日扣费"}})
		return &payload.DataFrame{Type: "CALLBACK", Headers: payload.DataFrameHeader{"topic": payload.BotMessageCallbackTopic, "messageId": id, "time": fmt.Sprint(time.Now().UnixMilli())}, Data: string(body)}
	}
	for _, f := range []*payload.DataFrame{send("group", "2", "corp"), send("foreign", "1", "other"), send("private", "1", "corp")} {
		ack := p.dingFrame(context.Background(), f.Encode())
		require.NotNil(t, ack)
		require.Equal(t, payload.DataFrameResponseStatusCodeKOK, ack.Code)
	}
	require.Len(t, received, 1)
	require.Equal(t, "admin", received[0].Sender)
	require.Equal(t, "查询今日扣费", received[0].Text)
}
