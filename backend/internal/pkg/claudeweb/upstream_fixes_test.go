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
	for _, model := range []string{"claude-haiku-5-5", "claude-sonnet-4-6", "claude-sonnet-5", "claude-sonnet-5-thinking", "claude-sonnet-5-5"} {
		if !errors.Is(ValidateParameters(model, Prompt{Temperature: &zero}), ErrUnsupportedWebParameter) {
			t.Errorf("已证实拒绝 temperature 的模型未拦截：%s", model)
		}
	}
	if ValidateParameters("claude-opus-5-5", Prompt{Temperature: &zero}) != nil || !errors.Is(ValidateParameters("claude-opus-5-5", Prompt{Stop: []string{"stop"}}), ErrUnsupportedWebParameter) {
		t.Fatal("参数预检扩大了温度限制或遗漏已证实的停止序列限制")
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
