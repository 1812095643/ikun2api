package routes

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeid"
	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/MACOS-DO/sub4api/internal/pkg/requestmodel"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// 仅在客户端边界替换标识，网关内部计费、诊断和账号冷却仍使用原始标识。
func claudeIDPrivacy(cfg *config.Config) gin.HandlerFunc {
	codec := claudeid.New(cfg.JWT.Secret)
	limit := cfg.Gateway.MaxLineSize
	if limit <= 0 {
		limit = 500 * 1024 * 1024
	}
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		messages := strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/messages/count_tokens")
		bridge := getGroupPlatform(c) == service.PlatformAnthropic && (strings.HasSuffix(path, "/chat/completions") || strings.HasSuffix(path, "/responses"))
		if c.Request.Method != http.MethodPost || (!messages && !bridge) {
			c.Next()
			return
		}
		key, ok := middleware.GetAPIKeyFromContext(c)
		if !ok {
			c.Next()
			return
		}
		projection := codec.ForOwner(key.ID)
		original := c.Writer
		w := &claudeIDWriter{ResponseWriter: original, projection: projection, limit: limit}
		c.Writer = w
		defer func() { w.finish(); c.Writer = original }()
		body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			status := http.StatusBadRequest
			var max *http.MaxBytesError
			if errors.As(err, &max) {
				status = http.StatusRequestEntityTooLarge
			}
			c.AbortWithStatusJSON(status, gin.H{"type": "error", "error": gin.H{"type": "invalid_request_error", "message": "Cannot read request body"}})
			return
		}
		if (bytes.Contains(body, []byte("toolu_s4v1_")) || bytes.Contains(body, []byte(`\u`))) && gjson.ValidBytes(body) {
			body, err = projection.Rewrite(body, true)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"type": "error", "error": gin.H{"type": "invalid_request_error", "message": "Invalid gateway tool identifier or API key scope"}})
				return
			}
		}
		requestmodel.ResetRequestBody(c.Request, body)
		c.Next()
	}
}

type claudeIDWriter struct {
	gin.ResponseWriter
	terminal   bool
	projection *claudeid.Projection
	pending    []byte
	scan       int
	limit      int
	err        error
}

func (w *claudeIDWriter) headers() {
	h := w.Header()
	for key := range h {
		switch strings.TrimPrefix(strings.ToLower(key), "trailer:") {
		case "request-id", "x-request-id", "anthropic-request-id", "x-amzn-requestid", "x-amz-request-id":
			h[key] = []string{w.projection.RequestID()}
		case "content-length", "etag", "content-md5", "digest":
			delete(h, key)
		}
	}
}
func (w *claudeIDWriter) WriteHeader(code int) { w.ResponseWriter.WriteHeader(code) }
func (w *claudeIDWriter) WriteHeaderNow()      { w.headers(); w.ResponseWriter.WriteHeaderNow() }
func (w *claudeIDWriter) Written() bool        { return w.ResponseWriter.Written() || len(w.pending) > 0 }
func (w *claudeIDWriter) Size() int {
	n := w.ResponseWriter.Size()
	if len(w.pending) > 0 {
		if n < 0 {
			n = 0
		}
		n += len(w.pending)
	}
	return n
}
func (w *claudeIDWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *claudeIDWriter) stream() bool {
	return strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "text/event-stream")
}
func (w *claudeIDWriter) Flush() { w.WriteHeaderNow(); w.ResponseWriter.Flush() }
func (w *claudeIDWriter) emit(b []byte) error {
	w.headers()
	_, err := w.ResponseWriter.Write(b)
	return err
}
func (w *claudeIDWriter) Write(b []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if len(b) > w.limit-len(w.pending) {
		w.err = errors.New("identifier projection exceeds response limit")
		return 0, w.err
	}
	if enc := w.Header().Get("Content-Encoding"); enc != "" && enc != "identity" {
		w.err = errors.New("unexpected encoded gateway response")
		return 0, w.err
	}
	if !w.stream() && len(w.pending) == 0 && len(bytes.TrimSpace(b)) == 0 {
		w.err = w.emit(b)
		return len(b), w.err
	}
	w.pending = append(w.pending, b...)
	if w.stream() {
		for {
			start := w.scan - 3
			if start < 0 {
				start = 0
			}
			end, sep := -1, 0
			for i := start; i < len(w.pending)-1; i++ {
				if w.pending[i] == '\n' && w.pending[i+1] == '\n' {
					end = i
					sep = 2
					break
				}
				if i+3 < len(w.pending) && bytes.Equal(w.pending[i:i+4], []byte("\r\n\r\n")) {
					end = i
					sep = 4
					break
				}
			}
			if end < 0 {
				w.scan = len(w.pending)
				break
			}
			frame, err := w.frame(w.pending[:end])
			if err != nil {
				w.err = err
				break
			}
			if err = w.emit(frame); err != nil {
				w.err = err
				break
			}
			w.pending = w.pending[end+sep:]
			w.scan = 0
		}
	} else if gjson.ValidBytes(w.pending) {
		out, err := w.projection.Rewrite(w.pending, false)
		if err == nil {
			err = w.emit(out)
		}
		w.err = err
		w.pending = nil
	}
	if w.err != nil {
		return 0, w.err
	}
	return len(b), nil
}
func (w *claudeIDWriter) frame(frame []byte) ([]byte, error) {
	lines := bytes.Split(bytes.ReplaceAll(frame, []byte("\r\n"), []byte("\n")), []byte("\n"))
	var data [][]byte
	for _, line := range lines {
		if bytes.HasPrefix(line, []byte("data:")) {
			data = append(data, bytes.TrimPrefix(line[5:], []byte(" ")))
		}
	}
	var payload []byte
	var err error
	if len(data) > 0 {
		payload = bytes.Join(data, []byte("\n"))
		if len(bytes.TrimSpace(payload)) > 0 && !bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			payload, err = w.projection.Rewrite(payload, false)
			if err != nil {
				return nil, err
			}
		}
		kind := gjson.GetBytes(payload, "type").String()
		if kind == "message_stop" || kind == "response.completed" || kind == "response.failed" || kind == "error" || bytes.Equal(bytes.TrimSpace(payload), []byte("[DONE]")) {
			w.terminal = true
		}
	}
	var out bytes.Buffer
	wrote := false
	for _, line := range lines {
		switch {
		case bytes.HasPrefix(line, []byte("data:")):
			if wrote {
				continue
			}
			wrote = true
			out.WriteString("data: ")
			out.Write(payload)
		case bytes.HasPrefix(line, []byte("id:")):
			out.WriteString("id: ")
			out.WriteString(w.projection.RequestID())
		default:
			out.Write(line)
		}
		out.WriteByte('\n')
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
func (w *claudeIDWriter) finish() {
	w.headers()
	if w.terminal || (w.err == nil && len(bytes.TrimSpace(w.pending)) == 0) {
		return
	}
	// 截断或无法解析的响应不能原样转发。
	w.pending = nil
	payload := []byte(`{"type":"error","error":{"type":"api_error","message":"Invalid upstream response"}}`)
	if w.stream() {
		_, _ = w.ResponseWriter.Write(append(append([]byte("event: error\ndata: "), payload...), []byte("\n\n")...))
		w.ResponseWriter.Flush()
		return
	}
	if !w.ResponseWriter.Written() {
		w.ResponseWriter.WriteHeader(http.StatusBadGateway)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Encoding")
	}
	_, _ = w.ResponseWriter.Write(payload)
}
