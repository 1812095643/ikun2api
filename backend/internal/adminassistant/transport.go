package adminassistant

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/pkg/httputil"
)

// 私有通道每轮重新连接。只让 Pi 生成协议请求，凭据、目标地址和模型上限由协调器决定。
func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return ErrInput
	}
	return nil
}

type modelMessage struct {
	Role    string      `json:"role"`
	Content string      `json:"content"`
	CallID  string      `json:"tool_call_id,omitempty"`
	Calls   []modelCall `json:"tool_calls,omitempty"`
}

type modelCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type modelPayload struct {
	Model         string         `json:"model"`
	Messages      []modelMessage `json:"messages"`
	Stream        bool           `json:"stream"`
	StreamOptions struct {
		Usage bool `json:"include_usage"`
	} `json:"stream_options"`
	Output   int         `json:"max_completion_tokens"`
	Tools    []modelTool `json:"tools,omitempty"`
	Parallel *bool       `json:"parallel_tool_calls,omitempty"`
}

type modelTool struct {
	Type     string `json:"type"`
	Function Tool   `json:"function"`
}

func sameJSON(a, b any) bool {
	x, e1 := json.Marshal(a)
	y, e2 := json.Marshal(b)
	return e1 == nil && e2 == nil && bytes.Equal(x, y)
}

func verifiedPayload(request roundRequest, first roundResult) ([]byte, error) {
	var payload modelPayload
	if first.Kind != "request" || first.Call != nil || first.Text != "" || request.Token == "" || subtle.ConstantTimeCompare([]byte(request.Token), []byte(first.Token)) != 1 ||
		decodeStrict(first.Body, &payload) != nil || payload.Model != request.Model || !payload.Stream || payload.Output != request.Output ||
		len(payload.Tools) != len(request.Tools) || len(payload.Messages) != len(request.Messages)+1 {
		return nil, ErrWorker
	}
	// 永远不转发 Worker 提供的原始 JSON，避免重复键、大小写变体或多余选项改变上游语义。
	for i, tool := range payload.Tools {
		if tool.Type != "function" || !sameJSON(tool.Function, request.Tools[i]) {
			return nil, ErrWorker
		}
	}
	for i, m := range payload.Messages {
		expected := transcriptLine{Role: "system", Text: request.Prompt}
		if i > 0 {
			expected = request.Messages[i-1]
		}
		if m.Role != expected.Role || m.Content != expected.Text {
			return nil, ErrWorker
		}
		if expected.Call != nil && m.Role == "assistant" {
			if len(m.Calls) != 1 || m.CallID != "" {
				return nil, ErrWorker
			}
			c := m.Calls[0]
			var args map[string]any
			if c.Type != "function" || c.ID != expected.Call.ID || c.Function.Name != expected.Call.Name ||
				json.Unmarshal([]byte(c.Function.Arguments), &args) != nil || !sameJSON(args, expected.Call.Arguments) {
				return nil, ErrWorker
			}
			raw, _ := json.Marshal(expected.Call.Arguments)
			payload.Messages[i].Calls[0].Function.Arguments = string(raw)
		} else if len(m.Calls) > 0 || m.Role == "tool" && (expected.Call == nil || m.CallID != expected.Call.ID) || m.Role != "tool" && m.CallID != "" {
			return nil, ErrWorker
		}
	}
	// 按单次调用核对授权和回执，显式要求模型串行选择工具，避免并行返回时整轮丢失。
	if payload.Parallel != nil {
		return nil, ErrWorker
	}
	if len(payload.Tools) != 0 {
		payload.Parallel = new(bool)
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) > maxRoundBody || request.Output > 0 && len(raw)+request.Output+256 > request.Context {
		return nil, ErrContext
	}
	if len(request.visual) > 0 {
		return request.visual.attach(request, raw)
	}
	return raw, nil
}

// 站内网关仍履行鉴权、分组、路由、限流及计费；不给 Worker 下发上游响应头、错误体或 Key。
type modelPipe struct {
	conn         net.Conn
	header       http.Header
	status       int
	sent, frames int
	err          error
}

func (p *modelPipe) Header() http.Header { return p.header }
func (p *modelPipe) WriteHeader(status int) {
	if p.status == 0 {
		p.status = status
	}
}
func (p *modelPipe) Flush() {}
func (p *modelPipe) writeFrame(frame any) error {
	if p.err != nil {
		return p.err
	}
	if err := p.conn.SetWriteDeadline(time.Now().Add(4 * time.Second)); err != nil {
		return err
	}
	p.err = json.NewEncoder(p.conn).Encode(frame)
	return p.err
}
func (p *modelPipe) Write(data []byte) (int, error) {
	p.WriteHeader(200)
	if p.status != 200 || !strings.HasPrefix(strings.ToLower(p.header.Get("Content-Type")), "text/event-stream") || len(data) > 1<<20-p.sent || p.frames >= 4096 {
		p.err = ErrModel
		return 0, p.err
	}
	n := 0
	for len(data) > 0 {
		part := min(len(data), 16<<10)
		if p.frames >= 4096 {
			p.err = ErrModel
			return n, p.err
		}
		if err := p.writeFrame(struct {
			Data []byte `json:"data"`
		}{data[:part]}); err != nil {
			return n, err
		}
		p.frames++
		p.sent += part
		n += part
		data = data[part:]
	}
	return n, nil
}

func forwardModel(ctx context.Context, gateway http.Handler, conn net.Conn, raw []byte, key string) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrModel
		}
	}()
	if gateway == nil || key == "" {
		return ErrModel
	}
	req, err := http.NewRequestWithContext(context.WithValue(ctx, ctxkey.AdminAssistantModel, true), http.MethodPost, "http://localhost/v1/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return ErrModel
	}
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", "IKUN-Assistant")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	w := &modelPipe{conn: conn, header: make(http.Header)}
	gateway.ServeHTTP(w, req)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if w.err != nil || w.status != 200 || w.sent == 0 {
		return ErrModel
	}
	return w.writeFrame(map[string]bool{"end": true})
}

type modelAccess func(context.Context) (string, error)
type appendDelta func(context.Context, string) error

// 两个槽各仅一条连接、一个受限转发协程。取消时关闭双向通道，等待网关释放后再领取下一项。
func exchange(ctx context.Context, conn net.Conn, gateway http.Handler, request roundRequest, access modelAccess, delta appendDelta) (roundResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer conn.Close()
	releaseConn := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer releaseConn()
	// 单独记账 IPC 缓冲，网关请求仍由站内中间件绑定全站共享预算。
	bufferCtx, release := workerBudget(ctx)
	defer release()
	reserve := 4 * maxRoundBody
	for _, pic := range request.visual {
		if pic == nil {
			return roundResult{}, ErrWorker
		}
		// 原图、内容段和最终网关请求共享现有内存限额；多图也不提高总预算。
		reserve += len(pic.data) + 2*base64.StdEncoding.EncodedLen(len(pic.data)) + 4096
	}
	if err := httputil.ReserveRequestBodyMemory(bufferCtx, int64(reserve)); err != nil {
		return roundResult{}, ErrBusy
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return roundResult{}, ErrWorker
	}
	request.Token = base64.RawURLEncoding.EncodeToString(secret)
	raw, err := json.Marshal(request)
	if err != nil || len(raw) > maxRoundBody || request.Output > 0 && len(raw)+request.Output+256 > request.Context {
		return roundResult{}, ErrContext
	}
	if conn.SetDeadline(time.Now().Add(5*time.Second)) != nil {
		return roundResult{}, ErrWorker
	}
	if _, err = conn.Write(append(raw, '\n')); err != nil {
		return roundResult{}, ErrWorker
	}
	scan := bufio.NewScanner(io.LimitReader(conn, 2*maxRoundBody))
	scan.Buffer(make([]byte, 4096), maxRoundBody)
	var first roundResult
	if !scan.Scan() || decodeStrict(scan.Bytes(), &first) != nil {
		return roundResult{}, ErrWorker
	}
	body, err := verifiedPayload(request, first)
	if err != nil {
		return roundResult{}, err
	}
	key, err := access(ctx)
	if err != nil {
		return roundResult{}, err
	}
	if err = conn.SetReadDeadline(time.Time{}); err != nil {
		return roundResult{}, ErrWorker
	}
	gatewayDone := make(chan error, 1)
	go func() {
		e := forwardModel(ctx, gateway, conn, body, key)
		gatewayDone <- e
		if e != nil {
			_ = conn.Close()
		}
	}()
	result, readErr := readReply(ctx, scan, delta)
	if readErr != nil {
		cancel()
	}
	gatewayErr := <-gatewayDone
	if gatewayErr != nil && !errors.Is(gatewayErr, context.Canceled) {
		return roundResult{}, gatewayErr
	}
	if readErr != nil {
		return roundResult{}, readErr
	}
	if ctx.Err() != nil {
		return roundResult{}, ctx.Err()
	}
	return result, nil
}

func readReply(ctx context.Context, scan *bufio.Scanner, delta appendDelta) (roundResult, error) {
	var text strings.Builder
	for n := 0; n < 1024 && scan.Scan(); n++ {
		var frame roundResult
		if len(scan.Bytes()) > maxResult || decodeStrict(scan.Bytes(), &frame) != nil || frame.Token != "" || frame.Body != nil {
			return roundResult{}, ErrWorker
		}
		switch frame.Kind {
		case "delta":
			if frame.Call != nil || frame.Text == "" || !validText(frame.Text, maxReply-text.Len(), true) {
				return roundResult{}, ErrWorker
			}
			if err := delta(ctx, frame.Text); err != nil {
				return roundResult{}, err
			}
			text.WriteString(frame.Text)
		case "done":
			if frame.Text != "" || frame.Call != nil || strings.TrimSpace(text.String()) == "" {
				return roundResult{}, ErrWorker
			}
			frame.Text = text.String()
			return frame, nil
		case "call":
			if frame.Call == nil || frame.Call.Arguments == nil || frame.Call.ID != "" || frame.Text != "" {
				return roundResult{}, ErrWorker
			}
			return frame, nil
		default:
			return roundResult{}, ErrWorker
		}
	}
	return roundResult{}, ErrWorker
}
