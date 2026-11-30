package claudeweb

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"math"
	"strings"
)

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

func buildToolPrompt(messages []Message, tools []map[string]any, parallel bool) Prompt {
	// 持续网页会话会保留旧目录，本轮目录必须明确替换先前可用工具，不能累加。
	prefix := FormatTaggedPrompt(tools, parallel) + "\nThe tool list above is the complete set available for this turn and replaces every earlier tool list. Call only tools declared in this current list."
	return Prompt{Text: formatToolMessages(prefix, messages, parallel)}
}

// formatToolMessages 将本轮消息追加到工具说明后，保留工具调用与结果之间的对应关系。
func formatToolMessages(prefix string, messages []Message, parallel bool) string {
	parts := []string{prefix}
	hasReceipt := false
	for _, message := range messages {
		switch message.Role {
		case "system":
			if message.Content != "" {
				parts = append(parts, "System："+message.Content)
			}
		case "user":
			if message.Content != "" {
				parts = append(parts, "**User**: "+message.Content)
			}
		case "assistant":
			parts = appendAssistant(parts, message, parallel)
		case "tool":
			result, _ := json.Marshal(message.Content)
			if message.receipt != nil {
				hasReceipt = true
				parts = append(parts, "Client tool receipt: "+string(mustJSON(message.receipt)))
				parts = append(parts, fmt.Sprintf("<tool_result_json>%s</tool_result_json>", result))
				continue
			}
			parts = append(parts, fmt.Sprintf("Verbatim JSON-string result from tool call_id=%s:\n<tool_result_json>%s</tool_result_json>", message.ToolCallID, result))
		}
	}
	if hasReceipt {
		parts = append(parts, "客户端回执只记录对应调用：is_error 为 true 表示客户端报告错误，false 表示未报告工具错误，省略表示未提供状态。业务结果以该次输出为准。根据当前工具列表、最近的相关回执及用户最新要求行动；仍有获准的待办时，使用所需工具继续。报告工具不可用应有当前证据。遵守暂停、审批和权限决定，避免重复执行已完成的操作。")
	}
	return strings.Join(parts, "\n\n")
}

func toolChoiceInstruction(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var choice any
	if json.Unmarshal(raw, &choice) != nil {
		return ""
	}
	if value, ok := choice.(string); ok {
		switch value {
		case "none":
			return "\n\nTool choice: do NOT emit <tool_calls> for this turn. Answer with <final_answer> only."
		case "required", "any":
			return "\n\nTool choice: you MUST call at least one tool in this turn. Emit <tool_calls> (not <final_answer>)."
		}
	}
	if value, ok := choice.(map[string]any); ok {
		switch value["type"] {
		case "none":
			return "\n\nTool choice: do NOT emit <tool_calls> for this turn. Answer with <final_answer> only."
		case "required", "any":
			return "\n\nTool choice: you MUST call at least one tool in this turn. Emit <tool_calls> (not <final_answer>)."
		}
		name, _ := value["name"].(string)
		if fn, ok := value["function"].(map[string]any); ok {
			name, _ = fn["name"].(string)
		}
		if name != "" {
			return "\n\nTool choice: you MUST call the tool named \"" + name + "\" in this turn. Emit <tool_calls> containing that tool (not <final_answer>)."
		}
	}
	return ""
}

func appendAssistant(parts []string, message Message, parallel bool) []string {
	if len(message.ToolCalls) == 0 {
		if message.Content != "" {
			return append(parts, "**Assistant**:\n\n"+message.Content)
		}
		return parts
	}
	if message.Content != "" {
		parts = append(parts, "**Assistant**:\n\n"+message.Content)
	}
	ids := make([]string, 0, len(message.ToolCalls))
	payloads := make([]map[string]any, 0, len(message.ToolCalls))
	for _, call := range message.ToolCalls {
		if call.ID != "" {
			ids = append(ids, call.ID)
		}
		payloads = append(payloads, map[string]any{"name": call.Name, "arguments": decodeArgs(call.Arguments)})
	}
	label := "**Assistant**:"
	if len(ids) == 1 {
		label = fmt.Sprintf("**Assistant(Call ID: %s)**:", ids[0])
	} else if len(ids) > 1 {
		label = "**Assistant(Call IDs: " + strings.Join(ids, ", ") + ")**:"
	}
	payload, tag := mustJSON(payloads), "tool_calls"
	if len(payloads) == 1 && !parallel {
		payload, tag = mustJSON(payloads[0]), "tool_call"
	}
	return append(parts, label+"\n\n<"+tag+">"+string(payload)+"</"+tag+">")
}

func decodeArgs(arguments string) any {
	arguments = strings.TrimSpace(arguments)
	if arguments == "" {
		return map[string]any{}
	}
	var value any
	if json.Unmarshal([]byte(arguments), &value) != nil {
		return map[string]any{"raw": arguments}
	}
	return value
}

func mustJSON(value any) []byte { data, _ := json.Marshal(value); return data }

func formatOpenAITaggedAnswer(parsed TaggedOutput) string {
	parts := []string{}
	if parsed.Thinking != "" {
		parts = append(parts, "<think>"+parsed.Thinking+"</think>")
	}
	if parsed.FinalAnswer != "" {
		parts = append(parts, parsed.FinalAnswer)
	}
	return strings.Join(parts, "\n\n")
}

// parseTools 把 json 原文解析为 []map[string]any。
func parseTools(raw json.RawMessage) []map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var tools []map[string]any
	if err := json.Unmarshal(raw, &tools); err != nil {
		return nil
	}
	return tools
}

// allowParallel 从 parallel_tool_calls 判断是否允许并行工具调用，默认 true。
func allowParallel(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return true
	}
	return b
}

func parseStops(raw json.RawMessage) []string {
	var stops []string
	if json.Unmarshal(raw, &stops) == nil {
		return stops
	}
	var stop string
	_ = json.Unmarshal(raw, &stop)
	if stop != "" {
		return []string{stop}
	}
	return nil
}

// newToolCallID 生成 OpenAI 风格工具调用 id。
func newToolCallID() string {
	return "call_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
}

// newAnthropicToolID 生成 Anthropic 风格工具调用 id。
func newAnthropicToolID() string {
	return "toolu_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
}

// argsJSON 把工具参数序列化为紧凑 JSON 字符串。
func argsJSON(args map[string]any) string {
	if args == nil {
		return "{}"
	}
	b, err := json.Marshal(args)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func decodeMessagesToolBatch(raw string, single bool, tools map[string]map[string]any) ([]TaggedToolCall, error) {
	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		var syntax *json.SyntaxError
		// 必须是最后一个 ] 触发的错误，且只插入一个 } 就能通过标准解析。
		if single || !strings.HasSuffix(raw, "}]") || !errors.As(err, &syntax) || syntax.Offset != int64(len(raw)) ||
			json.Unmarshal([]byte(raw[:len(raw)-1]+"}]"), &payload) != nil {
			return nil, fmt.Errorf("上游工具调用的 JSON 格式不正确")
		}
	}
	var calls []TaggedToolCall
	if single {
		call, err := parseToolCallItem(payload)
		if err != nil {
			return nil, fmt.Errorf("上游工具调用缺少名称或参数结构不正确")
		}
		calls = []TaggedToolCall{call}
	} else {
		var err error
		calls, err = parseToolItems(payload)
		if err != nil {
			return nil, fmt.Errorf("上游工具调用列表为空或结构不正确")
		}
	}
	for _, call := range calls {
		schema, ok := tools[call.Name]
		if !ok {
			return nil, fmt.Errorf("上游返回了本轮未声明的工具")
		}
		if call.Arguments == nil || !matchesToolSchema(call.Arguments, schema) {
			return nil, fmt.Errorf("上游工具调用的参数缺失或类型不正确：%s", call.Name)
		}
	}
	return calls, nil
}

// matchesToolSchema 检查工具声明的必填字段和 JSON 类型，包括对象属性及数组元素。
func matchesToolSchema(value any, schema map[string]any) bool {
	if typ, ok := schema["type"].(string); ok && !matchesToolType(value, typ) {
		return false
	}
	if types, ok := schema["type"].([]any); ok {
		matched := false
		for _, typ := range types {
			if name, ok := typ.(string); ok && matchesToolType(value, name) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	switch value := value.(type) {
	case map[string]any:
		if required, ok := schema["required"].([]any); ok {
			for _, field := range required {
				if name, ok := field.(string); ok {
					if _, exists := value[name]; !exists {
						return false
					}
				}
			}
		}
		if props := mapField(schema, "properties"); props != nil {
			for name, arg := range value {
				if child := mapField(props, name); child != nil && !matchesToolSchema(arg, child) {
					return false
				}
			}
		}
	case []any:
		if items := mapField(schema, "items"); items != nil {
			for _, item := range value {
				if !matchesToolSchema(item, items) {
					return false
				}
			}
		}
	}
	return true
}

func matchesToolType(value any, typ string) bool {
	switch typ {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer", "number":
		number, ok := value.(float64)
		return ok && (typ == "number" || math.Trunc(number) == number)
	case "null":
		return value == nil
	default:
		return true
	}
}
