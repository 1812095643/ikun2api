package notify

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/tidwall/gjson"
)

// IMEvent 只由已认证的企业应用长连接构造，不接受任何网页或群 Webhook 请求。
type IMEvent struct {
	ID, Sender, Chat, Text, Action, Message string
	Created                                 int64
	Group                                   bool
}
type IMPost struct {
	Title, Body, URL, Action, Button, Previous string
	ReplyTo                                    string
	Stage, Hint                                string
	Process                                    []IMStep
}

type IMStep struct {
	Title, Detail string
}
type PrivateIM struct {
	Channel  domain.Channel
	secret   map[string]string
	sender   *Sender
	incoming func(context.Context, IMEvent) error
	ready    atomic.Bool
	received atomic.Int64
	botMu    sync.Mutex
	botID    string
	botRetry time.Time
	slots    chan struct{}
	mu       sync.Mutex
	socket   *websocket.Conn
	pending  map[string]chan int64
}

func NewPrivateIM(center *Center, c domain.Channel, secrets map[string]string, receive func(context.Context, IMEvent) error) *PrivateIM {
	// 私聊单独使用令牌缓存，避免平台取令牌时占用运维发送锁。
	copySecrets := map[string]string{}
	for key, value := range secrets {
		copySecrets[key] = value
	}
	clear(secrets)
	return &PrivateIM{Channel: c, secret: copySecrets, sender: &Sender{Client: center.Sender.Client}, incoming: receive, slots: make(chan struct{}, 2), pending: map[string]chan int64{}}
}
func (p *PrivateIM) Close() {
	p.ready.Store(false)
	p.mu.Lock()
	clear(p.secret)
	if p.socket != nil {
		_ = p.socket.Close()
	}
	p.mu.Unlock()
}

// 发送与长连接退出可能并发；不在网络调用期间持锁，也不让退出清理与读取同一张表竞争。
func (p *PrivateIM) credentials() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.secret)
}

func (p *PrivateIM) Ready() bool     { return p.ready.Load() }
func (p *PrivateIM) Received() int64 { return p.received.Load() }

var errIM = errors.New("请核对应用凭据、租户和长连接权限")

func (p *PrivateIM) receive(ctx context.Context, e IMEvent) error {
	if !p.Ready() || e.ID == "" || len(e.ID) > 256 || e.Chat == "" || len(e.Chat) > 256 || e.Sender == "" || len(e.Sender) > 256 ||
		strings.ContainsAny(e.Sender, " ;/\r\n\x00") || len(e.Text) > 4096 || len(e.Action) > 64 || len(e.Message) > 256 ||
		(e.Action == "") == (e.Text == "") {
		return nil
	}
	if e.Created > 0 && e.Created < 1e11 {
		e.Created *= 1000
	}
	now := time.Now().UnixMilli()
	if e.Created < now-300000 || e.Created > now+60000 {
		return nil
	}
	p.received.Store(now)
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		return errIM
	}
	child, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer stop()
	return p.incoming(child, e)
}

func (p *PrivateIM) dialer() (*websocket.Dialer, error) {
	t, ok := p.sender.Client.Transport.(*http.Transport)
	if !ok || t.DialContext == nil || t.Proxy != nil || p.sender.Client.CheckRedirect == nil {
		return nil, errIM
	}
	suffix := map[string]string{"dingtalk": ".dingtalk.com", "feishu_app": ".feishu.cn", "wecom_bot": ".work.weixin.qq.com"}[p.Channel.Kind]
	return &websocket.Dialer{HandshakeTimeout: 10 * time.Second, NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil || suffix == "" || !strings.HasSuffix(strings.ToLower(host), suffix) || port != "443" {
			return nil, errIM
		}
		// 复用通知服务的解析后地址校验，不读取系统代理、消息内 URL 或重定向。
		return t.DialContext(ctx, network, addr)
	}}, nil
}

func (p *PrivateIM) Connect(ctx context.Context) error {
	if !p.Channel.AssistantIM() || p.Channel.Validate() != nil || p.secret["app_secret"] == "" {
		return errIM
	}
	dialer, err := p.dialer()
	if err != nil {
		return err
	}
	defer p.ready.Store(false)
	if p.Channel.Kind == "feishu_app" {
		return p.feishu(ctx, dialer)
	}
	endpoint := "wss://openws.work.weixin.qq.com"
	ding := p.Channel.Kind == "dingtalk"
	if ding {
		endpoint, err = p.dingEndpoint(ctx)
		if err != nil {
			return errIM
		}
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "wss" || u.User != nil || u.Fragment != "" {
		return errIM
	}
	conn, resp, err := dialer.DialContext(ctx, endpoint, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return errIM
	}
	defer conn.Close()
	conn.SetReadLimit(64 << 10)
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(child, func() { _ = conn.Close() })
	defer stop()
	p.mu.Lock()
	p.socket = conn
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.socket = nil; p.mu.Unlock() }()
	if !ding {
		id := "aibot_subscribe_" + uuid.NewString()
		if p.wecomWrite("aibot_subscribe", id, map[string]string{"bot_id": p.Channel.Settings["app_id"], "secret": p.secret["app_secret"]}) != nil {
			return errIM
		}
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, body, e := conn.ReadMessage()
		a := gjson.ParseBytes(body)
		if e != nil || a.Get("headers.req_id").String() != id || a.Get("errcode").Type != gjson.Number || a.Get("errcode").Int() != 0 {
			return errIM
		}
	}
	p.ready.Store(true)
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(80 * time.Second)) })
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-ticker.C:
				var e error
				if ding {
					e = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(4*time.Second))
				} else {
					e = p.wecomWrite("ping", "ping_"+uuid.NewString(), nil)
				}
				if e != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(80 * time.Second))
		kind, data, e := conn.ReadMessage()
		if e != nil || kind != websocket.TextMessage || !json.Valid(data) {
			return errIM
		}
		if ding {
			ack := p.dingFrame(child, data)
			if ack == nil {
				return errIM
			}
			_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if conn.WriteJSON(ack) != nil {
				return errIM
			}
		} else if p.wecomFrame(child, data) != nil {
			return errIM
		}
	}
}

func (p *PrivateIM) wecomFrame(ctx context.Context, data []byte) error {
	f := gjson.ParseBytes(data)
	switch f.Get("cmd").String() {
	case "aibot_msg_callback":
		b := f.Get("body")
		if b.Get("aibotid").String() != p.Channel.Settings["app_id"] || b.Get("chattype").String() != "single" || b.Get("msgtype").String() != "text" || b.Get("chatid").String() != "" || b.Get("quote").Exists() {
			return nil
		}
		// 企业内部专用机器人不回传企业号，由认证的 Bot ID 隔离；拒绝不同企业的发送者。
		if org := b.Get("from.corpid").String(); org != "" && org != p.Channel.Settings["tenant_id"] {
			return nil
		}
		uid := b.Get("from.userid").String()
		if uid == p.Channel.Settings["app_id"] {
			return nil
		}
		return p.receive(ctx, IMEvent{ID: b.Get("msgid").String(), Sender: uid, Chat: uid, Text: b.Get("text.content").String(), Created: b.Get("create_time").Int()})
	case "aibot_event_callback":
		if f.Get("body.event.eventtype").String() == "disconnected_event" {
			return errIM
		}
	case "":
		id := f.Get("headers.req_id").String()
		p.mu.Lock()
		ch := p.pending[id]
		p.mu.Unlock()
		if ch != nil && f.Get("errcode").Type == gjson.Number {
			select {
			case ch <- f.Get("errcode").Int():
			default:
			}
		}
	}
	return nil
}
func (p *PrivateIM) wecomWrite(cmd, id string, body any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.socket == nil {
		return errIM
	}
	f := map[string]any{"cmd": cmd, "headers": map[string]string{"req_id": id}}
	if body != nil {
		f["body"] = body
	}
	_ = p.socket.SetWriteDeadline(time.Now().Add(4 * time.Second))
	return p.socket.WriteJSON(f)
}

func (p *PrivateIM) sendWecom(ctx context.Context, uid string, m IMPost) (Result, error) {
	id := "aibot_send_msg_" + uuid.NewString()
	ch := make(chan int64, 1)
	p.mu.Lock()
	p.pending[id] = ch
	p.mu.Unlock()
	defer func() { p.mu.Lock(); delete(p.pending, id); p.mu.Unlock() }()
	content := privateMarkdown(m)
	if p.wecomWrite("aibot_send_msg", id, map[string]any{"chatid": uid, "msgtype": "markdown", "markdown": map[string]string{"content": content}}) != nil {
		return Result{}, &Failure{Class: "uncertain", Uncertain: true}
	}
	select {
	case <-ctx.Done():
		return Result{}, &Failure{Class: "uncertain", Uncertain: true}
	case code := <-ch:
		if code == 0 {
			return Result{id}, nil
		}
		if code == 45009 {
			return Result{}, &Failure{Class: "rate_limit"}
		}
		return Result{}, &Failure{Class: "permission", Permanent: true}
	}
}

func (p *PrivateIM) SendPrivate(ctx context.Context, uid string, m IMPost) (Result, error) {
	if m.ReplyTo != "" {
		return Result{}, &Failure{Class: "target", Permanent: true}
	}
	if !p.Ready() || uid == "" {
		return Result{}, &Failure{Class: "network"}
	}
	if m.Action != "" && p.Channel.Settings["im_cards"] != "true" {
		return Result{}, &Failure{Class: "permission", Permanent: true}
	}
	if p.Channel.Kind == "wecom_bot" {
		return p.sendWecom(ctx, uid, m)
	}
	if p.Channel.Kind == "dingtalk" && m.Action != "" {
		return p.dingCard(ctx, uid, m)
	}
	target := domain.Target{Address: uid, Settings: map[string]string{"type": "user"}}
	msg := Message{Title: m.Title, Text: m.Body, DetailURL: m.URL}
	if p.Channel.Kind == "feishu_app" {
		target.Settings["type"] = "open_id"
		msg.privateCard = privateCard(m)
	} else if p.Channel.Kind == "dingtalk" && m.Stage != "" {
		msg.privateMarkdown = privateMarkdown(m)
	}
	res, e := p.sender.Send(ctx, p.Channel, p.credentials(), target, msg, m.Previous)
	if e == nil && res.MessageID == "" {
		return res, &Failure{Class: "uncertain", Uncertain: true}
	}
	return res, e
}
