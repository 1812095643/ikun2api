package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/requestmodel"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

// 上游可能持续发送数据却始终不确认，此时不能占用租约直到模型的长读超时。
const openAIWSInterruptAckTimeout = 5 * time.Second

// 同一条客户端连接最多有一个在途读取。上一轮预读到的下一帧仍须经过正常准入。
type openAIWSInterruptSession struct {
	client *coderws.Conn
	write  func([]byte) error
	read   <-chan openAIWSClientReadResult
	queued *openAIWSClientReadResult
}

func (s *openAIWSInterruptSession) startRead() <-chan openAIWSClientReadResult {
	if s.read == nil && s.queued == nil {
		s.read = startOpenAIWSClientRead(s.client)
	}
	return s.read
}

func (s *openAIWSInterruptSession) nextCreate(ctx context.Context, idle time.Duration) ([]byte, error) {
	deadline := time.Now().Add(idle)
	for {
		var r openAIWSClientReadResult
		if s.queued != nil {
			r, s.queued = *s.queued, nil
		} else {
			remaining := idle
			if idle > 0 {
				// 过期的中断不能延长会话占用租约的时间。
				remaining = time.Until(deadline)
				if remaining <= 0 {
					remaining = time.Nanosecond
				}
			}
			r.messageType, r.payload, r.err = waitOpenAIWSClientRead(ctx, s.client, s.startRead(), remaining, coderws.StatusNormalClosure, "websocket idle timeout", nil, nil)
			s.read = nil
		}
		if r.err != nil {
			return nil, r.err
		}
		if gjson.GetBytes(r.payload, "type").Str != "response.interrupt" {
			return r.payload, nil
		}
		if err := s.reject(gjson.GetBytes(r.payload, "response_id").Str, "no matching active response on this connection"); err != nil {
			return nil, err
		}
	}
}

func (s *openAIWSInterruptSession) reject(id, message string) error {
	frame, err := json.Marshal(map[string]any{"type": "response.interrupt.failed", "response_id": id, "error": map[string]string{"code": "invalid_request_error", "message": message}})
	if err != nil {
		return err
	}
	return s.write(frame)
}

// coder/websocket 取消 Read 会关闭整条连接。只有会话真正退出时才关闭并回收预读。
func (s *openAIWSInterruptSession) closePending(ctx context.Context, cause error) {
	if s.read == nil {
		return
	}
	status, reason := coderws.StatusInternalError, "upstream websocket proxy failed"
	var closeErr *OpenAIWSClientCloseError
	switch {
	case isOpenAIWSSessionPreempted(ctx):
		status, reason = coderws.StatusTryAgainLater, openAIWSSessionPreemptedCloseReason
	case errors.Is(context.Cause(ctx), ErrOpenAIWSIngressLeaseLost):
		status, reason = coderws.StatusTryAgainLater, "websocket ingress capacity lease lost; please reconnect"
	case errors.As(cause, &closeErr):
		status, reason = closeErr.StatusCode(), closeErr.Reason()
	case ctx.Err() != nil:
		status, reason = coderws.StatusGoingAway, "websocket request canceled"
	}
	_ = s.client.Close(status, reason)
	_ = s.client.CloseNow()
	<-s.read
}

// 中断只绑定已发给这个客户端的 response.created 及当前独占租约，不按 ID 查全局连接池。
type openAIWSInterruptTurn struct {
	session  *openAIWSInterruptSession
	lease    *openAIWSConnLease
	activeID string
	sent     bool
	pending  bool
	accepted bool
	deadline time.Time
}

func (t *openAIWSInterruptTurn) clientFrame(ctx context.Context, r openAIWSClientReadResult, writeTimeout, ackTimeout time.Duration) error {
	s := t.session
	s.read = nil
	if r.err != nil || gjson.GetBytes(r.payload, "type").Str != "response.interrupt" {
		s.queued = &r
		return nil
	}
	fields := gjson.GetManyBytes(r.payload, "response_id", "mode")
	id := fields[0].Str
	if !json.Valid(r.payload) || hasAmbiguousOpenAIWSControlFields(r.payload) || id == "" || id != t.activeID {
		return s.reject(id, "no matching active response on this connection")
	}
	if fields[1].Str != "discard_partial_items" {
		return s.reject(id, "response.interrupt requires mode=discard_partial_items")
	}
	if t.sent {
		return s.reject(id, "interrupt already requested for this response")
	}
	request := map[string]string{"type": "response.interrupt", "response_id": id, "mode": "discard_partial_items"}
	if err := t.lease.WriteJSONWithContextTimeout(ctx, request, writeTimeout); err != nil {
		return fmt.Errorf("write response interrupt: %w", err)
	}
	t.sent, t.pending = true, true
	t.deadline = time.Now().Add(ackTimeout)
	return nil
}

func hasAmbiguousOpenAIWSControlFields(frame []byte) bool {
	_, conflict := requestmodel.ConflictingField("application/json", frame)
	return conflict
}

func isOpenAIWSInterruptAck(kind string) bool {
	return kind == "response.interrupt.accepted" || kind == "response.interrupt.failed"
}

func (t *openAIWSInterruptTurn) acceptAck(frame []byte) error {
	if !t.pending || !json.Valid(frame) || hasAmbiguousOpenAIWSControlFields(frame) || gjson.GetBytes(frame, "response_id").Str != t.activeID {
		return errors.New("unexpected upstream interrupt acknowledgement")
	}
	if !time.Now().Before(t.deadline) {
		return errors.New("upstream interrupt acknowledgement timed out")
	}
	t.pending = false
	t.accepted = gjson.GetBytes(frame, "type").Str == "response.interrupt.accepted"
	return nil
}

// 模型输出和中断共享同一读循环。确认期限从发出中断算起，后续数据帧不能重置。
func (t *openAIWSInterruptTurn) readEvent(ctx context.Context, readTimeout, writeTimeout time.Duration) ([]byte, error) {
	if t.pending {
		ackCtx, cancel := context.WithDeadline(ctx, t.deadline)
		defer cancel()
		ctx = ackCtx
		if ctx.Err() != nil {
			return nil, fmt.Errorf("waiting for upstream interrupt acknowledgement: %w", ctx.Err())
		}
	}
	if t.activeID == "" || t.session.queued != nil {
		return t.lease.ReadMessageWithContextTimeout(ctx, readTimeout)
	}
	readCtx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	conn := t.lease.conn
	upstream := conn.readerLoopResults
	readErr := conn.readerLoopError
	if upstream == nil {
		// 没有常驻读循环的传输一次只取一帧，返回前一定收回读取者。
		upstream = make(chan []byte, 1)
		done := make(chan struct{})
		var receiveErr error
		go func() {
			defer close(done)
			defer close(upstream)
			var frame []byte
			frame, receiveErr = t.lease.ReadMessageContext(readCtx)
			if receiveErr == nil {
				upstream <- frame
			}
		}()
		readErr = func() error { return receiveErr }
		defer func() { cancel(); <-done }()
	}
	var ackTimeout <-chan time.Time
	for {
		select {
		case frame, ok := <-upstream:
			if !ok {
				return nil, readErr()
			}
			conn.touch()
			return frame, nil
		case r := <-t.session.startRead():
			wasPending := t.pending
			if err := t.clientFrame(readCtx, r, writeTimeout, min(readTimeout, openAIWSInterruptAckTimeout)); err != nil {
				return nil, err
			}
			if !wasPending && t.pending {
				// 本次读可能在中断前已经开始，此时也须受新设定的确认期限约束。
				timer := time.NewTimer(time.Until(t.deadline))
				defer timer.Stop()
				ackTimeout = timer.C
			}
		case <-ackTimeout:
			conn.abort()
			return nil, errors.New("upstream interrupt acknowledgement timed out")
		case <-readCtx.Done():
			conn.abort()
			return nil, readCtx.Err()
		}
	}
}

// 终态先到时先结算已上报的用量，随后只接收本轮确认及少量附属事件。
func (t *openAIWSInterruptTurn) finish(ctx context.Context) error {
	if !t.pending {
		return nil
	}
	ackCtx, cancel := context.WithDeadline(ctx, t.deadline)
	defer cancel()
	for range 8 {
		frame, err := t.lease.ReadMessageContext(ackCtx)
		if err != nil {
			return fmt.Errorf("reading interrupt acknowledgement after terminal: %w", err)
		}
		kind := gjson.GetBytes(frame, "type").Str
		if isOpenAIWSInterruptAck(kind) {
			if err := t.acceptAck(frame); err != nil {
				return err
			}
			return t.session.write(frame)
		}
		switch kind {
		case "codex.rate_limits", "response.metadata", "codex.response.metadata", "responsesapi.websocket_timing":
			if id := gjson.GetBytes(frame, "response_id"); !json.Valid(frame) || hasAmbiguousOpenAIWSControlFields(frame) || (id.Exists() && id.Str != t.activeID) {
				return errors.New("unexpected frame while waiting for interrupt acknowledgement")
			}
			if err := t.session.write(frame); err != nil {
				return err
			}
		default:
			return errors.New("missing upstream interrupt acknowledgement after terminal")
		}
	}
	return errors.New("too many frames before upstream interrupt acknowledgement")
}
