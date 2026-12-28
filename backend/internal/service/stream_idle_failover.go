package service

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 仅在首个输出、工具和用量出现前重试，最终切换由请求处理层决定。
func streamIdleFailover() *UpstreamFailoverError {
	return &UpstreamFailoverError{
		StatusCode:   http.StatusGatewayTimeout,
		ResponseBody: []byte(`{"type":"error","error":{"type":"stream_timeout","message":"Upstream stream data interval timeout"}}`),
	}
}

func streamClientConnected(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() == nil
}

func writeStreamHeartbeat(c *gin.Context, text string) error {
	n, err := io.WriteString(c.Writer, text)
	if err == nil {
		recordOpenAIStreamKeepaliveBytes(c, n)
	}
	return err
}

// 只将明确的心跳视为空闲，不信任仅事件名称为 ping 的业务数据。
func streamHeartbeatLine(line string) bool {
	if line == "" || line[0] == ':' {
		return true
	}
	switch line {
	case "event: ping", "event:ping", "event: keepalive", "event:keepalive":
		return true
	}
	if !strings.HasPrefix(line, "data:") {
		return false
	}
	return streamHeartbeatPayload(strings.TrimSpace(line[len("data:"):]))
}

func streamHeartbeatPayload(data string) bool {
	switch data {
	case `{"type":"ping"}`, `{"type": "ping"}`, `{"type":"keepalive"}`, `{"type": "keepalive"}`:
		return true
	}
	return false
}

func streamHeartbeatOnly(lines []string) bool {
	for _, line := range lines {
		if !streamHeartbeatLine(line) {
			return false
		}
	}
	return true
}

var errStreamReadIdle = errors.New("stream data interval timeout")

// 只在读取上游时计时，排除下游背压耗时，心跳不能延长空闲期限。
type streamIdleReader struct {
	body      io.ReadCloser
	interval  time.Duration
	remaining time.Duration
	timer     *time.Timer
	closed    chan struct{}
}

func (r *streamIdleReader) Read(p []byte) (int, error) {
	if r.timer == nil {
		r.remaining = r.interval
		r.closed = make(chan struct{})
		r.timer = time.AfterFunc(r.remaining, func() {
			_ = r.body.Close()
			close(r.closed)
		})
	} else {
		r.timer.Reset(r.remaining)
	}
	start := time.Now()
	n, err := r.body.Read(p)
	if !r.timer.Stop() {
		<-r.closed
		return n, errStreamReadIdle
	}
	r.remaining -= time.Since(start)
	if r.remaining <= 0 && err == nil {
		_ = r.body.Close()
		return n, errStreamReadIdle
	}
	return n, err
}

func (r *streamIdleReader) observe(line string) {
	if r != nil && !streamHeartbeatLine(line) {
		r.remaining = r.interval
	}
}

func streamReaderWithIdleTimeout(body io.ReadCloser, interval time.Duration) (io.Reader, *streamIdleReader) {
	if interval <= 0 {
		return body, nil
	}
	r := &streamIdleReader{body: body, interval: interval}
	return r, r
}
