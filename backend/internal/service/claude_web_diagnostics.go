package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/MACOS-DO/sub4api/internal/util/logredact"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gopkg.in/natefinch/lumberjack.v2"
)

const claudeWebDiagnosticDiskBytes int64 = 5_000_000_000
const claudeWebDiagnosticTraceBytes = 8 * 1024 * 1024
const claudeWebDiagnosticMemoryBytes int64 = 64 * 1024 * 1024

var claudeWebDiagnosticMemory atomic.Int64
var claudeWebDiagnosticSK = regexp.MustCompile(`sk-ant-(?:sid|api|oat)[0-9]+-[A-Za-z0-9_-]+`)
var claudeWebDiagnosticJWT = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{12,}`)
var claudeWebDiagnosticProxy = regexp.MustCompile(`(?i)((?:https?|socks5h?)://)[^\s/:@]+:[^\s/@]+@`)

type claudeWebDiagnosticWriter struct {
	mu        sync.Mutex
	directory string
	maxBytes  int64
	rotation  *lumberjack.Logger
}

func newClaudeWebDiagnosticWriter(directory string) *claudeWebDiagnosticWriter {
	return &claudeWebDiagnosticWriter{directory: directory, maxBytes: claudeWebDiagnosticDiskBytes, rotation: &lumberjack.Logger{
		Filename: filepath.Join(directory, "web-errors.jsonl"), MaxSize: 64,
	}}
}

func (w *claudeWebDiagnosticWriter) write(record any) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if int64(len(raw)) > w.maxBytes {
		return errors.New("Web 诊断记录超过日志容量")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.directory, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(w.directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("Web 诊断目录不可用")
	}
	entries, err := os.ReadDir(w.directory)
	if err != nil {
		return err
	}
	type file struct {
		path     string
		size     int64
		modified time.Time
	}
	files := make([]file, 0, len(entries))
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		if name != "web-errors.jsonl" && !(strings.HasPrefix(name, "web-errors-") && strings.HasSuffix(name, ".jsonl")) {
			continue
		}
		if !entry.Type().IsRegular() {
			return errors.New("Web 诊断路径包含非普通文件")
		}
		meta, err := entry.Info()
		if err != nil {
			return err
		}
		total += meta.Size()
		if name != "web-errors.jsonl" {
			files = append(files, file{filepath.Join(w.directory, name), meta.Size(), meta.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	// 持锁先删旧文件再追加，目录实际字节数不会因异步轮转清理暂时超过 5GB。
	for _, f := range files {
		if total+int64(len(raw)) <= w.maxBytes {
			break
		}
		if err := os.Remove(f.path); err != nil {
			return err
		}
		total -= f.size
	}
	if total+int64(len(raw)) > w.maxBytes {
		return errors.New("Web 诊断日志尚无可回收空间")
	}
	_, err = w.rotation.Write(raw)
	if err == nil {
		err = os.Chmod(w.rotation.Filename, 0600)
	}
	return err
}

type claudeWebDiagnosticKey struct{}

type claudeWebDiagnosticBody struct {
	Text      string `json:"body"`
	Bytes     int64  `json:"bytes_observed"`
	Truncated bool   `json:"truncated"`
	raw       []byte
	trace     *claudeWebDiagnostic
}

func (b *claudeWebDiagnosticBody) Write(p []byte) (int, error) {
	n := len(p)
	if b.trace == nil {
		return n, nil
	}
	b.trace.mu.Lock()
	defer b.trace.mu.Unlock()
	if b.trace.finished {
		return n, nil
	}
	b.Bytes += int64(n)
	available := min(n, claudeWebDiagnosticTraceBytes-b.trace.captured)
	if available > 0 {
		for {
			used := claudeWebDiagnosticMemory.Load()
			allowed := min(available, max(0, int(claudeWebDiagnosticMemoryBytes-used)))
			if allowed == 0 {
				available = 0
				break
			}
			if claudeWebDiagnosticMemory.CompareAndSwap(used, used+int64(allowed)) {
				available = allowed
				break
			}
		}
	}
	if available > 0 {
		b.raw = append(b.raw, p[:available]...)
		b.trace.captured += available
	}
	if available < n {
		b.Truncated = true
	}
	return n, nil
}

func claudeWebDiagnosticText(text string) string {
	var value any
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	if json.Valid([]byte(text)) && decoder.Decode(&value) == nil {
		var redact func(any) any
		redact = func(value any) any {
			switch item := value.(type) {
			case map[string]any:
				for key, child := range item {
					normalized := strings.ToLower(key)
					if isSensitiveKey(key) || normalized == "sessionkey" || normalized == "cookie" || normalized == "set-cookie" {
						item[key] = "[REDACTED]"
					} else {
						item[key] = redact(child)
					}
				}
			case []any:
				for index, child := range item {
					item[index] = redact(child)
				}
			}
			return value
		}
		if raw, err := json.Marshal(redact(value)); err == nil {
			text = string(raw)
		}
	} else {
		text = logredact.RedactText(text, "session_key", "sessionKey", "api_key", "apikey", "authorization", "proxy-authorization", "cookie", "set-cookie", "secret", "aws_secret_access_key")
	}
	text = claudeWebDiagnosticSK.ReplaceAllString(text, "[SK REDACTED]")
	text = claudeWebDiagnosticJWT.ReplaceAllString(text, "[JWT REDACTED]")
	return claudeWebDiagnosticProxy.ReplaceAllString(text, "${1}[REDACTED]@")
}

type claudeWebDiagnosticAttempt struct {
	Method          string                   `json:"method"`
	URL             string                   `json:"url"`
	RequestHeaders  http.Header              `json:"request_headers,omitempty"`
	Request         *claudeWebDiagnosticBody `json:"request"`
	ResponseHeaders http.Header              `json:"response_headers,omitempty"`
	Response        *claudeWebDiagnosticBody `json:"response"`
	Status          int                      `json:"status"`
	DurationMs      int64                    `json:"duration_ms"`
	Error           string                   `json:"error,omitempty"`
	Stage           string                   `json:"stage"`
}

type claudeWebDiagnostic struct {
	ID              string                        `json:"diagnostic_id"`
	RequestID       string                        `json:"request_id"`
	ClientRequestID string                        `json:"client_request_id,omitempty"`
	CreatedAt       time.Time                     `json:"created_at"`
	Operation       string                        `json:"operation"`
	AccountID       int64                         `json:"account_id"`
	ProxyID         *int64                        `json:"proxy_id"`
	GroupID         *int64                        `json:"group_id,omitempty"`
	UserID          int64                         `json:"user_id,omitempty"`
	APIKeyID        int64                         `json:"api_key_id,omitempty"`
	Stream          bool                          `json:"stream"`
	Model           string                        `json:"model,omitempty"`
	ConversationID  string                        `json:"conversation_id,omitempty"`
	TurnID          string                        `json:"turn_id,omitempty"`
	ContextError    string                        `json:"context_error,omitempty"`
	Error           string                        `json:"error"`
	ErrorType       string                        `json:"error_type,omitempty"`
	DurationMs      int64                         `json:"duration_ms"`
	ClientRequest   *claudeWebDiagnosticBody      `json:"client_request,omitempty"`
	Attempts        []*claudeWebDiagnosticAttempt `json:"attempts"`
	mu              sync.Mutex
	finished        bool
	captured        int
	writer          *claudeWebDiagnosticWriter
}

func (s *ClaudeWebService) startDiagnostic(ctx context.Context, account *Account, operation string) (context.Context, *claudeWebDiagnostic) {
	if s == nil || s.diagnostics == nil {
		return ctx, nil
	}
	if existing, _ := ctx.Value(claudeWebDiagnosticKey{}).(*claudeWebDiagnostic); existing != nil {
		return ctx, nil
	}
	trace := &claudeWebDiagnostic{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), Operation: operation, AccountID: account.ID, ProxyID: account.ProxyID, writer: s.diagnostics}
	trace.RequestID, _ = ctx.Value(ctxkey.RequestID).(string)
	trace.ClientRequestID, _ = ctx.Value(ctxkey.ClientRequestID).(string)
	trace.UserID, _ = ctx.Value(claudeWebUserScopeKey{}).(int64)
	return context.WithValue(ctx, claudeWebDiagnosticKey{}, trace), trace
}

func (d *claudeWebDiagnostic) body() *claudeWebDiagnosticBody {
	return &claudeWebDiagnosticBody{trace: d}
}

func (d *claudeWebDiagnostic) finish(ctx context.Context, c *gin.Context, account *Account, err error) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.finished {
		return
	}
	d.finished = true
	defer func() { claudeWebDiagnosticMemory.Add(-int64(d.captured)) }()
	failed := err != nil
	status := 0
	for _, attempt := range d.Attempts {
		expectedMissing := attempt.Method == http.MethodGet && attempt.Stage == "conversation" && attempt.Status == http.StatusNotFound
		if (attempt.Status >= 400 && !expectedMissing) || attempt.Error != "" {
			failed = true
			status = attempt.Status
		}
	}
	if !failed {
		return
	}
	if err != nil {
		d.Error = claudeWebDiagnosticText(err.Error())
		var upstream *claudeweb.CompletionError
		if errors.As(err, &upstream) && upstream.UpstreamStage == "stream" {
			status = upstream.StatusCode
		}
		var transport *claudeweb.TransportError
		if errors.As(err, &transport) && transport.Err != nil {
			d.Error += ": " + claudeWebDiagnosticText(sanitizeUpstreamErrorMessage(transport.Err.Error()))
		}
		d.ErrorType = fmt.Sprintf("%T", err)
	}
	if ctx.Err() != nil {
		d.ContextError = ctx.Err().Error()
	}
	d.DurationMs = time.Since(d.CreatedAt).Milliseconds()
	sanitizeBody := func(body *claudeWebDiagnosticBody) {
		if body == nil {
			return
		}
		body.Text = claudeWebDiagnosticText(string(body.raw))
		body.raw = nil
	}
	sanitizeBody(d.ClientRequest)
	for _, attempt := range d.Attempts {
		sanitizeBody(attempt.Request)
		sanitizeBody(attempt.Response)
	}
	if writeErr := d.writer.write(d); writeErr != nil {
		logger.FromContext(ctx).Warn("Web 详细诊断写入未完成", zap.Error(writeErr), zap.String("diagnostic_id", d.ID), zap.Bool(logger.OpsSystemLogSkipField, true))
		return
	}
	// 管理端错误列表保留关联信息，完整请求、响应和 SSE 单独落盘，不挤入原有摘要队列。
	if c != nil && err != nil {
		ref := "Web 详细诊断 " + d.ID + "；request_id=" + d.RequestID + "；目录 logs/claude-web-errors"
		proxyName := opsProxyNameUnnamed
		if account.Proxy != nil && account.Proxy.Name != "" {
			proxyName = account.Proxy.Name
		}
		setOpsUpstreamError(c, status, d.Error, ref)
		appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
			Platform: PlatformAnthropic, AccountID: account.ID, AccountName: account.Name, ProxyID: account.ProxyID,
			ProxyName: proxyName, UpstreamStatusCode: status, Kind: "request_error", Stage: "claude_web", Message: d.Error, Detail: ref,
		})
	}
	logger.FromContext(ctx).Warn("已保留 Web 详细错误诊断", zap.String("diagnostic_id", d.ID), zap.Int64("account_id", d.AccountID), zap.Bool(logger.OpsSystemLogSkipField, true))
}

func claudeWebDiagnosticHeaders(source http.Header, response bool) http.Header {
	result := make(http.Header)
	names := []string{"Content-Type", "Accept", "Anthropic-Client-Platform", "Anthropic-Client-Version", "Anthropic-Client-Sha"}
	if response {
		names = []string{"Content-Type", "Content-Length", "Server", "CF-Ray", "Retry-After", "Request-Id", "X-Request-Id", "Anthropic-Request-Id"}
	}
	for _, name := range names {
		if v := source.Values(name); len(v) > 0 {
			result[http.CanonicalHeaderKey(name)] = append([]string(nil), v...)
		}
	}
	return result
}

func claudeWebDiagnosticStage(path string) string {
	switch {
	case path == "/new":
		return "warmup"
	case strings.HasSuffix(path, "/upload"):
		return "upload"
	case strings.HasSuffix(path, "/completion"):
		return "completion"
	case strings.HasSuffix(path, "/usage"):
		return "quota"
	case path == "/api/account":
		return "account"
	case strings.Contains(path, "/chat_conversations"):
		return "conversation"
	default:
		return "settings"
	}
}

func claudeWebCaptureHTTP(req *http.Request, send func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	trace, _ := req.Context().Value(claudeWebDiagnosticKey{}).(*claudeWebDiagnostic)
	if trace == nil {
		return send(req)
	}
	attempt := &claudeWebDiagnosticAttempt{Method: req.Method, URL: req.URL.Scheme + "://" + req.URL.Host + req.URL.Path,
		Stage: claudeWebDiagnosticStage(req.URL.Path), RequestHeaders: claudeWebDiagnosticHeaders(req.Header, false),
		Request: trace.body(), Response: trace.body(),
	}
	trace.Attempts = append(trace.Attempts, attempt)
	if req.GetBody != nil {
		if body, err := req.GetBody(); err == nil {
			_, _ = io.Copy(attempt.Request, io.LimitReader(body, int64(claudeWebDiagnosticTraceBytes-trace.captured)+1))
			_ = body.Close()
			if req.ContentLength > attempt.Request.Bytes {
				attempt.Request.Bytes = req.ContentLength
				attempt.Request.Truncated = true
			}
		}
	}
	started := time.Now()
	response, err := send(req)
	attempt.DurationMs = time.Since(started).Milliseconds()
	if err != nil {
		attempt.Error = claudeWebDiagnosticText(err.Error())
		return response, err
	}
	attempt.Status = response.StatusCode
	attempt.ResponseHeaders = claudeWebDiagnosticHeaders(response.Header, true)
	response.Body = &claudeWebDiagnosticReader{ReadCloser: response.Body, attempt: attempt, started: started}
	return response, nil
}

type claudeWebDiagnosticReader struct {
	io.ReadCloser
	attempt *claudeWebDiagnosticAttempt
	started time.Time
}

func (r *claudeWebDiagnosticReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		_, _ = r.attempt.Response.Write(p[:n])
	}
	if err != nil && !errors.Is(err, io.EOF) {
		r.attempt.Response.trace.mu.Lock()
		if !r.attempt.Response.trace.finished {
			r.attempt.Error = claudeWebDiagnosticText(err.Error())
		}
		r.attempt.Response.trace.mu.Unlock()
	}
	return n, err
}

func (r *claudeWebDiagnosticReader) Close() error {
	err := r.ReadCloser.Close()
	r.attempt.Response.trace.mu.Lock()
	defer r.attempt.Response.trace.mu.Unlock()
	if !r.attempt.Response.trace.finished {
		r.attempt.DurationMs = time.Since(r.started).Milliseconds()
		if err != nil {
			r.attempt.Error = claudeWebDiagnosticText(err.Error())
		}
	}
	return err
}
