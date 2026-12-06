package apicompat

import (
	"strings"

	"github.com/tidwall/gjson"
)

// PartialOutputMeter 只计量已收到的输出，绝不累积正文，也不把最新用量或完整回放重复计入。
// 使用方仅在客户端中断且上游未给出终态用量时取估算值。
type PartialOutputMeter struct {
	bytes          int
	tail           int
	authoritative  bool
	geminiTerminal bool
	parts          map[outputMeterPart]outputMeterSize
}

type outputMeterPart struct {
	item, slot int64
	kind       string
}

type outputMeterSize struct{ delta, done int }

const maximumPartialOutputBytes = 4 * 1024 * 1024

func (m *PartialOutputMeter) AddText(s string) {
	m.bytes = min(maximumPartialOutputBytes, m.bytes+len(s))
}

func (m *PartialOutputMeter) addPart(key outputMeterPart, size int, complete bool) {
	if size == 0 {
		return
	}
	p, exists := m.parts[key]
	if !exists && len(m.parts) >= 1024 {
		return
	}
	if m.parts == nil {
		m.parts = make(map[outputMeterPart]outputMeterSize)
	}
	if complete {
		p.done = max(p.done, size)
	} else {
		p.delta = min(maximumPartialOutputBytes, p.delta+size)
	}
	m.parts[key] = p
}

func (m *PartialOutputMeter) ObserveOpenAI(raw string, kind string) {
	switch kind {
	case "response.completed", "response.done", "response.incomplete":
		for _, path := range []string{"response.usage.output_tokens", "usage.output_tokens"} {
			if gjson.Get(raw, path).Type == gjson.Number {
				m.authoritative = true
				return
			}
		}
		// 某些上游只在终止帧带完整输出，用较大值兜底，避免与前面的增量重复。
		m.tail = max(m.tail, countOpenAICompleteOutput(gjson.Get(raw, "response.output")))
	case "response.output_text.delta", "response.output_text.done", "response.refusal.delta", "response.refusal.done",
		"response.reasoning_summary_text.delta", "response.reasoning_summary_text.done", "response.reasoning_text.delta", "response.reasoning_text.done",
		"response.function_call_arguments.delta", "response.function_call_arguments.done", "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done",
		"response.code_interpreter_call_code.delta", "response.code_interpreter_call_code.done":
		complete := strings.HasSuffix(kind, ".done")
		label := strings.TrimSuffix(strings.TrimSuffix(kind, ".done"), ".delta")
		part := gjson.Get(raw, "content_index").Int()
		if strings.Contains(label, "summary") {
			part = gjson.Get(raw, "summary_index").Int()
		}
		data := gjson.Get(raw, "delta").String()
		if complete {
			for _, field := range []string{"text", "refusal", "arguments", "input", "code"} {
				if s := gjson.Get(raw, field).String(); s != "" {
					data = s
					break
				}
			}
		}
		m.addPart(outputMeterPart{gjson.Get(raw, "output_index").Int(), part, label}, len(data), complete)
	case "response.output_item.done":
		item := gjson.Get(raw, "item")
		index := gjson.Get(raw, "output_index").Int()
		m.observeOpenAIItem(item, index)
	case "", "chat.completion.chunk", "chat.completion":
		if count := gjson.Get(raw, "choices"); count.IsArray() && len(count.Raw) <= 4 && len(count.Array()) == 0 && gjson.Get(raw, "usage.completion_tokens").Type == gjson.Number {
			m.authoritative = true
		}
		gjson.Get(raw, "choices").ForEach(func(_, choice gjson.Result) bool {
			d := choice.Get("delta")
			if !d.Exists() {
				d = choice.Get("message")
			}
			for _, field := range []string{"content", "reasoning_content", "reasoning", "refusal"} {
				value := d.Get(field)
				if value.Type == gjson.String {
					m.AddText(value.String())
				}
			}
			m.AddText(d.Get("function_call.arguments").String())
			d.Get("tool_calls").ForEach(func(_, call gjson.Result) bool {
				m.AddText(call.Get("function.arguments").String())
				return true
			})
			return true
		})
	}
}

func (m *PartialOutputMeter) observeOpenAIItem(item gjson.Result, index int64) {
	for _, spec := range []struct{ field, kind string }{{"arguments", "function_call_arguments"}, {"input", "custom_tool_call_input"}, {"code", "code_interpreter_call_code"}} {
		m.addPart(outputMeterPart{index, 0, "response." + spec.kind}, len(item.Get(spec.field).String()), true)
	}
	slot := int64(0)
	item.Get("content").ForEach(func(_, part gjson.Result) bool {
		m.addPart(outputMeterPart{index, slot, "response.output_text"}, len(part.Get("text").String()), true)
		m.addPart(outputMeterPart{index, slot, "response.refusal"}, len(part.Get("refusal").String()), true)
		slot++
		return true
	})
}
func countOpenAICompleteOutput(v gjson.Result) int {
	total := 0
	v.ForEach(func(_, item gjson.Result) bool {
		total += len(item.Get("arguments").String()) + len(item.Get("input").String()) + len(item.Get("code").String())
		item.Get("content").ForEach(func(_, p gjson.Result) bool {
			total += len(p.Get("text").String()) + len(p.Get("refusal").String())
			return total < maximumPartialOutputBytes
		})
		return total < maximumPartialOutputBytes
	})
	return min(total, maximumPartialOutputBytes)
}

func (m *PartialOutputMeter) ObserveAnthropic(raw, kind string) {
	if kind == "" {
		kind = gjson.Get(raw, "type").String()
	}
	switch kind {
	case "message_delta":
		if gjson.Get(raw, "delta.stop_reason").Type == gjson.String && gjson.Get(raw, "usage.output_tokens").Type == gjson.Number {
			m.authoritative = true
		}
	case "content_block_delta":
		switch gjson.Get(raw, "delta.type").String() {
		case "text_delta":
			m.AddText(gjson.Get(raw, "delta.text").String())
		case "thinking_delta":
			m.AddText(gjson.Get(raw, "delta.thinking").String())
		case "input_json_delta":
			m.AddText(gjson.Get(raw, "delta.partial_json").String())
		}
	case "content_block_start":
		m.AddText(gjson.Get(raw, "content_block.text").String())
		m.AddText(gjson.Get(raw, "content_block.thinking").String())
	}
}

func (m *PartialOutputMeter) ObserveGemini(raw []byte) {
	gjson.GetBytes(raw, "candidates").ForEach(func(_, candidate gjson.Result) bool {
		m.geminiTerminal = m.geminiTerminal || candidate.Get("finishReason").String() != ""
		candidate.Get("content.parts").ForEach(func(_, part gjson.Result) bool {
			m.AddText(part.Get("text").String())
			if call := part.Get("functionCall"); call.Exists() {
				m.AddText(call.Get("name").String())
				m.AddText(call.Get("args").Raw)
			}
			m.AddText(part.Get("executableCode.code").String())
			return true
		})
		return true
	})
	if m.geminiTerminal && gjson.GetBytes(raw, "usageMetadata.candidatesTokenCount").Type == gjson.Number {
		m.authoritative = true
	}
}

func (m *PartialOutputMeter) Finish(current int, clientAborted bool) int {
	if !clientAborted || m.authoritative {
		return current
	}
	total := m.bytes
	for _, p := range m.parts {
		total = min(maximumPartialOutputBytes, total+max(p.delta, p.done))
	}
	return max(current, (max(total, m.tail)+3)/4)
}
