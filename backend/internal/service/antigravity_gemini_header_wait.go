package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const antigravityGeminiHeaderSent = "antigravity.geminiHeaderKeepaliveSent"

// GeminiHeaderKeepaliveSent 表示原生流已通过保活提交 HTTP 200，此后错误也必须走 SSE。
func GeminiHeaderKeepaliveSent(c *gin.Context) bool { return c.GetBool(antigravityGeminiHeaderSent) }

// 等候上游响应头时仅此协程使用下游 writer。stop 返回后业务转发才能接管。
func startAntigravityGeminiHeaderWait(ctx context.Context, c *gin.Context, interval time.Duration, cancelRequest context.CancelFunc) func() {
	wait, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	writer := c.Writer
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		started := false
		for {
			select {
			case <-wait.Done():
				return
			case <-ticker.C:
				if wait.Err() != nil {
					return
				}
				if !started {
					writer.Header().Set("Content-Type", "text/event-stream")
					writer.Header().Set("Cache-Control", "no-cache")
					writer.Header().Set("X-Accel-Buffering", "no")
					writer.WriteHeader(http.StatusOK)
					c.Set(antigravityGeminiHeaderSent, true)
					started = true
				}
				if _, err := writer.WriteString(": keepalive\n\n"); err != nil {
					cancelRequest()
					return
				}
				writer.Flush()
			}
		}
	}()
	return func() { stop(); <-done }
}

// WriteGeminiGatewayError 在保活前保留原状态码，在保活后发送原生错误包并结束流。
func WriteGeminiGatewayError(c *gin.Context, status int, googleStatus, message string) {
	envelope := gin.H{"error": gin.H{"code": status, "message": message, "status": googleStatus}}
	if !GeminiHeaderKeepaliveSent(c) {
		c.JSON(status, envelope)
		return
	}
	writeAntigravityGeminiStreamError(c, status, message, envelope)
}

func writeAntigravityGeminiStreamError(c *gin.Context, status int, message string, envelope any) {
	if c.Request.Context().Err() != nil {
		return
	}
	MarkResponseCommitted(c)
	MarkOpsStreamError(c, "upstream_error", message, status)
	c.SSEvent("error", envelope)
	c.Writer.Flush()
}

func writeAntigravityNativeUpstreamError(c *gin.Context, status int, body []byte) {
	safe := buildAntigravityClientErrorBody(status, body)
	if GeminiHeaderKeepaliveSent(c) {
		writeAntigravityGeminiStreamError(c, status, "Upstream request failed", json.RawMessage(safe))
		return
	}
	c.Data(status, "application/json", safe)
}
