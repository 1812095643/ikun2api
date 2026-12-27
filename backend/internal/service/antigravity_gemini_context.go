package service

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/antigravity"
	"github.com/MACOS-DO/sub4api/internal/pkg/requestmodel"
	"github.com/tidwall/gjson"
)

func buildAntigravityNativeBody(account *Account, model string, body []byte) ([]byte, *antigravityClientTools, error) {
	tools := newAntigravityClientTools(account, model)
	if tools != nil {
		raw, cached, err := prepareAntigravityNativeContext(body)
		if err != nil || cached {
			return raw, nil, err
		}
		body = raw
	}
	body, err := injectIdentityPatchToGeminiRequest(body)
	if err != nil {
		return nil, nil, errors.New("invalid Gemini request body")
	}
	if body, err = cleanGeminiRequest(body); err != nil {
		return nil, nil, err
	}
	if body, err = tools.bind(body, nil); err != nil {
		return nil, nil, err
	}
	if body, err = enableMixedGeminiToolInvocations(body); err != nil {
		return nil, nil, err
	}
	body = ensureGeminiFunctionCallIDs(body)
	if !isClaudeModelName(model) {
		body = ensureGeminiFunctionCallThoughtSignatures(body)
	}
	return body, tools, nil
}

// 使用显式缓存时，系统指令和工具属于缓存资源，网关没有可用于还原名称的本轮声明。
func prepareAntigravityNativeContext(body []byte) ([]byte, bool, error) {
	var req map[string]any
	if err := decodeOpenAIJSONUseNumber(body, &req); err != nil || req == nil {
		return nil, false, errors.New("Gemini request must be an object")
	}
	if _, conflict := requestmodel.ConflictingField("application/json", body); conflict {
		return nil, false, errors.New("duplicate Gemini request fields")
	}
	for _, keys := range [][2]string{{"cachedContent", "cached_content"}, {"systemInstruction", "system_instruction"}, {"toolConfig", "tool_config"}} {
		if err := normalizeAntigravityField(req, keys[0], keys[1]); err != nil {
			return nil, false, err
		}
	}
	if cache, exists := req["cachedContent"]; exists {
		handle, ok := cache.(string)
		if !ok || strings.TrimSpace(handle) == "" || req["systemInstruction"] != nil || req["tools"] != nil || req["toolConfig"] != nil {
			return nil, false, errors.New("cachedContent requires a nonempty handle and no inline system instruction or tools")
		}
		raw, err := json.Marshal(req)
		return raw, true, err
	}
	if v := req["systemInstruction"]; v != nil {
		sys, ok := v.(map[string]any)
		if !ok {
			return nil, false, errors.New("systemInstruction must be a Content object")
		}
		if role, exists := sys["role"]; exists {
			if _, ok := role.(string); !ok {
				return nil, false, errors.New("invalid systemInstruction role")
			}
		}
		parts, err := antigravityObjectList(sys, "parts")
		if err != nil || parts == nil {
			return nil, false, errors.New("systemInstruction requires text parts")
		}
		for _, part := range parts {
			if _, ok := part["text"].(string); !ok || len(part) != 1 {
				return nil, false, errors.New("unsupported systemInstruction part; expected text")
			}
		}
	}
	raw, err := json.Marshal(req)
	return raw, false, err
}

// 转换前校验，以免不能表达的系统块或缺少来源的工具结果在中间格式中消失。
func validateAntigravityClientHistory(req *antigravity.ClaudeRequest) error {
	if raw := gjson.ParseBytes(req.System); raw.Exists() && raw.Type != gjson.Null && raw.Type != gjson.String {
		if !raw.IsArray() {
			return errors.New("unsupported system instruction; expected text")
		}
		for _, p := range raw.Array() {
			if p.Get("type").Str != "text" || p.Get("text").Type != gjson.String {
				return errors.New("unsupported system instruction block; expected text")
			}
		}
	}
	declared := make(map[string]bool, len(req.Tools))
	for _, tool := range req.Tools {
		if tool.Name == "" && tool.Type != "" && tool.Type != "custom" {
			continue
		}
		if strings.TrimSpace(tool.Name) == "" || declared[tool.Name] {
			return errors.New("empty or duplicate client tool declaration")
		}
		declared[tool.Name] = true
	}
	calls := make(map[string]string)
	for _, msg := range req.Messages {
		for _, part := range gjson.ParseBytes(msg.Content).Array() {
			switch part.Get("type").Str {
			case "tool_use":
				id, name := part.Get("id").Str, part.Get("name").Str
				if id == "" || strings.TrimSpace(name) == "" || calls[id] != "" {
					return errors.New("missing or duplicate historical tool call ID or name")
				}
				calls[id] = name
			case "tool_result":
				name, explicit := calls[part.Get("tool_use_id").Str], part.Get("name").Str
				if name == "" || (explicit != "" && explicit != name) {
					return errors.New("tool result does not match a preceding tool call")
				}
			}
		}
	}
	return nil
}

// 兼容层只接受能映射到系统指令的内容，先看原始输入，防止中间协议忽略非文本块。
func validateAntigravityCompatContext(request antigravityCompatRequest) error {
	root := gjson.ParseBytes(request.originalBody)
	items := root.Get("input")
	if request.protocol == antigravityCompatChatCompletions {
		items = root.Get("messages")
	}
	if root.Get("parallel_tool_calls").Type == gjson.False && len(root.Get("tools").Array()) > 0 {
		return errors.New("Gemini does not support disabling parallel tool calls on this route")
	}
	for _, item := range items.Array() {
		role := item.Get("role").Str
		if role != "system" && role != "developer" {
			continue
		}
		content := item.Get("content")
		if content.Type == gjson.String {
			continue
		}
		if !content.IsArray() {
			return errors.New("system and developer messages require text content")
		}
		for _, p := range content.Array() {
			kind := p.Get("type").Str
			if (kind != "text" && kind != "input_text" && kind != "output_text") || p.Get("text").Type != gjson.String {
				return errors.New("unsupported system or developer content; expected text")
			}
		}
	}
	return nil
}
