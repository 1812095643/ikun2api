package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tidwall/gjson"
)

// 去重与并发占位必须一起完成。仅在 Redis 中保存随机关联号，不写入请求和回答。
var webChatClaim = redis.NewScript(`
local prior=redis.call('GET',KEYS[1])
if prior then return prior end
if redis.call('EXISTS',KEYS[2])==1 then return 'BUSY' end
local count=redis.call('INCR',KEYS[3])
if count==1 then redis.call('EXPIRE',KEYS[3],60) end
if count>30 then return 'RATE' end
redis.call('SET',KEYS[1],ARGV[1],'EX',86400)
redis.call('SET',KEYS[2],ARGV[1],'EX',120)
redis.call('SET',KEYS[4],'pending','EX',86400)
return 'OK'`)
var webChatRenew = redis.NewScript(`if redis.call('GET',KEYS[1])==ARGV[1] then return redis.call('EXPIRE',KEYS[1],120) end return 0`)
var webChatRelease = redis.NewScript(`if redis.call('GET',KEYS[1])==ARGV[1] then return redis.call('DEL',KEYS[1]) end return 0`)

func (w *WebChatHandler) lease(ctx context.Context, uid int64, attempt, id string) (context.Context, func(), string) {
	prefix := fmt.Sprintf("chat:{%d}:", uid)
	keys := []string{prefix + "attempt:" + attempt, prefix + "busy", prefix + "rate", prefix + "receipt:" + id}
	status, err := webChatClaim.Run(ctx, w.redis, keys, id).Text()
	if err != nil {
		return ctx, nil, "UNAVAILABLE"
	}
	if status != "OK" {
		return ctx, nil, status
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(35 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if n, e := webChatRenew.Run(ctx, w.redis, keys[1:2], id).Int(); e != nil || n != 1 {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, func() {
		cancel()
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		webChatRelease.Run(cleanup, w.redis, keys[1:2], id)
	}, status
}

func chatReject(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code})
}

// WebChat 只接受本站已认证的网页请求，并在进入网关之前替换所有可影响调度的输入。
func (w *WebChatHandler) Stream(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		chatReject(c, 401, "AUTH_REQUIRED")
		return
	}
	policy := w.requireEnabled(c)
	if policy == nil {
		return
	}
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || origin == nil || origin.Host == "" || !strings.EqualFold(origin.Host, c.Request.Host) ||
		(c.Request.TLS != nil && origin.Scheme != "https") || (origin.Scheme != "https" && origin.Scheme != "http") ||
		c.GetHeader("X-User-UI-Request") != "1" || c.ContentType() != "application/json" || c.Request.URL.RawQuery != "" {
		chatReject(c, 403, "ORIGIN")
		return
	}
	if w.redis == nil {
		chatReject(c, 503, "UNAVAILABLE")
		return
	}
	if c.Request.ContentLength > w.maxBody {
		chatReject(c, 413, "TOO_LARGE")
		return
	}
	in, err := readChatInput(http.MaxBytesReader(c.Writer, c.Request.Body, w.maxBody))
	if err != nil {
		chatReject(c, 400, "INPUT")
		return
	}
	ctx := c.Request.Context()
	offer, status := w.resolve(ctx, subject.UserID, in, policy)
	if status != 0 {
		chatReject(c, status, "OFFER")
		return
	}
	data, err := in.gatewayBody(offer)
	if err != nil {
		chatReject(c, 400, "INPUT")
		return
	}
	if int64(len(data)) > w.maxBody {
		chatReject(c, 413, "TOO_LARGE")
		return
	}
	uid := uuid.NewString()
	rid := "client:" + uid
	ctx, finish, state := w.lease(ctx, subject.UserID, in.Attempt, rid)
	if finish == nil {
		if strings.HasPrefix(state, "client:") {
			c.Header("X-Chat-Request-ID", state)
			chatReject(c, 409, "DUPLICATE")
			return
		}
		if state == "UNAVAILABLE" {
			chatReject(c, 503, state)
			return
		}
		chatReject(c, 429, state)
		return
	}
	defer finish()
	key, err := w.h.ModelPlaza.apiKeyService.WebChatKey(ctx, subject.UserID, offer.Group.ID, offer.Model.Name, offer.Funding)
	if err != nil || key.Group.Platform != offer.Group.Platform {
		chatReject(c, 403, "OFFER")
		return
	}
	ctx = context.WithValue(ctx, ctxkey.ClientRequestID, uid)
	ctx = context.WithValue(ctx, ctxkey.UserID, subject.UserID)
	ctx = context.WithValue(ctx, ctxkey.Group, key.Group)
	ctx = service.WithDownstreamPricing(ctx, key.User.IsDownstream)
	ctx = service.WithOpenAIRequestServiceTier(ctx, key, nil)
	ctx = service.WithHeaderOverrideRequestScope(ctx, key.UserID, key.ID, key.GroupID)
	c.Set(string(middleware.ContextKeyAPIKey), key)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: key.User.Concurrency})
	// 排队或切换上游后重新检查，禁止在中途放宽分组、模型或隐私条件。
	in.Messages = nil
	c.Set(webChatCheckKey, func(ctx context.Context) bool {
		live, err := w.settings.GetWebChatSettings(ctx)
		if err != nil || !live.Allows(offer.Group.ID) {
			return false
		}
		_, status := w.resolve(ctx, key.UserID, in, live)
		return status == 0 && ctx.Err() == nil
	})
	original := c.Request
	r := original.Clone(ctx)
	r.URL = &url.URL{Path: "/v1/chat/completions"}
	r.RequestURI = r.URL.Path
	r.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"text/event-stream"}, "User-Agent": {"IKUN Web Chat"}}
	r.ContentLength = int64(len(data))
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.GetBody = nil
	r.TransferEncoding = nil
	r.Trailer = nil
	c.Request = r
	originalWriter := c.Writer
	writer := &chatWriter{ResponseWriter: originalWriter, header: make(http.Header), id: rid, model: offer.Model.Name, platform: offer.Group.Platform, code: 200}
	c.Writer = writer
	defer func() { c.Writer = originalWriter; c.Request = original }()
	c.Next()
	writer.end()
}

const webChatCheckKey = "webChat.recheck"

func webChatCanForward(c *gin.Context, key *service.APIKey, account *service.Account, release func()) bool {
	if !key.IsWebChat() {
		return true
	}
	v, _ := c.Get(webChatCheckKey)
	check, ok := v.(func(context.Context) bool)
	if ok && account != nil && !account.IsClaudeWeb() && !account.IsCodexCLIOnlyEnabled() && account.Platform == key.Group.Platform && check(c.Request.Context()) {
		return true
	}
	if release != nil {
		release()
	}
	chatReject(c, http.StatusConflict, "OFFER")
	return false
}

// 网页独立帧白名单，只取可展示的文本，不透传签名、加密数据、工具或上游错误。
type chatWriter struct {
	gin.ResponseWriter
	header                    http.Header
	id, model, platform       string
	code, size                int
	buffer                    []byte
	started, terminal, failed bool
	reason                    string
}

func (w *chatWriter) Header() http.Header  { return w.header }
func (w *chatWriter) WriteHeader(code int) { w.code = code }
func (w *chatWriter) WriteHeaderNow()      {}
func (w *chatWriter) Status() int          { return w.code }
func (w *chatWriter) Size() int {
	if w.size == 0 {
		return -1
	}
	return w.size
}
func (w *chatWriter) Written() bool                     { return w.size > 0 }
func (w *chatWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *chatWriter) Flush() {
	if w.started {
		w.ResponseWriter.Flush()
	}
}
func (w *chatWriter) event(name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w.ResponseWriter, "event: %s\ndata: %s\n\n", name, raw)
	w.ResponseWriter.Flush()
	return err
}
func (w *chatWriter) start() error {
	if w.started {
		return nil
	}
	w.started = true
	h := w.ResponseWriter.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("X-Accel-Buffering", "no")
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Chat-Request-ID", w.id)
	return w.event("meta", gin.H{"request_id": w.id, "model": w.model})
}

// 仅供网页对话使用。各协议在进入这里前已转为 Chat Completions，别名只取其一。
func (w *chatWriter) summary(delta gjson.Result) string {
	if text := delta.Get("reasoning_summary"); text.Type == gjson.String && text.Str != "" {
		return text.Str
	}
	switch w.platform {
	case service.PlatformDeepseek, service.PlatformMiniMax, service.PlatformAnthropic, service.PlatformGemini, service.PlatformOpenAI:
		for _, field := range []string{"reasoning_content", "reasoning", "thinking"} {
			if text := delta.Get(field); text.Type == gjson.String && text.Str != "" {
				return text.Str
			}
		}
	}
	return ""
}

func (w *chatWriter) Write(p []byte) (int, error) {
	w.size += len(p)
	if w.code >= 400 || w.terminal || w.failed {
		return len(p), nil
	}
	w.buffer = append(w.buffer, p...)
	for {
		index := bytes.IndexByte(w.buffer, '\n')
		if index < 0 {
			if len(w.buffer) > 4<<20 {
				w.failed = true
				w.buffer = nil
			}
			break
		}
		line := bytes.TrimSpace(w.buffer[:index])
		w.buffer = w.buffer[index+1:]
		if bytes.HasPrefix(line, []byte("event: error")) {
			w.failed = true
			break
		}
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(line[5:])
		if len(payload) == 0 {
			continue
		}
		if err := w.start(); err != nil {
			return 0, err
		}
		if bytes.Equal(payload, []byte("[DONE]")) {
			w.terminal = true
			break
		}
		if !gjson.ValidBytes(payload) {
			w.failed = true
			break
		}
		frame := gjson.ParseBytes(payload)
		if frame.Get("error").Exists() || frame.Get("type").String() == "error" {
			w.failed = true
			break
		}
		delta := frame.Get("choices.0.delta")
		if summary := w.summary(delta); summary != "" {
			if err := w.event("thinking", gin.H{"text": summary}); err != nil {
				return 0, err
			}
		}
		if text := delta.Get("content"); text.Type == gjson.String && text.Str != "" {
			if err := w.event("delta", gin.H{"text": text.Str}); err != nil {
				return 0, err
			}
		}
		if reason := frame.Get("choices.0.finish_reason").String(); reason != "" {
			w.reason = reason
		}
		if usage := frame.Get("usage"); usage.IsObject() {
			if err := w.event("usage", gin.H{"input_tokens": usage.Get("prompt_tokens").Int(), "output_tokens": usage.Get("completion_tokens").Int()}); err != nil {
				return 0, err
			}
		}
	}
	return len(p), nil
}
func (w *chatWriter) end() {
	if len(w.buffer) > 0 {
		_, _ = w.Write([]byte("\n"))
	}
	if !w.started && w.code >= 400 {
		w.ResponseWriter.Header().Set("Content-Type", "application/json")
		w.ResponseWriter.Header().Set("X-Chat-Request-ID", w.id)
		w.ResponseWriter.WriteHeader(w.code)
		_, _ = w.ResponseWriter.WriteString(`{"code":"GATEWAY"}`)
		return
	}
	if w.start() != nil {
		return
	}
	if w.failed || !w.terminal || w.code >= 400 || (w.reason != "stop" && w.reason != "length" && w.reason != "") {
		_ = w.event("error", gin.H{"code": "INTERRUPTED"})
		return
	}
	_ = w.event("done", gin.H{"reason": w.reason})
}
