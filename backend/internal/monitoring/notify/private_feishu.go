package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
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
	if !p.Ready() || m == nil || m.EventV2Base == nil || m.EventV2Base.Header == nil || m.EventV2Base.Header.AppID != s["app_id"] || m.EventV2Base.Header.TenantKey != s["tenant_id"] || m.Event == nil {
		return nil
	}
	a, b := m.Event.Sender, m.Event.Message
	if a == nil || b == nil || a.SenderId == nil || imString(a.SenderType) != "user" || imString(a.TenantKey) != s["tenant_id"] || imString(b.MessageType) != "text" {
		return nil
	}
	var body struct{ Text string }
	if json.Unmarshal([]byte(imString(b.Content)), &body) != nil {
		return nil
	}
	at, _ := strconv.ParseInt(imString(b.CreateTime), 10, 64)
	ev := IMEvent{ID: imString(b.MessageId), Created: at, Chat: imString(b.ChatId), Sender: imString(a.SenderId.OpenId), Text: body.Text}
	switch imString(b.ChatType) {
	case "p2p":
	case "group":
		if len(b.Mentions) == 0 || !feishuMessageID.MatchString(ev.ID) || !strings.HasPrefix(ev.Chat, "oc_") || !strings.HasPrefix(ev.Sender, "ou_") || len(ev.Text) > 4096 {
			return nil
		}
		bot := p.feishuBotID(ctx)
		if bot == "" {
			// 暂时无法确认机器人身份时让长连接重试，不把首条任务当作已处理。
			return errIM
		}
		if bot == ev.Sender {
			return nil
		}
		ev.Group = true
		ev.Text = feishuGroupCommand(b, bot, s["tenant_id"], body.Text)
		if ev.Text == "" {
			return nil
		}
	default:
		return nil
	}
	return p.receive(ctx, ev)
}

var (
	feishuMessageID = regexp.MustCompile(`^om_[A-Za-z0-9_-]{1,128}$`)
	feishuMention   = regexp.MustCompile(`@_user_[0-9]+`)
)

// 仅信任飞书实际标记为本应用的提及，不按机器人显示名称或普通 @ 文本派发。
func feishuGroupCommand(b *im.EventMessage, bot, tenant, text string) string {
	keys := map[string]bool{}
	for _, mention := range b.Mentions {
		if mention == nil || mention.Id == nil || imString(mention.Id.OpenId) != bot ||
			(mention.TenantKey != nil && imString(mention.TenantKey) != "" && imString(mention.TenantKey) != tenant) ||
			(mention.MentionedType != nil && imString(mention.MentionedType) != "" && imString(mention.MentionedType) != "bot") {
			continue
		}
		key := imString(mention.Key)
		if key != "" && feishuMention.FindString(key) == key {
			keys[key] = true
		}
	}
	hit := false
	body := feishuMention.ReplaceAllStringFunc(text, func(token string) string {
		if keys[token] {
			hit = true
			return " "
		}
		return token
	})
	if !hit {
		return ""
	}
	return strings.TrimSpace(body)
}

// 首次收到群提及时查询本应用的 open_id；查询异常只暂停群消息，不影响私聊配对。
func (p *PrivateIM) feishuBotID(ctx context.Context) string {
	p.botMu.Lock()
	defer p.botMu.Unlock()
	if p.botID != "" || time.Now().Before(p.botRetry) {
		return p.botID
	}
	p.botRetry = time.Now().Add(10 * time.Second)
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	token, err := p.sender.accessToken(ctx, p.Channel, p.credentials())
	if err != nil {
		return ""
	}
	resp, err := p.sender.call(ctx, http.MethodGet, "https://open.feishu.cn/open-apis/bot/v3/info", map[string]string{"Authorization": "Bearer " + token}, nil, "feishu_app", false)
	if id := resp.Get("bot.open_id").String(); err == nil && strings.HasPrefix(id, "ou_") {
		p.botID = id
	}
	return p.botID
}

// ReplyGroup 只回复经过校验的原群消息；后续更新同一张卡片，不携带私聊审批、跳转或绑定凭据。
func (p *PrivateIM) ReplyGroup(ctx context.Context, m IMPost) (Result, error) {
	if p.Channel.Kind != "feishu_app" || !feishuMessageID.MatchString(m.ReplyTo) ||
		m.Previous != "" && !feishuMessageID.MatchString(m.Previous) ||
		m.Action != "" || m.Button != "" || m.URL != "" {
		return Result{}, &Failure{Class: "target", Permanent: true}
	}
	if !p.Ready() {
		return Result{}, &Failure{Class: "network"}
	}
	msg := Message{privateCard: privateCard(m), replyTo: m.ReplyTo}
	res, err := p.sender.Send(ctx, p.Channel, p.credentials(), domain.Target{}, msg, m.Previous)
	if err == nil && !feishuMessageID.MatchString(res.MessageID) {
		return Result{}, &Failure{Class: "uncertain", Uncertain: true}
	}
	return res, err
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
	header := map[string]any{"title": text(m.Title)}
	body := map[string]any{"tag": "div", "text": text(m.Body)}
	if m.Stage != "" {
		color := "blue"
		switch m.Stage {
		case "completed":
			color = "green"
		case "waiting_input", "waiting_approval", "paused_auth", "review_required":
			color = "orange"
		case "stopped":
			color = "grey"
		case "failed":
			color = "red"
		}
		header["template"] = color
		// 确认卡必须原样展示核对快照，不能把正文解释成富文本。
		if m.Action == "" && m.Stage != "waiting_input" {
			body = map[string]any{"tag": "markdown", "content": privateBody(m)}
		}
	}
	elements := []any{body}
	if len(m.Process) > 0 {
		panelHeader := func(title any) any {
			return map[string]any{"title": title, "icon": map[string]string{"tag": "standard_icon", "token": "down-small-ccm_outlined", "size": "16px 16px"}}
		}
		steps := make([]any, 0, len(m.Process))
		for i, step := range m.Process {
			title := text(fmt.Sprintf("%d. %s", i+1, step.Title))
			if step.Detail == "" {
				steps = append(steps, map[string]any{"tag": "div", "text": title})
				continue
			}
			steps = append(steps, map[string]any{
				"tag": "collapsible_panel", "expanded": false, "header": panelHeader(title),
				"elements": []any{map[string]any{"tag": "div", "text": text(step.Detail)}},
			})
		}
		elements = append(elements, map[string]any{
			"tag": "collapsible_panel", "expanded": m.Stage == "processing",
			"header": panelHeader(text("处理过程")), "elements": steps,
		})
	}
	if m.Hint != "" {
		elements = append(elements, map[string]any{"tag": "note", "elements": []any{text(m.Hint)}})
	}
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
	return map[string]any{"config": map[string]bool{"enable_forward": false, "update_multi": true, "wide_screen_mode": true}, "header": header, "elements": elements}
}
