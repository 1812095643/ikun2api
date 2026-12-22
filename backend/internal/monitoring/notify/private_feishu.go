package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gorilla/websocket"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	im "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	"github.com/larksuite/oapi-sdk-go/v3/ws"
)

// 平台 SDK 的调试信息可能包含请求体或临时连接地址，不进入本站日志。
type imLogger struct{}

func (imLogger) Debug(context.Context, ...any) {}
func (imLogger) Info(context.Context, ...any)  {}
func (imLogger) Warn(context.Context, ...any)  {}
func (imLogger) Error(context.Context, ...any) {}

type feishuBootstrap struct{ client *http.Client }

func (f feishuBootstrap) Do(req *http.Request) (*http.Response, error) {
	if req.URL.String() != "https://open.feishu.cn"+ws.GenEndpointUri {
		return nil, errIM
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, errIM
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var data ws.EndpointResp
	if err != nil || resp.StatusCode != 200 || json.Unmarshal(raw, &data) != nil || data.Code != 0 || data.Data == nil {
		return nil, errIM
	}
	u, err := url.Parse(data.Data.Url)
	if err != nil || u.Scheme != "wss" || u.User != nil || u.Fragment != "" {
		return nil, errIM
	}
	return &http.Response{Body: io.NopCloser(bytes.NewReader(raw)), StatusCode: 200}, nil
}

func (p *PrivateIM) feishu(ctx context.Context, d *websocket.Dialer) error {
	s := p.Channel.Settings
	dispatch := dispatcher.NewEventDispatcher("", "")
	dispatch.Config.Logger = imLogger{}
	dispatch.OnP2MessageReceiveV1(p.feishuMessage)
	if s["im_cards"] == "true" {
		dispatch.OnP2CardActionTrigger(p.feishuAction)
	}
	client := ws.NewClient(s["app_id"], p.secret["app_secret"], ws.WithEventHandler(dispatch), ws.WithDomain("https://open.feishu.cn"),
		ws.WithAutoReconnect(false), ws.WithLogger(imLogger{}), ws.WithHttpClient(feishuBootstrap{p.sender.Client}), ws.WithWebSocketDialer(d),
		ws.WithOnReady(func() { p.ready.Store(true) }), ws.WithOnDisconnected(func() { p.ready.Store(false) }))
	return client.Start(ctx)
}
func imString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (p *PrivateIM) feishuMessage(ctx context.Context, m *im.P2MessageReceiveV1) error {
	s := p.Channel.Settings
	if m == nil || m.EventV2Base == nil || m.EventV2Base.Header == nil || m.EventV2Base.Header.AppID != s["app_id"] || m.EventV2Base.Header.TenantKey != s["tenant_id"] || m.Event == nil {
		return nil
	}
	a, b := m.Event.Sender, m.Event.Message
	if a == nil || b == nil || a.SenderId == nil || imString(a.SenderType) != "user" || imString(a.TenantKey) != s["tenant_id"] || imString(b.ChatType) != "p2p" || imString(b.MessageType) != "text" {
		return nil
	}
	var body struct{ Text string }
	if json.Unmarshal([]byte(imString(b.Content)), &body) != nil {
		return nil
	}
	at, _ := strconv.ParseInt(imString(b.CreateTime), 10, 64)
	return p.receive(ctx, IMEvent{ID: imString(b.MessageId), Created: at, Chat: imString(b.ChatId), Sender: imString(a.SenderId.OpenId), Text: body.Text})
}
func (p *PrivateIM) feishuAction(ctx context.Context, m *callback.CardActionTriggerEvent) (*callback.CardActionTriggerResponse, error) {
	s := p.Channel.Settings
	if m == nil || m.EventV2Base == nil || m.EventV2Base.Header == nil || m.EventV2Base.Header.AppID != s["app_id"] || m.EventV2Base.Header.TenantKey != s["tenant_id"] || m.Event == nil || s["im_cards"] != "true" {
		return nil, errIM
	}
	e := m.Event
	if e.Operator == nil || imString(e.Operator.TenantKey) != s["tenant_id"] || e.Context == nil || e.Action == nil || e.Action.Tag != "button" || len(e.Action.Value) != 1 {
		return nil, errIM
	}
	action, _ := e.Action.Value["action"].(string)
	at, _ := strconv.ParseInt(m.EventV2Base.Header.CreateTime, 10, 64)
	if action == "" || e.Context.OpenMessageID == "" {
		return nil, errIM
	}
	err := p.receive(ctx, IMEvent{ID: m.EventV2Base.Header.EventID, Sender: e.Operator.OpenID, Chat: e.Context.OpenChatID, Action: action, Message: e.Context.OpenMessageID, Created: at})
	return &callback.CardActionTriggerResponse{Toast: &callback.Toast{Type: "info", Content: "以站内任务的最新状态为准，请勿重复提交"}}, err
}
func privateCard(m IMPost) any {
	text := func(value string) any { return map[string]string{"tag": "plain_text", "content": value} }
	elements := []any{map[string]any{"tag": "div", "text": text(m.Body)}}
	actions := []any{}
	if m.Action != "" {
		actions = append(actions, map[string]any{"tag": "button", "type": "primary", "text": text(m.Button), "value": map[string]string{"action": m.Action}})
	}
	if m.URL != "" {
		actions = append(actions, map[string]any{"tag": "button", "text": text("站内查看"), "url": m.URL})
	}
	if len(actions) > 0 {
		elements = append(elements, map[string]any{"tag": "action", "actions": actions})
	}
	return map[string]any{"config": map[string]bool{"enable_forward": false, "update_multi": true, "wide_screen_mode": true}, "header": map[string]any{"title": text(m.Title)}, "elements": elements}
}
