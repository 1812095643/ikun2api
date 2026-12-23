package adminassistant

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestStrictPayload(t *testing.T) {
	req := roundRequest{Token: "round", Model: "offline", Prompt: "系统", Context: 8192, Output: 1024, Messages: []transcriptLine{{Role: "user", Text: "请求"}}}
	body := `{"model":"offline","stream":true,"max_completion_tokens":1024,"messages":[{"role":"system","content":"系统"},{"role":"user","content":"请求"}]}`
	frame := roundResult{Kind: "request", Token: "round", Body: json.RawMessage(body)}
	_, err := verifiedPayload(req, frame)
	require.NoError(t, err)
	for _, changed := range []string{strings.Replace(body, "offline", "other", 1), strings.Replace(body, "请求", "替换", 1), strings.Replace(body, "1024", "4096", 1), strings.Replace(body, "{", `{"url":"external",`, 1)} {
		frame.Body = json.RawMessage(changed)
		_, err = verifiedPayload(req, frame)
		require.ErrorIs(t, err, ErrWorker)
	}
	frame.Body = json.RawMessage(body)
	frame.Token = "wrong"
	_, err = verifiedPayload(req, frame)
	require.ErrorIs(t, err, ErrWorker)
}

// 用真实 Pi 进程核对两轮协议，站内 handler 只返回本地 SSE 样本，不使用外部模型。
func launchPi(t *testing.T) func(context.Context) (net.Conn, error) {
	t.Helper()
	dir := "../../../apps/assistant-worker"
	if _, err := os.Stat(filepath.Join(dir, "node_modules/@earendil-works/pi-ai/package.json")); err != nil {
		t.Skip("需先在 assistant-worker 安装锁定依赖")
	}
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(stop)
	path := filepath.Join(t.TempDir(), "worker.sock")
	cmd := exec.CommandContext(ctx, "node", "--max-old-space-size=128", "--disable-proto=throw", "worker.mjs")
	cmd.Dir = dir
	cmd.Env = []string{"AI_ASSISTANT_SOCKET=" + path, "SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + os.Getenv("PATH")}
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	cmd.Stderr = os.Stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { stop(); _ = cmd.Wait() })
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "ready\n", line)
	return func(callCtx context.Context) (net.Conn, error) { return testPipe(callCtx, cmd.Process.Pid, path) }
}

func TestPiOffline(t *testing.T) {
	testOffline(t, launchPi(t))
}

func TestBuiltinOffline(t *testing.T) {
	testOffline(t, dialBuiltin)
}

func testOffline(t *testing.T, dial func(context.Context) (net.Conn, error)) {
	req := roundRequest{Prompt: profile(lease{}), Tools: roundTools(lease{}), Model: "offline", Context: 16384, Output: 1024, Messages: []transcriptLine{{Role: "user", Text: "查流水"}}}
	var draft strings.Builder
	delta := func(_ context.Context, s string) error { _, err := draft.WriteString(s); return err }
	access := func(context.Context) (string, error) { return "local-only", nil }
	run := func(packet string) (roundResult, error) {
		gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, err := io.ReadAll(r.Body)
			if err != nil || r.Header.Get("Authorization") != "Bearer local-only" || r.URL.Path != "/v1/chat/completions" || strings.Contains(string(b), "round_token") {
				t.Error("请求未按站内路由转发")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"id\":\"sample\",\"model\":\"offline\",\"choices\":[{\"index\":0,%s}]}\n\ndata: [DONE]\n\n", packet)
		})
		conn, err := dial(t.Context())
		require.NoError(t, err)
		return exchange(t.Context(), conn, gateway, req, access, delta)
	}
	res, err := run(`"delta":{"role":"assistant","tool_calls":[{"index":0,"type":"function","id":"call_one","function":{"name":"admin_payment_dashboard","arguments":"{}"}}]},"finish_reason":"tool_calls"`)
	require.NoError(t, err)
	require.NotNil(t, res.Call)
	require.Equal(t, "admin_payment_dashboard", res.Call.Name)
	res.Call.ID = "call_" + uuid.NewString()
	req.Messages = append(req.Messages, transcriptLine{Role: "assistant", Call: res.Call}, transcriptLine{Role: "tool", Call: res.Call, Text: `{"paid":2}`})
	res, err = run(`"delta":{"role":"assistant","content":"已支付两笔"},"finish_reason":"stop"`)
	require.NoError(t, err)
	require.Equal(t, "已支付两笔", res.Text)
	require.Equal(t, res.Text, draft.String())
	_, err = run(`"delta":{"role":"assistant","content":"不能作为结果"},"finish_reason":"length"`)
	require.Error(t, err)
}

func TestPiCancelAndTruncation(t *testing.T) {
	testCancelAndTruncation(t, launchPi(t))
}

func TestBuiltinCancelAndTruncation(t *testing.T) {
	testCancelAndTruncation(t, dialBuiltin)
}

func testCancelAndTruncation(t *testing.T, dial func(context.Context) (net.Conn, error)) {
	req := roundRequest{Prompt: profile(lease{}), Tools: roundTools(lease{}), Model: "offline", Context: 16384, Output: 1024, Messages: []transcriptLine{{Role: "user", Text: "本地验证"}}}
	access := func(context.Context) (string, error) { return "local-only", nil }
	delta := func(context.Context, string) error { return nil }
	for _, cancelDuringRequest := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		conn, err := dial(ctx)
		require.NoError(t, err)
		var invoked bool
		gateway := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			invoked = true
			if cancelDuringRequest {
				cancel()
				<-r.Context().Done()
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: "+`{"id":"local","choices":[{"index":0,"delta":{"content":"截断内容"},"finish_reason":"stop"}]}`+"\n\n")
		})
		result, err := exchange(ctx, conn, gateway, req, access, delta)
		cancel()
		require.True(t, invoked)
		require.Error(t, err)
		require.Empty(t, result.Kind)
	}
}
