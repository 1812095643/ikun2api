//go:build unit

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
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func TestClaudeWebDiagnosticKeepsFullFailureAndRedactsCredentials(t *testing.T) {
	directory := t.TempDir()
	writer := newClaudeWebDiagnosticWriter(directory)
	defer writer.rotation.Close()
	service := &ClaudeWebService{diagnostics: writer}
	proxy := int64(8)
	account := &Account{ID: 42, ProxyID: &proxy}
	ctx, trace := service.startDiagnostic(context.WithValue(context.Background(), ctxkey.RequestID, "request-test"), account, "messages")
	trace.ClientRequest = trace.body()
	_, _ = trace.ClientRequest.Write([]byte(`{"model":"claude-opus-5-5","max_tokens":32,"api_key":"private-key"}`))
	key := "sk-ant-sid01-" + strings.Repeat("q", 40)
	payload := `{"error":{"type":"test_error","code":"provider_error","message":"` + strings.Repeat("detail ", 18000) + `END_DIAG","counter":9007199254740993},"sessionKey":"` + key + `"}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://claude.ai/api/organizations/org/chat_conversations/chat/completion", strings.NewReader(`{"prompt":"hello"}`))
	require.NoError(t, err)
	req.Header.Set("Cookie", "sessionKey="+key)
	req.Header.Set("Authorization", "Bearer private-key")
	response, err := claudeWebCaptureHTTP(req, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Header: http.Header{"Cf-Ray": []string{"ray-test"}, "Set-Cookie": []string{"sessionKey=" + key}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})
	require.NoError(t, err)
	returned, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, payload, string(returned))
	require.NoError(t, response.Body.Close())
	trace.finish(ctx, nil, account, errors.New("completion rejected"))
	require.Zero(t, claudeWebDiagnosticMemory.Load())
	raw, err := os.ReadFile(filepath.Join(directory, "web-errors.jsonl"))
	require.NoError(t, err)
	require.NotContains(t, string(raw), key)
	require.NotContains(t, string(raw), "private-key")
	var record claudeWebDiagnostic
	require.NoError(t, json.Unmarshal(raw, &record))
	require.Equal(t, "request-test", record.RequestID)
	require.Equal(t, proxy, *record.ProxyID)
	require.Len(t, record.Attempts, 1)
	require.Contains(t, record.Attempts[0].Response.Text, "END_DIAG")
	require.Contains(t, record.Attempts[0].Response.Text, "provider_error")
	require.Contains(t, record.Attempts[0].Response.Text, "9007199254740993")
	require.False(t, record.Attempts[0].Response.Truncated)
	require.Empty(t, record.Attempts[0].RequestHeaders.Get("Cookie"))
	require.Empty(t, record.Attempts[0].ResponseHeaders.Get("Set-Cookie"))
	require.Equal(t, "ray-test", record.Attempts[0].ResponseHeaders.Get("CF-Ray"))
}

func TestClaudeWebDiagnosticCaptureBudgetDoesNotBreakBody(t *testing.T) {
	writer := newClaudeWebDiagnosticWriter(t.TempDir())
	defer writer.rotation.Close()
	service := &ClaudeWebService{diagnostics: writer}
	account := &Account{ID: 5}
	ctx, trace := service.startDiagnostic(context.Background(), account, "quota")
	body := trace.body()
	claudeWebDiagnosticMemory.Store(claudeWebDiagnosticMemoryBytes - 20)
	t.Cleanup(func() { claudeWebDiagnosticMemory.Store(0) })
	n, err := body.Write([]byte(strings.Repeat("x", 80)))
	require.NoError(t, err)
	require.Equal(t, 80, n)
	require.Len(t, body.raw, 20)
	require.True(t, body.Truncated)
	trace.ClientRequest = body
	trace.finish(ctx, nil, account, errors.New("capture incomplete"))
	require.Equal(t, claudeWebDiagnosticMemoryBytes-20, claudeWebDiagnosticMemory.Load())
}

func TestClaudeWebDiagnosticSuccessDoesNotPersist(t *testing.T) {
	directory := t.TempDir()
	writer := newClaudeWebDiagnosticWriter(directory)
	defer writer.rotation.Close()
	service := &ClaudeWebService{diagnostics: writer}
	ctx, trace := service.startDiagnostic(context.Background(), &Account{}, "quota")
	trace.ClientRequest = trace.body()
	_, _ = trace.ClientRequest.Write([]byte("success"))
	trace.finish(ctx, nil, &Account{}, nil)
	require.NoFileExists(t, filepath.Join(directory, "web-errors.jsonl"))
	require.Zero(t, claudeWebDiagnosticMemory.Load())
}

func TestClaudeWebDiagnosticPrunesBeforeExceedingDiskBudget(t *testing.T) {
	directory := t.TempDir()
	writer := newClaudeWebDiagnosticWriter(directory)
	writer.maxBytes = 2_000_000
	writer.rotation.MaxSize = 1
	defer writer.rotation.Close()
	for index := 0; index < 9; index++ {
		require.NoError(t, writer.write(map[string]any{"id": index, "body": strings.Repeat(fmt.Sprint(index), 360000)}))
		var total int64
		files, err := os.ReadDir(directory)
		require.NoError(t, err)
		for _, file := range files {
			info, err := file.Info()
			require.NoError(t, err)
			total += info.Size()
		}
		require.LessOrEqual(t, total, writer.maxBytes)
		time.Sleep(2 * time.Millisecond)
	}
	files, err := os.ReadDir(directory)
	require.NoError(t, err)
	combined := ""
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(directory, file.Name()))
		require.NoError(t, err)
		combined += string(raw)
	}
	require.NotContains(t, combined, `"id":0`)
	require.Contains(t, combined, `"id":8`)
}

func TestClaudeWebDiagnosticStreamReadErrorAndLateClose(t *testing.T) {
	writer := newClaudeWebDiagnosticWriter(t.TempDir())
	defer writer.rotation.Close()
	service := &ClaudeWebService{diagnostics: writer}
	account := &Account{ID: 5}
	ctx, trace := service.startDiagnostic(context.Background(), account, "messages")
	req, err := http.NewRequestWithContext(ctx, "GET", "https://claude.ai/api/account", nil)
	require.NoError(t, err)
	response, err := claudeWebCaptureHTTP(req, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(io.MultiReader(strings.NewReader("data: partial\n\n"), diagnosticFailedReader{}))}, nil
	})
	require.NoError(t, err)
	data, err := io.ReadAll(response.Body)
	require.ErrorContains(t, err, "stream interrupted")
	require.Contains(t, string(data), "partial")
	require.NoError(t, response.Body.Close())
	trace.finish(ctx, nil, account, err)
	require.NoError(t, response.Body.Close())
	require.Zero(t, claudeWebDiagnosticMemory.Load())
}

type diagnosticFailedReader struct{}

func (diagnosticFailedReader) Read([]byte) (int, error) { return 0, errors.New("stream interrupted") }
