package claudeweb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

type Message struct {
	Role       string
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	receipt    *anthropicReceipt
}

type outputFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

type MessagesRequest struct {
	OutputConfig struct {
		Format *outputFormat `json:"format"`
		Effort string        `json:"effort"`
	} `json:"output_config"`
	Thinking struct {
		Type string `json:"type"`
	} `json:"thinking"`
	OutputFormat *outputFormat     `json:"output_format"`
	Model        string            `json:"model"`
	Messages     []json.RawMessage `json:"messages"`
	System       json.RawMessage   `json:"system"`
	Tools        []map[string]any  `json:"tools"`
	ToolChoice   json.RawMessage   `json:"tool_choice"`
	MaxTokens    int               `json:"max_tokens"`
	Temperature  *float64          `json:"temperature"`
	TopP         *float64          `json:"top_p"`
	Stop         []string          `json:"stop_sequences"`
	Stream       bool              `json:"stream"`
}

type PreparedMessages struct {
	ResponseSchema      *localSchema
	formatInstruction   string
	Request             MessagesRequest
	Raw                 json.RawMessage
	History             []json.RawMessage
	Messages            []Message
	System              string
	TurnEffort          string
	Schemas             map[string]*localSchema
	HasPendingToolCalls bool
	receipts            map[receiptPosition]string
}

// CanonicalMessage 将字符串正文与等价 text 块统一，保持工具 ID、正文与顺序。
func CanonicalMessage(raw json.RawMessage) (json.RawMessage, error) {
	var message map[string]any
	if err := json.Unmarshal(raw, &message); err != nil {
		return nil, err
	}
	if content, ok := message["content"].(string); ok {
		message["content"] = []any{map[string]any{"type": "text", "text": content}}
	}
	cleanContentCacheControls(message["content"])
	return json.Marshal(message)
}

func cleanContentCacheControls(value any) {
	blocks, ok := value.([]any)
	if !ok {
		return
	}
	for _, item := range blocks {
		block, ok := item.(map[string]any)
		if !ok {
			continue
		}
		delete(block, "cache_control")
		if block["type"] == "tool_result" {
			cleanContentCacheControls(block["content"])
		}
	}
}

func textContent(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return "", errors.New("正文需要是文本或文本块")
	}
	var parts []string
	for _, block := range blocks {
		if block.Type != "text" {
			return "", fmt.Errorf("Web 暂不支持 %s 内容块", block.Type)
		}
		parts = append(parts, block.Text)
	}
	return strings.Join(parts, "\n"), nil
}

func PrepareMessages(raw []byte) (*PreparedMessages, error) {
	p := &PreparedMessages{Raw: append([]byte(nil), raw...), Schemas: make(map[string]*localSchema)}
	if err := json.Unmarshal(raw, &p.Request); err != nil {
		return nil, errors.New("请求 JSON 无法读取")
	}
	if len(p.Request.Messages) == 0 || p.Request.MaxTokens <= 0 {
		return nil, errors.New("请提供 messages 和正整数 max_tokens")
	}
	// 与来源适配器保持一致：兼容层参数不直接发给上游，也不额外拒绝客户端请求。
	var err error
	p.System, err = textContent(p.Request.System)
	if err != nil {
		return nil, err
	}
	format := p.Request.OutputConfig.Format
	if format == nil {
		format = p.Request.OutputFormat
	}
	if format != nil {
		if format.Type != "json_schema" || len(format.Schema) == 0 || format.Schema[0] != '{' {
			return nil, &RequestError{Message: "The output format must specify a JSON Schema object."}
		}
		p.ResponseSchema, err = compileLocalSchema("response.json", format.Schema)
		if err != nil {
			return nil, &RequestError{Message: "Invalid response JSON Schema. Use local references only.", Cause: err}
		}
		compact := new(bytes.Buffer)
		_ = json.Compact(compact, format.Schema)
		p.formatInstruction = "Return the final answer as exactly one JSON value matching this schema, without Markdown fences or commentary: " + compact.String()
	}
	calls := map[string]bool{}
	for messageIndex, rawMessage := range p.Request.Messages {
		var m struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(rawMessage, &m) != nil || (m.Role != "user" && m.Role != "assistant" && m.Role != "system") {
			return nil, errors.New("消息角色或内容无法读取")
		}
		canonical, err := CanonicalMessage(rawMessage)
		if err != nil {
			return nil, err
		}
		p.History = append(p.History, canonical)
		if m.Role == "system" {
			// Claude Code 会在轮次中追加系统指令，保留原位置，不挪到会话开头。
			if effort := strings.TrimSpace(gjson.GetBytes(rawMessage, "output_config.effort").Str); effort != "" {
				p.TurnEffort = effort
			}
			text, err := textContent(m.Content)
			if err != nil {
				return nil, err
			}
			if text != "" {
				p.Messages = append(p.Messages, Message{Role: m.Role, Content: text})
			}
			continue
		}
		var text string
		if json.Unmarshal(m.Content, &text) == nil {
			p.Messages = append(p.Messages, Message{Role: m.Role, Content: text})
			continue
		}
		var blocks []map[string]any
		if json.Unmarshal(m.Content, &blocks) != nil {
			return nil, errors.New("消息正文无法读取")
		}
		message := Message{Role: m.Role}
		var toolResults []Message
		for _, block := range blocks {
			typ, _ := block["type"].(string)
			switch typ {
			case "text":
				value, ok := block["text"].(string)
				if !ok {
					return nil, errors.New("text 内容需要是字符串")
				}
				message.Content += value + "\n"
			case "thinking":
				if value, ok := block["thinking"].(string); ok {
					message.Content += value + "\n"
				}
			case "redacted_thinking":
				// 不把不透明签名或加密思考伪装成可见文本。
			case "document":
				if _, err := pdfSource(block); err != nil {
					return nil, err
				}
			case "image":
				if _, err := imageSource(block); err != nil {
					return nil, err
				}
			case "tool_use":
				id, _ := block["id"].(string)
				name, _ := block["name"].(string)
				input, ok := block["input"].(map[string]any)
				if m.Role != "assistant" || id == "" || name == "" || !ok || calls[id] {
					return nil, errors.New("工具调用 ID、名称或参数不完整")
				}
				calls[id] = true
				message.ToolCalls = append(message.ToolCalls, ToolCall{ID: id, Name: name, Arguments: argsJSON(input)})
			case "tool_result":
				id, _ := block["tool_use_id"].(string)
				if m.Role != "user" || !calls[id] {
					return nil, errors.New("工具结果没有匹配的工具调用 ID")
				}
				delete(calls, id)
				value, _ := json.Marshal(block["content"])
				content, _, err := toolResultContent(value)
				if err != nil {
					return nil, err
				}
				toolResults = append(toolResults, Message{Role: "tool", Content: content, ToolCallID: id, receipt: messageReceipt(block, messageIndex)})
			default:
				return nil, fmt.Errorf("Web 暂不支持 %s 内容块", typ)
			}
		}
		if message.Content != "" || len(message.ToolCalls) > 0 {
			p.Messages = append(p.Messages, message)
		}
		p.Messages = append(p.Messages, toolResults...)
	}
	for _, tool := range p.Request.Tools {
		if typ, ok := tool["type"].(string); ok && typ != "" && typ != "custom" {
			return nil, errors.New("Web 目前只支持客户端声明的工具")
		}
		name, _ := tool["name"].(string)
		schema, ok := tool["input_schema"].(map[string]any)
		if name == "" || !ok || p.Schemas[name] != nil {
			return nil, errors.New("工具名称重复或缺少 input_schema")
		}
		encoded, _ := json.Marshal(schema)
		compiled, err := compileLocalSchema("tool.json", encoded)
		if err != nil {
			return nil, &RequestError{Message: fmt.Sprintf("Invalid input_schema for tool %q. Check the schema and use local references only.", name), Cause: err}
		}
		p.Schemas[name] = compiled
	}
	p.HasPendingToolCalls = len(calls) != 0
	p.receipts = linkAnthropicReceipts(p.Messages)
	return p, nil
}

func (p *PreparedMessages) validateFinalText(text string) error {
	if strings.TrimSpace(text) == "" {
		return ErrEmptyOutput
	}
	if p.ResponseSchema == nil {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF || p.ResponseSchema.Validate(value) != nil {
		return errors.New("response does not match the requested JSON schema")
	}
	return nil
}

func (p *PreparedMessages) Prompt(messages []json.RawMessage, inheritConfig ...bool) (Prompt, error) {
	inherit := len(inheritConfig) > 0 && inheritConfig[0]
	knownParent := inherit || len(inheritConfig) > 1 && inheritConfig[1]
	logical := []Message{}
	var images []string
	var documents []PDFSource
	if !knownParent {
		logical = append(logical, Message{Role: "system", Content: p.System})
	}
	offset := len(p.History) - len(messages)
	for messageIndex, raw := range messages {
		var message struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			return Prompt{}, err
		}
		var text string
		if json.Unmarshal(message.Content, &text) == nil {
			logical = append(logical, Message{Role: message.Role, Content: text})
			continue
		}
		var blocks []map[string]any
		if err := json.Unmarshal(message.Content, &blocks); err != nil {
			return Prompt{}, err
		}
		normalized := Message{Role: message.Role}
		var results []Message
		for _, block := range blocks {
			switch block["type"] {
			case "text":
				value, _ := block["text"].(string)
				normalized.Content += value + "\n"
			case "thinking":
				value, _ := block["thinking"].(string)
				normalized.Content += value + "\n"
			case "redacted_thinking":
			case "document":
				data, err := pdfSource(block)
				if err != nil {
					return Prompt{}, err
				}
				documents = append(documents, data)
			case "image":
				source, err := imageSource(block)
				if err != nil {
					return Prompt{}, err
				}
				images = append(images, source)
			case "tool_use":
				id, _ := block["id"].(string)
				name, _ := block["name"].(string)
				args, _ := block["input"].(map[string]any)
				normalized.ToolCalls = append(normalized.ToolCalls, ToolCall{ID: id, Name: name, Arguments: argsJSON(args)})
			case "tool_result":
				id, _ := block["tool_use_id"].(string)
				encoded, _ := json.Marshal(block["content"])
				content, resultImages, err := toolResultContent(encoded)
				if err != nil {
					return Prompt{}, err
				}
				receipt := messageReceipt(block, offset+messageIndex)
				receipt.Name = p.receipts[receiptPosition{offset + messageIndex, id}]
				images = append(images, resultImages...)
				results = append(results, Message{Role: "tool", ToolCallID: id, Content: content, receipt: receipt})
			}
		}
		if normalized.Content != "" || len(normalized.ToolCalls) > 0 {
			logical = append(logical, normalized)
		}
		logical = append(logical, results...)
	}
	prompt := Prompt{RawRequest: p.Raw, MaxTokens: p.Request.MaxTokens, Temperature: p.Request.Temperature, TopP: p.Request.TopP, Stop: p.Request.Stop, HideThinking: true}
	prompt.Images = images
	prompt.Documents = documents
	prompt.ForceInline = len(p.Request.Tools) > 0
	if len(p.Request.Tools) > 0 {
		parallel := true
		var choice struct {
			Disable bool `json:"disable_parallel_tool_use"`
		}
		_ = json.Unmarshal(p.Request.ToolChoice, &choice)
		parallel = !choice.Disable
		if inherit {
			prompt.Text = formatToolMessages("Use the tools defined earlier in this branch. Return one <tool_calls> or <final_answer> block.", logical, parallel)
		} else {
			prompt.Text = buildToolPrompt(logical, p.Request.Tools, parallel).Text
		}
		prompt.Text += toolChoiceInstruction(p.Request.ToolChoice)
		if inherit && len(p.Request.ToolChoice) == 0 {
			prompt.Text += "\nChoose a tool only if needed for this turn."
		}
		prompt.BashReceiptCount = bashReceiptEvidence(p.Messages, p.Request.Tools, p.Request.ToolChoice)
	} else {
		parts := []string{"No external tools are available for this turn. Return only the next assistant response as plain text."}
		for _, m := range logical {
			// 压缩后客户端可能不再声明之前使用的工具。保留历史调用与回执，不把它们重新列为本轮可用工具。
			switch {
			case len(m.ToolCalls) > 0:
				parts = appendAssistant(parts, m, true)
			case m.Role == "tool" && m.receipt != nil:
				parts = append(parts, "Client tool receipt: "+string(mustJSON(m.receipt)), "<tool_result_json>"+string(mustJSON(m.Content))+"</tool_result_json>")
			default:
				parts = append(parts, fmt.Sprintf("<%s>\n%s\n</%s>", m.Role, m.Content, m.Role))
			}
		}
		prompt.Text = strings.Join(parts, "\n\n")
	}
	if p.ResponseSchema != nil {
		prompt.Text += "\n" + p.formatInstruction
	}
	return prompt, nil
}

func toolResultContent(raw json.RawMessage) (string, []string, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil || len(raw) == 0 || string(raw) == "null" {
		return text, nil, nil
	}
	var blocks []map[string]any
	if json.Unmarshal(raw, &blocks) != nil {
		return "", nil, &RequestError{Message: "Tool result content must be text or content blocks."}
	}
	var parts, images []string
	for _, block := range blocks {
		switch block["type"] {
		case "text":
			value, ok := block["text"].(string)
			if !ok {
				return "", nil, &RequestError{Message: "Text content must be a string."}
			}
			parts = append(parts, value)
		case "image":
			source, err := imageSource(block)
			if err != nil {
				return "", nil, err
			}
			images = append(images, source)
		default:
			return "", nil, &RequestError{Message: "Unsupported tool result content type."}
		}
	}
	return strings.Join(parts, "\n"), images, nil
}

// DecodeOutput 使用合并的工具协议并校验完整 Schema，输出 ID 只生成一次供重放。
func (p *PreparedMessages) DecodeOutput(text string) ([]map[string]any, string, error) {
	if len(p.Request.Tools) == 0 {
		if err := p.ValidateOutput(text); err != nil {
			return nil, "", err
		}
		return []map[string]any{{"type": "text", "text": text}}, "end_turn", nil
	}
	parsed, err := p.validateTaggedOutput(text)
	if err != nil {
		return nil, "", err
	}
	blocks := []map[string]any{}
	for _, call := range parsed.ToolCalls {
		blocks = append(blocks, map[string]any{"type": "tool_use", "id": "toolu_" + strings.ReplaceAll(uuid.NewString(), "-", ""), "name": call.Name, "input": call.Arguments})
	}
	if len(blocks) > 0 {
		return blocks, "tool_use", nil
	}
	if !parsed.HasFinal || strings.TrimSpace(parsed.FinalAnswer) == "" {
		return nil, "", ErrEmptyOutput
	}
	return []map[string]any{{"type": "text", "text": parsed.FinalAnswer}}, "end_turn", nil
}

var ErrEmptyOutput = errors.New("网页本轮尚未返回正文")
var ErrIncompleteToolOutput = errors.New("网页返回的工具协议不完整，请检查本轮状态")

type ToolSchemaError struct {
	Name   string
	Schema map[string]any
}

const ToolArgumentsSchemaMismatch = "网页工具参数不符合本轮声明："

func (e *ToolSchemaError) Error() string {
	if e.Schema == nil {
		return "网页返回了本轮未声明的工具：" + e.Name
	}
	return ToolArgumentsSchemaMismatch + e.Name
}

// 两种回复格式必须经过同一个选择器；强制调用工具时也不能提前把最终正文刷给客户端。
func (p *PreparedMessages) allowsToolOutput(calls []TaggedToolCall) bool {
	var choice struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
		Single bool `json:"disable_parallel_tool_use"`
	}
	if len(p.Request.ToolChoice) > 0 && json.Unmarshal(p.Request.ToolChoice, &choice) != nil {
		if json.Unmarshal(p.Request.ToolChoice, &choice.Type) != nil {
			return false
		}
	}
	if choice.Single && len(calls) > 1 {
		return false
	}
	switch choice.Type {
	case "", "auto":
		return true
	case "none":
		return len(calls) == 0
	case "any", "required":
		return len(calls) > 0
	case "tool", "function":
		name := choice.Name
		if choice.Type == "function" && choice.Function.Name != "" {
			name = choice.Function.Name
		}
		if name == "" || len(calls) == 0 {
			return false
		}
		for _, call := range calls {
			if call.Name != name {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// AllowsFinalAnswer 表示本轮允许不调用工具、直接交付正文。
func (p *PreparedMessages) AllowsFinalAnswer() bool { return p.allowsToolOutput(nil) }

func (p *PreparedMessages) validateTaggedOutput(text string) (TaggedOutput, error) {
	parsed, err := ParseTaggedOutput(text)
	if err != nil {
		// 有些完整工具调用前会有一句进度说明。只接收另起一行且唯一、闭合的终止块，不执行正文中的示例。
		if block, ok := prefacedWebToolBlock(text); ok {
			parsed, err = ParseTaggedOutput(block)
		}
	}
	if err != nil || !p.allowsToolOutput(parsed.ToolCalls) {
		return parsed, ErrIncompleteToolOutput
	}
	for _, call := range parsed.ToolCalls {
		schema := p.Schemas[call.Name]
		if schema == nil || schema.Validate(call.Arguments) != nil {
			var definition map[string]any
			for _, tool := range p.Request.Tools {
				if tool["name"] == call.Name {
					definition, _ = tool["input_schema"].(map[string]any)
				}
			}
			return parsed, &ToolSchemaError{Name: call.Name, Schema: definition}
		}
	}
	if len(parsed.ToolCalls) == 0 {
		if !parsed.HasFinal {
			return parsed, ErrEmptyOutput
		}
		return parsed, p.validateFinalText(parsed.FinalAnswer)
	}
	return parsed, nil
}

// ValidateOutput 不分配工具 ID，校验、首次交付和重放不能各自生成一套标识。
func (p *PreparedMessages) ValidateOutput(text string) error {
	if len(p.Request.Tools) == 0 {
		return p.validateFinalText(text)
	}
	_, err := p.validateTaggedOutput(text)
	return err
}

// FinalAnswerPreview 只输出可交付的正文。工具参数仍由完整 Schema 校验，首尾空白与完整解码保持一致。
type FinalAnswerPreview struct {
	parser       TaggedStreamParser
	whitespace   strings.Builder
	started      bool
	checkReceipt bool
	prefix       strings.Builder
	prefixRunes  int
	blocked      bool
}

func NewFinalAnswerPreview(checkReceipt bool) *FinalAnswerPreview {
	return &FinalAnswerPreview{parser: TaggedStreamParser{textMode: BlockText, finalOnly: true}, checkReceipt: checkReceipt}
}

func (p *FinalAnswerPreview) Push(chunk string) string {
	if p.blocked {
		return ""
	}
	events, _ := p.parser.Feed(chunk)
	var out strings.Builder
	for _, e := range events {
		if e.Type != EventBlockDelta || e.BlockType != BlockText {
			continue
		}
		text := e.Text
		if !p.started {
			text = strings.TrimLeftFunc(text, unicode.IsSpace)
		}
		solid := strings.TrimRightFunc(text, unicode.IsSpace)
		if solid != "" {
			p.started = true
			out.WriteString(p.whitespace.String())
			p.whitespace.Reset()
			out.WriteString(solid)
		}
		p.whitespace.WriteString(text[len(solid):])
	}
	text := out.String()
	if !p.checkReceipt {
		return text
	}
	// Bash 回执的纠错只检查正文开头 256 个字符；其余内容可以边读边发。
	tail := text
	for len(tail) > 0 && p.prefixRunes < 256 {
		_, n := utf8.DecodeRuneInString(tail)
		p.prefix.WriteString(tail[:n])
		tail = tail[n:]
		p.prefixRunes++
	}
	if p.prefixRunes < 256 && !p.parser.terminalClosed {
		return ""
	}
	p.checkReceipt = false
	p.blocked = misattributesBashFailure(p.prefix.String())
	if p.blocked {
		return ""
	}
	return p.prefix.String() + tail
}

func (p *PreparedMessages) ValidateSummary(text string) error {
	if len(p.Request.Tools) == 0 {
		return p.ValidateOutput(text)
	}
	result, err := p.validateTaggedOutput(text)
	if err != nil {
		return err
	}
	if len(result.ToolCalls) != 0 {
		return errors.New("压缩摘要不能包含工具调用")
	}
	return nil
}

func (p *PreparedMessages) MisattributesBashFailure(text string, receipts int) bool {
	if receipts <= 0 {
		return false
	}
	parsed, err := p.validateTaggedOutput(text)
	if err != nil || len(parsed.ToolCalls) > 0 {
		return false
	}
	prefix := []rune(parsed.FinalAnswer)
	if len(prefix) > 256 {
		prefix = prefix[:256]
	}
	return misattributesBashFailure(string(prefix))
}

func (p *PreparedMessages) RecoveryInstruction(validation error, receipts int) string {
	if len(p.Request.Tools) == 0 {
		if p.ResponseSchema != nil {
			return p.formatInstruction
		}
		return "Complete the pending latest user request. Return only the final answer, without thinking tags, internal reasoning, or a plan to answer later."
	}
	instruction := "Complete the pending latest user request. Return exactly one terminal block: <tool_calls> with valid JSON and declared tools, or <final_answer>. Do not output thinking or fabricate tool results."
	if errors.Is(validation, ErrEmptyOutput) {
		instruction += " The previous final answer was empty. Put a concrete answer to the latest user message inside <final_answer>...</final_answer>. If a declared tool is needed, return that call instead."
	}
	if receipts > 0 {
		instruction += fmt.Sprintf("\n本次用户指令后客户端已经回传 %d 次 Bash 调用结果。以匹配的回执判断本次执行情况；历史助手提到的工具缺失不能作为本轮回执。遵守审批和暂停要求；已经执行或状态不明的写操作不要重复下发。", receipts)
	}
	var invalid *ToolSchemaError
	if errors.As(validation, &invalid) {
		if invalid.Schema != nil {
			instruction += fmt.Sprintf("\n工具 %q 的参数须符合此 JSON Schema：%s", invalid.Name, mustJSON(invalid.Schema))
			instruction += "\nCorrect the argument structure to match the schema. Preserve the intended values and do not invent tool results."
		} else {
			names := make([]string, 0, len(p.Request.Tools))
			for _, tool := range p.Request.Tools {
				name, _ := tool["name"].(string)
				names = append(names, name)
			}
			instruction += fmt.Sprintf("\nTool %q is unavailable. The only tool names declared for this turn are %s. Use the exact name and its declared schema.", invalid.Name, mustJSON(names))
		}
		instruction += toolChoiceInstruction(p.Request.ToolChoice)
	}
	if p.ResponseSchema != nil {
		instruction += "\n" + p.formatInstruction
	}
	return instruction
}
