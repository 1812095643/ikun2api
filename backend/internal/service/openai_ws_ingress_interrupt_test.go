package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIGatewayService_ProxyResponsesWebSocketFromClient_InterruptLifecyclePooledAndDedicated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	run := func(t *testing.T, mode, ackType string, terminalFirst bool) {
		t.Helper()
		cfg := newWSFailLoudTestConfig()
		cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
		cfg.Gateway.OpenAIWS.IngressModeDefault = mode
		cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
		cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1

		const responseID = "resp_interrupt_active"
		const created = `{"type":"response.created","response":{"id":"resp_interrupt_active","model":"gpt-5.1"}}`
		const nextTerminal = `{"type":"response.completed","response":{"id":"resp_interrupt_next","usage":{"input_tokens":2,"output_tokens":1}}}`
		ack := `{"type":"response.interrupt.accepted","response_id":"resp_interrupt_active"}`
		terminal := `{"type":"response.incomplete","response":{"id":"resp_interrupt_active","incomplete_details":{"reason":"interrupted"},"usage":{"input_tokens":7,"output_tokens":3}}}`
		if ackType == "failed" {
			ack = `{"type":"response.interrupt.failed","response_id":"resp_interrupt_active","error":{"code":"interrupt_not_supported"}}`
			terminal = `{"type":"response.completed","response":{"id":"resp_interrupt_active","usage":{"input_tokens":7,"output_tokens":3}}}`
		} else if ackType == "wrong-id" {
			ack = `{"type":"response.interrupt.accepted","response_id":"resp_another_client"}`
		}
		writes := make(chan string, 3)
		letAckThrough := make(chan struct{})
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := coderws.Accept(w, r, nil)
			if err != nil {
				t.Errorf("upstream upgrade: %v", err)
				return
			}
			defer conn.CloseNow()
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			for i := range 3 {
				_, b, err := conn.Read(ctx)
				if err != nil {
					return
				}
				writes <- string(b)
				switch i {
				case 0:
					err = conn.Write(ctx, coderws.MessageText, []byte(created))
				case 1:
					if terminalFirst {
						if err = conn.Write(ctx, coderws.MessageText, []byte(terminal)); err != nil {
							return
						}
						select {
						case <-letAckThrough:
						case <-ctx.Done():
							return
						}
					}
					if ackType == "missing" {
						return // 终态已发，上游未确认中断即断开。
					}
					err = conn.Write(ctx, coderws.MessageText, []byte(ack))
					if !terminalFirst && err == nil {
						err = conn.Write(ctx, coderws.MessageText, []byte(terminal))
					}
				case 2:
					reply := nextTerminal
					if ackType == "expired" {
						reply = `{"type":"error","error":{"code":"websocket_connection_limit_reached","message":"WebSocket connection exceeded its maximum duration"}}`
					}
					err = conn.Write(ctx, coderws.MessageText, []byte(reply))
				}
				if err != nil {
					return
				}
			}
			_, _, _ = conn.Read(ctx) // 保持上游连接，直到连接池关闭。
		}))
		defer upstream.Close()
		pool := newOpenAIWSConnPool(cfg)
		defer pool.Close()
		svc := &OpenAIGatewayService{
			cfg: cfg, httpUpstream: &httpUpstreamRecorder{}, cache: &stubGatewayCache{},
			openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(), openaiWSPool: pool,
		}
		account := &Account{
			ID: 991, Name: "interrupt-loopback", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Status: StatusActive, Schedulable: true, Concurrency: 1,
			Credentials: map[string]any{"api_key": "sk-test", "base_url": upstream.URL},
			Extra:       map[string]any{"openai_apikey_responses_websockets_v2_enabled": true, "openai_apikey_responses_websockets_v2_mode": mode},
		}
		serverErrCh := make(chan error, 1)
		var settled []*OpenAIForwardResult // 网关返回后才读取结算结果。
		hooks := &OpenAIWSIngressHooks{AfterTurn: func(_ int, result *OpenAIForwardResult, _ error) {
			settled = append(settled, result)
		}}
		wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := coderws.Accept(w, r, &coderws.AcceptOptions{CompressionMode: coderws.CompressionContextTakeover})
			if err != nil {
				serverErrCh <- err
				return
			}
			defer func() { _ = conn.CloseNow() }()
			rec := httptest.NewRecorder()
			ginCtx, _ := gin.CreateTestContext(rec)
			req := r.Clone(r.Context())
			req.Header = req.Header.Clone()
			req.Header.Set("User-Agent", "unit-test-agent/1.0")
			ginCtx.Request = req
			_, first, readErr := conn.Read(r.Context())
			if readErr != nil {
				serverErrCh <- readErr
				return
			}
			serverErrCh <- svc.ProxyResponsesWebSocketFromClient(r.Context(), ginCtx, conn, account, "sk-test", first, hooks)
		}))
		defer wsServer.Close()
		dialCtx, cancelDial := context.WithTimeout(context.Background(), 3*time.Second)
		client, _, err := coderws.Dial(dialCtx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
		cancelDial()
		require.NoError(t, err)
		defer func() { _ = client.CloseNow() }()
		write := func(payload string) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(payload)))
		}
		read := func() []byte {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			msgType, payload, readErr := client.Read(ctx)
			require.NoError(t, readErr)
			require.Equal(t, coderws.MessageText, msgType)
			return payload
		}
		write(`{"type":"response.create","model":"gpt-5.1","stream":false,"store":false,"input":[{"role":"user","content":"first turn"}]}`)
		require.Equal(t, "response.created", gjson.GetBytes(read(), "type").String())
		write(`{"type":"response.interrupt","response_id":"resp_stale","mode":"discard_partial_items"}`)
		stale := read()
		require.Equal(t, "response.interrupt.failed", gjson.GetBytes(stale, "type").Str)
		require.Equal(t, "resp_stale", gjson.GetBytes(stale, "response_id").Str)
		require.Equal(t, "invalid_request_error", gjson.GetBytes(stale, "error.code").Str)
		write(`{"type":"response.interrupt","response_id":"resp_interrupt_active","mode":"unknown"}`)
		require.Equal(t, "response.interrupt.failed", gjson.GetBytes(read(), "type").Str)
		write(`{"type":"response.interrupt","response_id":"` + responseID + `","mode":"discard_partial_items"}`)
		const nextCreate = `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_interrupt_active","stream":false,"store":false,"input":[{"role":"user","content":"next turn"}]}`
		if terminalFirst {
			require.JSONEq(t, terminal, string(read()))
			write(nextCreate) // 下一轮和迟到的确认并发到达。
			close(letAckThrough)
		}
		if ackType == "wrong-id" || ackType == "missing" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, unexpected, err := client.Read(ctx)
			require.Error(t, err, "foreign/missing acknowledgement leaked: %s", unexpected)
			select {
			case err = <-serverErrCh:
				require.ErrorContains(t, err, "acknowledgement")
			case <-ctx.Done():
				t.Fatal("gateway did not retire the unacknowledged lease")
			}
			require.Len(t, writes, 2)
			require.Len(t, settled, 1)
			require.NotNil(t, settled[0])
			require.EqualValues(t, 7, settled[0].Usage.InputTokens)
			return
		}
		require.JSONEq(t, ack, string(read()))
		if !terminalFirst {
			require.JSONEq(t, terminal, string(read()))
			write(`{"type":"response.interrupt","response_id":"resp_interrupt_active","mode":"discard_partial_items"}`)
			require.Equal(t, "response.interrupt.failed", gjson.GetBytes(read(), "type").Str)
			write(nextCreate)
		}
		if ackType == "expired" {
			select {
			case err := <-serverErrCh:
				require.ErrorContains(t, err, "resend the complete conversation")
			case <-time.After(5 * time.Second):
				t.Fatal("the next request was replayed after an accepted interrupt")
			}
			require.Len(t, writes, 3)
			require.EqualValues(t, 1, svc.SnapshotOpenAIWSPoolMetrics().AcquireTotal)
			return
		}
		require.JSONEq(t, nextTerminal, string(read()))
		_ = client.Close(coderws.StatusNormalClosure, "done")
		select {
		case serverErr := <-serverErrCh:
			require.NoError(t, serverErr)
		case <-time.After(5 * time.Second):
			t.Fatal("waiting for interrupt ingress websocket timed out")
		}
		require.Len(t, writes, 3)
		require.Equal(t, "response.create", gjson.Get(<-writes, "type").Str)
		require.JSONEq(t, `{"type":"response.interrupt","response_id":"resp_interrupt_active","mode":"discard_partial_items"}`, <-writes)
		require.Equal(t, "response.create", gjson.Get(<-writes, "type").Str)
		require.Equal(t, int64(1), svc.SnapshotOpenAIWSPoolMetrics().AcquireTotal)
		require.Len(t, settled, 2)
		require.EqualValues(t, 7, settled[0].Usage.InputTokens)
		require.EqualValues(t, 2, settled[1].Usage.InputTokens)
	}

	for _, mode := range []string{OpenAIWSIngressModeCtxPool, OpenAIWSIngressModeDedicated} {
		t.Run(mode+"/accepted-stale-and-reuse", func(t *testing.T) { run(t, mode, "accepted", false) })
		t.Run(mode+"/terminal-before-ack", func(t *testing.T) { run(t, mode, "accepted", true) })
		t.Run(mode+"/wrong-ack-id", func(t *testing.T) { run(t, mode, "wrong-id", true) })
		t.Run(mode+"/missing-ack", func(t *testing.T) { run(t, mode, "missing", true) })
		t.Run(mode+"/failed-and-reuse", func(t *testing.T) { run(t, mode, "failed", false) })
		t.Run(mode+"/no-replay-on-new-socket", func(t *testing.T) { run(t, mode, "expired", false) })
	}
}

func TestOpenAIWSInterruptPostTerminalMetadata(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame string
		valid bool
	}{
		{"own_metadata", `{"type":"response.metadata","response_id":"resp_local"}`, true},
		{"other_metadata", `{"type":"response.metadata","response_id":"resp_other"}`, false},
		{"unexpected_output", `{"type":"response.output_text.delta","delta":"text"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const ack = `{"type":"response.interrupt.accepted","response_id":"resp_local"}`
			upstream := &openAIWSCaptureConn{events: [][]byte{[]byte(tc.frame), []byte(ack)}}
			var frames []string
			turn := &openAIWSInterruptTurn{
				session: &openAIWSInterruptSession{write: func(frame []byte) error {
					frames = append(frames, string(frame))
					return nil
				}},
				lease:    &openAIWSConnLease{conn: newOpenAIWSConn("local", 1, upstream, nil)},
				activeID: "resp_local", sent: true, pending: true, deadline: time.Now().Add(time.Second),
			}
			defer turn.lease.conn.close()
			err := turn.finish(context.Background())
			if tc.valid {
				require.NoError(t, err)
				require.Equal(t, []string{tc.frame, ack}, frames)
			} else {
				require.Error(t, err)
				require.Empty(t, frames)
			}
		})
	}
}

func TestOpenAIWSInterruptDeadlineWhileUpstreamStaysOpen(t *testing.T) {
	const ack = `{"type":"response.interrupt.accepted","response_id":"resp_local"}`
	upstream := &openAIWSCaptureConn{events: [][]byte{[]byte(ack)}, readDelays: []time.Duration{time.Minute}}
	turn := &openAIWSInterruptTurn{
		session: &openAIWSInterruptSession{write: func([]byte) error {
			t.Fatal("late acknowledgement was forwarded")
			return nil
		}},
		lease:    &openAIWSConnLease{conn: newOpenAIWSConn("deadline", 1, upstream, nil)},
		activeID: "resp_local", sent: true, pending: true, deadline: time.Now().Add(30 * time.Millisecond),
	}
	defer turn.lease.conn.close()
	require.ErrorIs(t, turn.finish(context.Background()), context.DeadlineExceeded)
}
