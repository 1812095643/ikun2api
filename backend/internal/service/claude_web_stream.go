package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type claudeWebStream struct {
	inputUsage   map[string]any
	closed       bool
	mu           sync.Mutex
	c            *gin.Context
	id           string
	model        string
	firstContent time.Time
	firstPacket  time.Time
	started      bool
	opened       bool
	err          error
}

func (s *claudeWebStream) event(name string, payload any) {
	if s.err != nil || s.closed {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		s.err = err
		return
	}
	_, s.err = fmt.Fprintf(s.c.Writer, "event: %s\ndata: %s\n\n", name, raw)
	if s.err == nil {
		s.c.Writer.Flush()
	}
}

func (s *claudeWebStream) start() {
	if s.started {
		return
	}
	s.started = true
	s.c.Header("Content-Type", "text/event-stream")
	s.c.Header("Cache-Control", "no-cache")
	s.c.Header("X-Accel-Buffering", "no")
	usage := shallowCopyMap(s.inputUsage)
	if _, ok := usage["input_tokens"]; !ok {
		usage["input_tokens"] = 0
	}
	usage["output_tokens"] = 0
	s.event("message_start", gin.H{"type": "message_start", "message": gin.H{"id": s.id, "type": "message", "role": "assistant", "content": []any{}, "model": s.model, "stop_reason": nil, "stop_sequence": nil, "usage": usage}})
	if s.err == nil && s.firstPacket.IsZero() {
		s.firstPacket = time.Now()
	}
}

func (s *claudeWebStream) ping() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.err != nil {
		return
	}
	if s.started {
		s.event("ping", gin.H{"type": "ping"})
		return
	}
	if _, internal := s.c.Writer.(*claudeWebCompatWriter); internal {
		return
	}
	s.c.Header("Content-Type", "text/event-stream")
	s.c.Header("Cache-Control", "no-cache")
	s.c.Header("X-Accel-Buffering", "no")
	n, err := fmt.Fprint(s.c.Writer, ": ping\n\n")
	s.err = err
	if err == nil {
		RecordGatewayStreamHeartbeat(s.c, n)
		s.c.Writer.Flush()
		if s.firstPacket.IsZero() {
			s.firstPacket = time.Now()
		}
	}
}

func (s *claudeWebStream) text(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.start()
	if !s.opened {
		s.opened = true
		s.event("content_block_start", gin.H{"type": "content_block_start", "index": 0, "content_block": gin.H{"type": "text", "text": ""}})
	}
	s.contentDelta(0, "text_delta", "text", text)
}

// 正文计时只接受已经成功写出的正文或工具参数。
func (s *claudeWebStream) contentDelta(index int, kind, field, value string) {
	s.event("content_block_delta", gin.H{"type": "content_block_delta", "index": index, "delta": gin.H{"type": kind, field: value}})
	if value != "" && !s.closed && s.err == nil && s.firstContent.IsZero() {
		s.firstContent = time.Now()
	}
}

func (s *claudeWebStream) firstTokenSince(start time.Time) *int {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 原生 Messages 记录首个 SSE 包，兼容协议的内部管道使用正文时间。
	first := s.firstPacket
	if _, internal := s.c.Writer.(*claudeWebCompatWriter); internal {
		first = s.firstContent
	}
	if first.IsZero() {
		return nil
	}
	ms := int(first.Sub(start).Milliseconds())
	return &ms
}

func (s *claudeWebStream) accept() { s.mu.Lock(); defer s.mu.Unlock(); s.start() }

func (s *claudeWebStream) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.start()
	if s.opened {
		s.event("content_block_stop", gin.H{"type": "content_block_stop", "index": 0})
		s.opened = false
	}
	status := claudeWebErrorStatus(err, http.StatusBadGateway)
	MarkOpsStreamError(s.c, claudeWebErrorType(status), claudeWebClientMessage(status, err), status)
	s.event("error", gin.H{"type": "error", "error": gin.H{"type": claudeWebErrorType(status), "message": claudeWebClientMessage(status, err)}})
	s.closed = true
	MarkResponseCommitted(s.c)
}

func (s *claudeWebStream) heartbeat() func() {
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				s.ping()
			}
		}
	}()
	return func() { close(done); <-finished }
}

func deliverClaudeWeb(c *gin.Context, streaming bool, response map[string]any, stream *claudeWebStream) error {
	if !streaming {
		c.JSON(http.StatusOK, response)
		return nil
	}
	if stream == nil {
		stream = &claudeWebStream{c: c, id: fmt.Sprint(response["id"]), model: fmt.Sprint(response["model"])}
	}
	stream.mu.Lock()
	defer stream.mu.Unlock()
	if !stream.started {
		stream.inputUsage, _ = response["usage"].(map[string]any)
	}
	stream.start()
	if stream.opened {
		stream.event("content_block_stop", gin.H{"type": "content_block_stop", "index": 0})
		stream.opened = false
	} else {
		raw, _ := json.Marshal(response["content"])
		var blocks []map[string]any
		if json.Unmarshal(raw, &blocks) != nil {
			return errors.New("Web 响应内容无法读取")
		}
		for index, block := range blocks {
			start := shallowCopyMap(block)
			if block["type"] == "text" {
				start["text"] = ""
			}
			if block["type"] == "tool_use" {
				start["input"] = map[string]any{}
			}
			stream.event("content_block_start", gin.H{"type": "content_block_start", "index": index, "content_block": start})
			if block["type"] == "text" {
				text, _ := block["text"].(string)
				stream.contentDelta(index, "text_delta", "text", text)
			} else if block["type"] == "tool_use" {
				input, _ := json.Marshal(block["input"])
				stream.contentDelta(index, "input_json_delta", "partial_json", string(input))
			}
			stream.event("content_block_stop", gin.H{"type": "content_block_stop", "index": index})
		}
	}
	stream.event("message_delta", gin.H{"type": "message_delta", "delta": gin.H{"stop_reason": response["stop_reason"], "stop_sequence": response["stop_sequence"]}, "usage": response["usage"]})
	stream.event("message_stop", gin.H{"type": "message_stop"})
	stream.closed = true
	return stream.err
}

func (s *claudeWebStream) hasStarted() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.started }

func (s *claudeWebStream) respondError(status int, message string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	payload := gin.H{"type": "error", "error": gin.H{"type": claudeWebErrorType(status), "message": message}}
	if !s.started && !gatewaySSEStarted(s.c) {
		setClaudeWebRetryAfter(s.c, err)
		s.closed = true
		s.c.JSON(status, payload)
		MarkResponseCommitted(s.c)
		return
	}
	MarkOpsStreamError(s.c, claudeWebErrorType(status), message, status)
	s.event("error", payload)
	s.closed = true
	MarkResponseCommitted(s.c)
}

const gatewayStreamHeartbeatBytesKey = "gateway_stream_heartbeat_bytes"

func RecordGatewayStreamHeartbeat(c *gin.Context, n int) {
	if c != nil && n > 0 {
		c.Set(gatewayStreamHeartbeatBytesKey, c.GetInt(gatewayStreamHeartbeatBytesKey)+n)
	}
}

func GatewayStreamHasOnlyHeartbeats(c *gin.Context) bool {
	if c == nil || c.Writer == nil {
		return false
	}
	n := c.GetInt(gatewayStreamHeartbeatBytesKey)
	return n > 0 && c.Writer.Size() == n
}
