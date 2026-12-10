package claudeweb

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const regressionPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aD1sAAAAASUVORK5CYII="

func TestCompatibilityOptionsAndThinkingHistoryAreAccepted(t *testing.T) {
	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":128,"thinking":{"type":"adaptive"},"output_config":{"effort":"high"},"context_management":{"edits":[]},"mcp_servers":[],"container":"previous","speed":"fast","service_tier":"auto","messages":[{"role":"user","content":"question"},{"role":"assistant","content":[{"type":"thinking","thinking":"historical reasoning","signature":"opaque"},{"type":"redacted_thinking","data":"opaque"},{"type":"text","text":"answer"}]},{"role":"user","content":"continue"}]}`)
	p, err := PrepareMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := p.Prompt(p.History)
	if err != nil || !strings.Contains(prompt.Text, "historical reasoning") || strings.Contains(prompt.Text, "opaque") {
		t.Fatalf("历史思考或签名处理不正确: %v %s", err, prompt.Text)
	}
	client := NewClient(context.Background(), "fixture", "org", func(req *http.Request) (*http.Response, error) {
		payload, _ := io.ReadAll(req.Body)
		var body map[string]any
		if err := json.Unmarshal(payload, &body); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"thinking", "output_config", "context_management", "mcp_servers", "container", "speed", "service_tier", "max_tokens"} {
			if _, exists := body[key]; exists {
				t.Fatalf("兼容字段不应发给上游: %s", key)
			}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("data: {\"type\":\"message_stop\"}\n\n"))}, nil
	})
	if _, _, err := client.SendMessage("", "chat", p.Request.Model, prompt, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestIncrementalImagesAndToolResultsKeepTheirOrder(t *testing.T) {
	raw := []byte(fmt.Sprintf(`{"model":"claude-opus-5-5","max_tokens":64,"tools":[{"name":"Read","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":%q}},{"type":"text","text":"old image"}]},{"role":"assistant","content":[{"type":"tool_use","id":"call-one","name":"Read","input":{}}]},{"role":"user","content":[{"type":"text","text":"latest instruction"},{"type":"tool_result","tool_use_id":"call-one","content":[{"type":"text","text":"receipt text"},{"type":"image","source":{"type":"url","url":"https://example.com/result.png"}}]}]}]}`, regressionPNG))
	p, err := PrepareMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := p.Prompt(p.History[2:], true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompt.Images) != 1 || prompt.Images[0] != "https://example.com/result.png" || !prompt.ForceInline {
		t.Fatalf("增量图片重复或丢失: %#v", prompt)
	}
	if strings.Index(prompt.Text, "latest instruction") > strings.Index(prompt.Text, "receipt text") || strings.Contains(prompt.Text, "old image") {
		t.Fatal("增量正文和工具回执顺序改变，或重发了历史")
	}
}

func TestWarmupUploadAndThinkingModeReuseCookieJar(t *testing.T) {
	image, err := DecodeImage("data:image/png;base64," + regressionPNG)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	var modes []any
	client := NewClient(context.Background(), "initial-session", "org", func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.Method+" "+req.URL.Path)
		key, err := req.Cookie("sessionKey")
		if err != nil {
			t.Fatal(err)
		}
		body := `{}`
		headers := make(http.Header)
		switch {
		case req.URL.Path == "/new":
			if !strings.Contains(req.Header.Get("Accept"), "text/html") || key.Value != "initial-session" {
				t.Fatal("初始化请求与来源不一致")
			}
			headers.Add("Set-Cookie", "sessionKey=rotated-session; Path=/; Secure")
		case req.URL.Path == "/api/org/upload":
			if key.Value != "rotated-session" {
				t.Fatal("上传未复用换发凭据")
			}
			reader, err := req.MultipartReader()
			if err != nil {
				t.Fatal(err)
			}
			part, err := reader.NextPart()
			if err != nil || part.FormName() != "file" || part.FileName() != "image" {
				t.Fatal("上传表单不匹配")
			}
			data, _ := io.ReadAll(part)
			if !bytes.Equal(data, image) {
				t.Fatal("上传图片改变")
			}
			body = `{"file_uuid":"uploaded-image"}`
		case req.Method == http.MethodPut:
			var payload struct {
				Settings map[string]any `json:"settings"`
			}
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			modes = append(modes, payload.Settings["paprika_mode"])
		default:
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["model"] != "claude-opus-5-5" {
				t.Fatal("思考别名没有还原基础模型")
			}
			body = fmt.Sprintf(`{"uuid":%q}`, payload["uuid"])
		}
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if err := client.WarmUp(); err != nil {
		t.Fatal(err)
	}
	files, err := client.UploadFile([][]byte{image})
	if err != nil || len(files) != 1 || files[0] != "uploaded-image" {
		t.Fatalf("上传失败: %v %v", files, err)
	}
	for _, think := range []bool{true, false} {
		if _, err := client.CreateConversation("claude-opus-5-5", think); err != nil {
			t.Fatal(err)
		}
	}
	if len(modes) != 2 || modes[0] != "extended" || modes[1] != nil || len(paths) != 6 {
		t.Fatalf("思考模式未切换: %v %v", modes, paths)
	}
}

func TestHTTPAndSSEErrorsPreserveAccountPolicySignals(t *testing.T) {
	for _, item := range []struct {
		kind   string
		status int
	}{
		{"authentication_error", 401}, {"permission_error", 403}, {"rate_limit_error", 429}, {"overloaded_error", 529}, {"invalid_request_error", 400}, {"api_error", 502},
	} {
		t.Run(item.kind, func(t *testing.T) {
			body := fmt.Sprintf("data: {\"type\":\"error\",\"error\":{\"type\":%q,\"message\":\"original diagnostic\"}}\n\n", item.kind)
			err := parseCompletionSSE(strings.NewReader(body), nil)
			var upstream *CompletionError
			if !errors.As(err, &upstream) || upstream.StatusCode != item.status || upstream.UpstreamStage != "stream" || !bytes.Contains(upstream.ResponseBody, []byte("original diagnostic")) {
				t.Fatalf("流式账号错误信号丢失: %#v", err)
			}
		})
	}
	client := NewClient(context.Background(), "key", "org", func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"123"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"too many requests"}}`))}, nil
	})
	_, err := client.GetQuota()
	var upstream *CompletionError
	if !errors.As(err, &upstream) || upstream.ResponseHeaders.Get("Retry-After") != "123" || upstream.RetryAfterSeconds != 123 {
		t.Fatalf("重试响应头丢失: %v", err)
	}
	streaming := NewClient(context.Background(), "key", "org", func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "Retry-After": []string{"123"}},
			Body:       io.NopCloser(strings.NewReader("data: {\"type\":\"error\",\"error\":{\"type\":\"rate_limit_error\",\"message\":\"wait\"}}\n\n")),
		}, nil
	})
	_, _, err = streaming.SendMessage("", "conversation", "claude-opus-5-5", Prompt{Text: "question"}, nil, nil, nil)
	if !errors.As(err, &upstream) || upstream.StatusCode != http.StatusTooManyRequests ||
		upstream.ResponseHeaders.Get("Retry-After") != "123" || upstream.RetryAfterSeconds != 123 ||
		!bytes.Contains(upstream.ResponseBody, []byte("wait")) {
		t.Fatalf("流内限流信号丢失: %v", err)
	}
	broken := NewClient(context.Background(), "key", "org", func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	_, err = broken.GetQuota()
	var transport *TransportError
	if !errors.As(err, &transport) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("网络错误类别丢失")
	}
}

func TestImagesRejectMalformedAndUnsupportedData(t *testing.T) {
	for _, data := range []string{"%%%", base64.StdEncoding.EncodeToString([]byte("not an image")), "data:image/png;base64"} {
		if _, err := DecodeImage(data); err == nil {
			t.Fatal("接受了不可上传的图片")
		}
	}
}

func TestCachePercentSplitsAfterTwoRegularTokens(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"system": []any{map[string]any{"type": "text", "text": strings.Repeat("cached system ", 3000), "cache_control": map[string]any{"type": "ephemeral", "ttl": "1h"}}}, "messages": []any{map[string]any{"role": "user", "content": "continue"}}})
	for _, percent := range []float64{0, 70, 80, 90, 95, 100} {
		t.Run(fmt.Sprint(percent), func(t *testing.T) {
			for round, wantRead := range []int{0, int(1000 * percent / 100)} {
				usage := TextUsage{InputTokens: 1002, OutputTokens: 13}
				MeasurePromptCache(raw, &usage, round > 0, percent)
				wantCreate := 1000 - wantRead
				if usage.InputTokens != 1002 || usage.OutputTokens != 13 || usage.CacheReadInputTokens != wantRead || usage.CacheCreationInputTokens != wantCreate || usage.CacheCreation1hTokens != wantCreate || usage.CacheCreation5mTokens != 0 || usage.CacheUsageSource != "simulated" {
					t.Fatalf("读取应为 %d，1h 创建应为 %d，实际用量 %+v", wantRead, wantCreate, usage)
				}
			}
		})
	}
}

func TestCacheWithoutBreakpointsAndSmallInputs(t *testing.T) {
	raw := json.RawMessage(`{"messages":[{"role":"user","content":"Hello"}]}`)
	for _, total := range []int{0, 1, 2, 3, 1000} {
		usage := TextUsage{InputTokens: total}
		MeasurePromptCache(raw, &usage, false, 95)
		wantCreate := max(0, total-2)
		if usage.InputTokens != total || usage.CacheReadInputTokens != 0 || usage.CacheCreation1hTokens != 0 || usage.CacheCreation5mTokens != wantCreate || usage.CacheCreationInputTokens != wantCreate {
			t.Fatalf("原始输入 %d，无断点时 5m 创建应为 %d，实际 %+v", total, wantCreate, usage)
		}
	}
}

type stalledCompletionBody struct {
	closed chan struct{}
	once   sync.Once
}

func (b *stalledCompletionBody) Read([]byte) (int, error) { <-b.closed; return 0, io.ErrClosedPipe }
func (b *stalledCompletionBody) Close() error             { b.once.Do(func() { close(b.closed) }); return nil }

func TestCompletionIdleTimeoutPreservesConfiguredPolicySignal(t *testing.T) {
	body := &stalledCompletionBody{closed: make(chan struct{})}
	client := NewClient(context.Background(), "fixture", "org", func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: body}, nil
	})
	timeout := 20 * time.Millisecond
	status, record, err := client.SendMessage("", "conversation", "model", Prompt{Text: "hello", IdleTimeout: &timeout}, nil, nil, nil)
	if status != 504 || !errors.Is(err, ErrStreamIdleTimeout) || record == nil || record.Success {
		t.Fatalf("流超时未保留策略信号: status=%d err=%v", status, err)
	}
}

func TestPDFAndStopSequenceOnMessagesWire(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj <</Type/Catalog>> endobj\n%%EOF")
	encoded := base64.StdEncoding.EncodeToString(pdf)
	raw := fmt.Sprintf(`{"model":"claude-opus-5-5","max_tokens":100,"stop_sequences":["STOP"],"messages":[{"role":"user","content":[{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"%s"}},{"type":"text","text":"summarize"}]}]}`, encoded)
	prepared, err := PrepareMessages([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := prepared.Prompt(prepared.History)
	if err != nil || len(prompt.Documents) != 1 {
		t.Fatalf("PDF missing: %v", err)
	}
	client := NewClient(context.Background(), "fixture", "org", func(req *http.Request) (*http.Response, error) {
		var resp string
		if strings.HasSuffix(req.URL.Path, "/upload") {
			r, err := req.MultipartReader()
			if err != nil {
				t.Fatal(err)
			}
			part, err := r.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(part)
			if err != nil || part.FileName() != "document.pdf" || !bytes.Equal(pdf, data) {
				t.Fatal("PDF multipart changed")
			}
			resp = `{"file_uuid":"pdf-1"}`
		} else {
			var b struct {
				Files []string        `json:"files"`
				Stop  json.RawMessage `json:"stop_sequences"`
			}
			if err := json.NewDecoder(req.Body).Decode(&b); err != nil || len(b.Files) != 1 || b.Files[0] != "pdf-1" || b.Stop != nil {
				t.Fatalf("completion file or stop mismatch: %v", err)
			}
			resp = webFixSSE("BeforeSTOPafter", "assistant", "parent", "end_turn")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(resp))}, nil
	})
	if _, err := client.UploadPDF(base64.StdEncoding.EncodeToString([]byte("not a PDF"))); err == nil {
		t.Fatal("malformed PDF accepted")
	}
	id, err := client.UploadPDF(prompt.Documents[0].Data)
	if err != nil {
		t.Fatal(err)
	}
	filter := NewOutputFilter(prompt.Stop, prompt.MaxTokens)
	var visible strings.Builder
	_, _, err = client.SendMessage("", "chat", "claude-opus-5-5", prompt, nil, []string{id}, func(text string) { visible.WriteString(filter.Push(text, false)) })
	visible.WriteString(filter.Push("", true))
	if err != nil || visible.String() != "Before" || filter.MatchedStop() != "STOP" {
		t.Fatalf("stop mismatch: %v %q", err, visible.String())
	}
	next, err := prepared.Prompt(nil, true, true)
	if err != nil || len(next.Documents) != 0 {
		t.Fatal("historical document uploaded twice")
	}
}

func TestOutputFormatContract(t *testing.T) {
	const format = `{"type":"json_schema","schema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}}`
	for _, option := range []string{`"output_config":{"format":` + format + `}`, `"output_format":` + format} {
		raw := []byte(`{"max_tokens":128,"messages":[{"role":"user","content":"check"}],` + option + `}`)
		p, err := PrepareMessages(raw)
		if err != nil {
			t.Fatal(err)
		}
		prompt, err := p.Prompt(p.History, true, true)
		if err != nil || !strings.Contains(prompt.Text, `"required":["ok"]`) {
			t.Fatalf("missing schema: %v", err)
		}
		if _, _, err := p.DecodeOutput(`{"ok":true}`); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{`{}`, `{"ok":"true"}`, `{"ok":true}{}`, `broken`} {
			if _, _, err := p.DecodeOutput(bad); err == nil {
				t.Errorf("accepted %s", bad)
			}
		}
		if !strings.Contains(p.RecoveryInstruction(nil, 0), `"required":["ok"]`) {
			t.Error("missing correction schema")
		}
	}
}
