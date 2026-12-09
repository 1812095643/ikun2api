package claudeweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWebReceiptStateAndParentConfiguration(t *testing.T) {
	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":100,"system":"unique-system-config","tools":[{"name":"Bash","description":"unique-tool-description","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"run"},{"role":"assistant","content":[{"type":"tool_use","id":"one","name":"Bash","input":{}},{"type":"tool_use","id":"two","name":"Bash","input":{}},{"type":"tool_use","id":"three","name":"Bash","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"one","is_error":false,"content":"ok"},{"type":"tool_result","tool_use_id":"two","is_error":true,"content":"denied"},{"type":"tool_result","tool_use_id":"three","content":"unknown"}]}]}`)
	p, err := PrepareMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := p.Prompt(p.History)
	delta, _ := p.Prompt(p.History[2:], true, true)
	changed, _ := p.Prompt(p.History[2:], false, true)
	if !strings.Contains(full.Text, "unique-system-config") || !strings.Contains(full.Text, "unique-tool-description") {
		t.Fatal("首轮缺少系统提示或工具目录")
	}
	if strings.Contains(delta.Text, "unique-system-config") || strings.Contains(delta.Text, "unique-tool-description") || !strings.Contains(delta.Text, "tools defined earlier") {
		t.Fatal("增量续聊重复发送配置或没有引用父节点工具")
	}
	if strings.Contains(changed.Text, "unique-system-config") || !strings.Contains(changed.Text, "unique-tool-description") {
		t.Fatal("工具目录变化时丢失新目录或重复发送系统提示")
	}
	for _, prompt := range []string{full.Text, delta.Text} {
		var receipts []map[string]any
		for _, line := range strings.Split(prompt, "\n") {
			if raw, ok := strings.CutPrefix(line, "Client tool receipt: "); ok {
				var receipt map[string]any
				if err := json.Unmarshal([]byte(raw), &receipt); err != nil {
					t.Fatal(err)
				}
				receipts = append(receipts, receipt)
			}
		}
		if len(receipts) != 3 || receipts[0]["name"] != "Bash" || receipts[0]["is_error"] != false || receipts[1]["is_error"] != true {
			t.Fatalf("回执名称或显式状态丢失：%v", receipts)
		}
		if _, reported := receipts[2]["is_error"]; reported || strings.Contains(prompt, "Tool returned an error:") {
			t.Fatal("省略状态被补成成功，或原始工具结果被改写")
		}
	}
}

func TestWebParameterRejectionClassification(t *testing.T) {
	zero := 0.0
	for _, model := range []string{"claude-haiku-5-5", "claude-sonnet-4-6", "claude-sonnet-5", "claude-sonnet-5-thinking"} {
		if !errors.Is(ValidateParameters(model, Prompt{Temperature: &zero}), ErrUnsupportedWebParameter) {
			t.Errorf("已证实拒绝 temperature 的模型未拦截：%s", model)
		}
	}
	if ValidateParameters("claude-opus-5-5", Prompt{Temperature: &zero}) != nil || ValidateParameters("claude-opus-5-5", Prompt{Stop: []string{"stop"}}) != nil {
		t.Fatal("参数预检扩大了温度限制或拒绝了可在本地执行的停止序列")
	}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"type":"error","error":{"type":"invalid_request_error","message":"top_p: Extra inputs are not permitted"}}`, true},
		{`{"type":"error","error":{"type":"invalid_request_error","message":"temperature: Extra inputs are not permitted"}}`, true},
		{`{"error":{"type":"invalid_request_error","message":"top_p: Extra inputs are not permitted"}}`, false},
		{`{"type":"error","error":{"type":"api_error","message":"top_p: Extra inputs are not permitted"}}`, false},
		{`{"type":"error","error":{"type":"invalid_request_error","message":"other: Extra inputs are not permitted"}}`, false},
	} {
		if got := errors.Is(rejectedWebParameter([]byte(tc.body)), ErrUnsupportedWebParameter); got != tc.want {
			t.Errorf("结构化拒绝识别=%v，预期=%v", got, tc.want)
		}
	}
}

func webFixSSE(text, id, parent, reason string) string {
	events := []any{
		map[string]any{"type": "message_start", "message": map[string]any{"uuid": id, "parent_uuid": parent}},
		map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": text}},
		map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": reason}},
		map[string]any{"type": "message_stop"},
	}
	var wire strings.Builder
	for _, event := range events {
		raw, _ := json.Marshal(event)
		fmt.Fprintf(&wire, "data: %s\n\n", raw)
	}
	return wire.String()
}

func TestWebCorrectionPersistsParentAndIncludesFullSchema(t *testing.T) {
	p, err := PrepareMessages([]byte(`{"model":"test-model","max_tokens":100,"tools":[{"name":"Read","input_schema":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}}],"messages":[{"role":"user","content":"read"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	calls, checkpoints := 0, 0
	client := NewClient(context.Background(), "test-session", "org", func(req *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		text := `<tool_calls>[{"name":"Read","arguments":{"path":123}}]</tool_calls>`
		if calls == 2 {
			if checkpoints != 1 || body["parent_message_uuid"] != "assistant-1" || !strings.Contains(body["prompt"].(string), `"additionalProperties":false`) {
				t.Fatal("纠正先于检查点，或缺少原父节点及完整 Schema")
			}
			text = `<tool_calls>[{"name":"Read","arguments":{"path":"a"}}]</tool_calls>`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(webFixSSE(text, fmt.Sprintf("assistant-%d", calls), "human", "end_turn")))}, nil
	})
	prompt, _ := p.Prompt(p.History)
	var validation error
	prompt.OutputValid = func(text string) bool { validation = p.ValidateOutput(text); return validation == nil }
	prompt.RecoveryInstruction = func() string { return p.RecoveryInstruction(validation, 0) }
	prompt.BeforeRecovery = func(parent, text string) error {
		checkpoints++
		if parent != "assistant-1" || text == "" {
			t.Fatal("纠正检查点缺少父节点或提示词")
		}
		return nil
	}
	var output strings.Builder
	prompt.ResetOutput = output.Reset
	_, _, err = client.SendMessage("", "conversation", "test-model", prompt, nil, nil, func(text string) { output.WriteString(text) })
	if err != nil || calls != 2 || client.LastCompletion.AssistantUUID != "assistant-2" {
		t.Fatalf("纠正结果：calls=%d err=%v", calls, err)
	}
	blocks, _, err := p.DecodeOutput(output.String())
	if err != nil || len(blocks) != 1 || blocks[0]["type"] != "tool_use" {
		t.Fatalf("纠正后的工具输出仍不合法：%v %v", blocks, err)
	}
}

func TestWebUpdatePlanArgumentsAreCorrectedFromDeclaredSchema(t *testing.T) {
	p, err := PrepareMessages([]byte(`{"model":"claude-opus-5-5","max_tokens":100,"tools":[{"name":"mcp__ccd_turn__update_plan","input_schema":{"type":"object","properties":{"scope":{"type":"string"},"items":{"type":"array","items":{"type":"object","properties":{"content":{"type":"string"},"status":{"type":"string","enum":["pending","in_progress","completed"]}},"required":["content","status"],"additionalProperties":false}}},"required":["scope","items"],"additionalProperties":false}}],"messages":[{"role":"user","content":"Update the task plan."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	calls, checkpoints := 0, 0
	client := NewClient(context.Background(), "fixture-session", "fixture-org", func(req *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		text := `<tool_calls>[{"name":"mcp__ccd_turn__update_plan","arguments":{"scope":"first_task","items":["str"]}}]</tool_calls>`
		if calls == 2 {
			prompt, _ := body["prompt"].(string)
			if checkpoints != 1 || body["parent_message_uuid"] != "assistant-1" ||
				!strings.Contains(prompt, `"content"`) || !strings.Contains(prompt, `"status"`) || !strings.Contains(prompt, `"additionalProperties":false`) {
				t.Fatal("纠正请求未携带原父节点或当前工具完整 Schema")
			}
			text = `<tool_calls>[{"name":"mcp__ccd_turn__update_plan","arguments":{"scope":"first_task","items":[{"content":"Implement the fix","status":"in_progress"}]}}]</tool_calls>`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(webFixSSE(text, fmt.Sprintf("assistant-%d", calls), "human", "end_turn")))}, nil
	})
	prompt, _ := p.Prompt(p.History)
	var validation error
	prompt.OutputValid = func(text string) bool {
		validation = p.ValidateOutput(text)
		return validation == nil
	}
	prompt.RecoveryInstruction = func() string { return p.RecoveryInstruction(validation, 0) }
	prompt.BeforeRecovery = func(parent, text string) error {
		checkpoints++
		if parent != "assistant-1" || text == "" {
			t.Fatal("工具参数纠正没有持久化原助手父节点")
		}
		return nil
	}
	var output strings.Builder
	prompt.ResetOutput = output.Reset
	_, _, err = client.SendMessage("", "conversation", "claude-opus-5-5", prompt, nil, nil, func(text string) { output.WriteString(text) })
	if err != nil || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	blocks, _, err := p.DecodeOutput(output.String())
	if err != nil || len(blocks) != 1 || blocks[0]["type"] != "tool_use" {
		t.Fatalf("update_plan 参数纠正后仍不符合声明：%v %v", blocks, err)
	}
}

func TestWebRefusalAndParameterErrorsDoNotCorrect(t *testing.T) {
	for _, parameter := range []bool{false, true} {
		calls := 0
		client := NewClient(context.Background(), "test-session", "org", func(*http.Request) (*http.Response, error) {
			calls++
			status, body := 200, webFixSSE("", "assistant", "human", "refusal")
			if parameter {
				status, body = 400, `{"type":"error","error":{"type":"invalid_request_error","message":"top_p: Extra inputs are not permitted"}}`
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		_, _, err := client.SendMessage("", "conversation", "test-model", Prompt{Text: "test", HideThinking: true, OutputValid: func(string) bool { return false }}, nil, nil, nil)
		if err == nil || calls != 1 || parameter && !errors.Is(err, ErrUnsupportedWebParameter) {
			t.Fatalf("明确拒绝触发了纠正或丢失分类：parameter=%v calls=%d err=%v", parameter, calls, err)
		}
	}
}

func TestSonnetDefaultTemperatureAndOpusExplicitTemperature(t *testing.T) {
	temperature := 0.7
	for _, model := range []string{"claude-sonnet-5-5", "claude-sonnet-5-5-thinking", "claude-opus-5-5"} {
		t.Run(model, func(t *testing.T) {
			calls := 0
			client := NewClient(context.Background(), "fixture", "org", func(req *http.Request) (*http.Response, error) {
				calls++
				var body map[string]any
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				value, present := body["temperature"]
				if model == "claude-opus-5-5" {
					if value != temperature {
						t.Fatalf("温度透传不符 %v", value)
					}
				} else if present {
					t.Fatal("此模型应使用默认温度")
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(webFixSSE("OK", "a", "h", "end_turn")))}, nil
			})
			if _, _, err := client.SendMessage("", "c", model, Prompt{Text: "Hello", Temperature: &temperature}, nil, nil, nil); err != nil || calls != 1 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestInitialTextAndCompactSSEReachClientAndUsage(t *testing.T) {
	wire := `data:{"type":"message_start","message":{"uuid":"a","parent_uuid":"h"}}

data:{"type":"content_block_start","content_block":{"type":"text","text":"先学 Go"}}

data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"，再写测试。"}}

data:{"type":"content_block_stop"}

data:{"type":"message_stop"}

`
	record := &UsageRecord{}
	reader := CaptureAccountUsage(io.NopCloser(strings.NewReader(wire)), record, 20)
	var text strings.Builder
	err := parseCompletionSSEState(reader, func(s string) { text.WriteString(s) }, &CompletionState{})
	reader.Close()
	if err != nil || text.String() != "先学 Go，再写测试。" || !record.Success || record.OutputTokens != EstimateTokens(text.String()) {
		t.Fatalf("读取正文或用量不符：%q %v %+v", text.String(), err, record)
	}
}

func TestUndeclaredToolRecoveryUsesCurrentCatalog(t *testing.T) {
	p, err := PrepareMessages([]byte(`{"model":"m","max_tokens":40,"messages":[{"role":"user","content":"status"}],"tools":[{"name":"Bash","input_schema":{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	bad := `<tool_calls>[{"name":"bash_tool","arguments":{"command":"echo ok"}}]</tool_calls>`
	validation := p.ValidateOutput(bad)
	var invalid *ToolSchemaError
	if !errors.As(validation, &invalid) || invalid.Schema != nil {
		t.Fatalf("错误分类不符 %v", validation)
	}
	recovery := p.RecoveryInstruction(validation, 0)
	if !strings.Contains(recovery, `["Bash"]`) || !strings.Contains(recovery, `"bash_tool" is unavailable`) {
		t.Fatal(recovery)
	}
	if _, _, err = p.DecodeOutput(bad); err == nil {
		t.Fatal("未声明的工具不应发往客户端")
	}
	ok := strings.Replace(bad, "bash_tool", "Bash", 1)
	if _, stop, err := p.DecodeOutput(ok); err != nil || stop != "tool_use" {
		t.Fatalf("声明工具应能交付 %v", err)
	}
}
