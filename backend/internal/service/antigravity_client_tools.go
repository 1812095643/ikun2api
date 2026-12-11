package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/requestmodel"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const antigravityGeminiToolsKey = "antigravity_gemini_client_tools"

// 每次转发独立建表；历史调用可重命名，只有本轮声明并允许的函数可以返回给客户端。
type antigravityClientTools struct {
	permitted       map[string]string
	streamArguments bool
	awaitingFinish  map[int]bool
}

func newAntigravityClientTools(account *Account, model string) *antigravityClientTools {
	if account == nil || account.Platform != PlatformAntigravity || account.Type != AccountTypeOAuth ||
		account.Extra[antigravityGeminiToolsKey] != true || !strings.HasPrefix(strings.ToLower(model), "gemini-") {
		return nil
	}
	return &antigravityClientTools{}
}

func antigravityToolsForResponse(c *gin.Context) *antigravityClientTools {
	v, _ := c.Get(antigravityGeminiToolsKey)
	binding, _ := v.(*antigravityClientTools)
	return binding
}

func antigravityWireToolName(name string) string {
	var slug strings.Builder
	for _, ch := range name {
		if slug.Len() == 18 {
			break
		}
		if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_' {
			slug.WriteByte(byte(ch))
		} else {
			slug.WriteByte('_')
		}
	}
	// 散列原名，避免同前缀长名称、非 ASCII 名称及已有 MCP 前缀相互覆盖。
	digest := sha256.Sum256([]byte(name))
	return "mcp__client__" + slug.String() + "_" + hex.EncodeToString(digest[:16])
}

// Gemini 接受这两种字段写法。两者同时出现时没有唯一的含义。
func normalizeAntigravityField(obj map[string]any, camel, snake string) error {
	for k := range obj {
		if k != camel && k != snake && (strings.EqualFold(k, camel) || (snake != "" && strings.EqualFold(k, snake))) {
			return fmt.Errorf("invalid spelling of Gemini field %s", camel)
		}
	}
	if snake == "" {
		return nil
	}
	v, present := obj[snake]
	if !present {
		return nil
	}
	if _, exists := obj[camel]; exists {
		return fmt.Errorf("conflicting Gemini fields %s and %s", camel, snake)
	}
	obj[camel] = v
	delete(obj, snake)
	return nil
}

func antigravityToolName(obj map[string]any) (string, error) {
	name, ok := obj["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return "", errors.New("Gemini function name is required")
	}
	return name, nil
}

func antigravityObjectList(obj map[string]any, key string) ([]map[string]any, error) {
	if err := normalizeAntigravityField(obj, key, ""); err != nil {
		return nil, err
	}
	raw, present := obj[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("Gemini %s must be an array", key)
	}
	objects := make([]map[string]any, 0, len(items))
	for _, item := range items {
		o, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Gemini %s must contain objects", key)
		}
		objects = append(objects, o)
	}
	return objects, nil
}

func (m *antigravityClientTools) bindEnvelope(body []byte, choice json.RawMessage) ([]byte, error) {
	if m == nil {
		return body, nil
	}
	inner := gjson.GetBytes(body, "request")
	rewritten, err := m.bind([]byte(inner.Raw), choice)
	if err != nil {
		return nil, err
	}
	return sjson.SetRawBytes(body, "request", rewritten)
}

func (m *antigravityClientTools) bind(body []byte, choice json.RawMessage) ([]byte, error) {
	if m == nil {
		return body, nil
	}
	var req map[string]any
	if err := decodeOpenAIJSONUseNumber(body, &req); err != nil || req == nil {
		return nil, errors.New("Gemini request must be an object")
	}
	originals := make(map[string]string)
	tools, err := antigravityObjectList(req, "tools")
	if err != nil {
		return nil, err
	}
	for _, tool := range tools {
		for _, keys := range [][2]string{{"googleSearch", "google_search"}, {"codeExecution", "code_execution"}} {
			if err := normalizeAntigravityField(tool, keys[0], keys[1]); err != nil {
				return nil, err
			}
		}
		if err := normalizeAntigravityField(tool, "functionDeclarations", "function_declarations"); err != nil {
			return nil, err
		}
		decls, err := antigravityObjectList(tool, "functionDeclarations")
		if err != nil {
			return nil, err
		}
		for _, decl := range decls {
			name, err := antigravityToolName(decl)
			if err != nil {
				return nil, err
			}
			wire := antigravityWireToolName(name)
			if _, exists := originals[wire]; exists {
				return nil, errors.New("duplicate or conflicting Gemini function declaration")
			}
			originals[wire], decl["name"] = name, wire
		}
	}
	permitted, err := bindAntigravityToolChoice(req, choice, originals)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errAntigravityToolChoice, err)
	}
	contents, err := antigravityObjectList(req, "contents")
	if err != nil {
		return nil, err
	}
	for _, turn := range contents {
		parts, err := antigravityObjectList(turn, "parts")
		if err != nil {
			return nil, err
		}
		for _, part := range parts {
			for _, keys := range [][2]string{{"functionCall", "function_call"}, {"functionResponse", "function_response"}} {
				if err := normalizeAntigravityField(part, keys[0], keys[1]); err != nil {
					return nil, err
				}
				value, exists := part[keys[0]]
				if !exists {
					continue
				}
				fn, _ := value.(map[string]any)
				name, err := antigravityToolName(fn)
				if err != nil {
					return nil, err
				}
				fn["name"] = antigravityWireToolName(name)
			}
		}
	}
	m.permitted = permitted
	cfg, _ := req["toolConfig"].(map[string]any)
	call, _ := cfg["functionCallingConfig"].(map[string]any)
	m.streamArguments, _ = call["streamFunctionCallArguments"].(bool)
	return json.Marshal(req)
}

func bindAntigravityToolChoice(req map[string]any, choice json.RawMessage, declared map[string]string) (map[string]string, error) {
	if err := normalizeAntigravityField(req, "toolConfig", "tool_config"); err != nil {
		return nil, err
	}
	cfg, ok := req["toolConfig"].(map[string]any)
	if !ok && req["toolConfig"] != nil {
		return nil, errors.New("invalid Gemini toolConfig")
	}
	if err := normalizeAntigravityField(cfg, "functionCallingConfig", "function_calling_config"); err != nil {
		return nil, err
	}
	call, ok := cfg["functionCallingConfig"].(map[string]any)
	if !ok && cfg["functionCallingConfig"] != nil {
		return nil, errors.New("invalid Gemini functionCallingConfig")
	}
	if err := normalizeAntigravityField(call, "allowedFunctionNames", "allowed_function_names"); err != nil {
		return nil, err
	}
	if err := normalizeAntigravityField(call, "streamFunctionCallArguments", "stream_function_call_arguments"); err != nil {
		return nil, err
	}
	if len(choice) > 0 && string(choice) != "null" {
		// Chat 把白名单放在 allowed_tools 子对象，Responses 使用平铺形式。
		if gjson.GetBytes(choice, "type").Str == "allowed_tools" {
			if nested := gjson.GetBytes(choice, "allowed_tools"); nested.Exists() {
				if !nested.IsObject() || gjson.GetBytes(choice, "mode").Exists() || gjson.GetBytes(choice, "tools").Exists() {
					return nil, errors.New("ambiguous allowed_tools")
				}
				var err error
				choice, err = sjson.SetBytes([]byte(nested.Raw), "type", "allowed_tools")
				if err != nil {
					return nil, err
				}
			}
		}
		var pick struct {
			Type            string `json:"type"`
			Name            string `json:"name"`
			DisableParallel bool   `json:"disable_parallel_tool_use"`
			Mode            string `json:"mode"`
			Tools           []struct {
				Type     string `json:"type"`
				Name     string `json:"name"`
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(choice, &pick); err != nil || pick.DisableParallel {
			return nil, errors.New("unsupported tool_choice for Gemini")
		}
		if cfg == nil {
			cfg = make(map[string]any)
			req["toolConfig"] = cfg
		}
		if call == nil {
			call = make(map[string]any)
			cfg["functionCallingConfig"] = call
		}
		switch pick.Type {
		case "tool":
			call["mode"], call["allowedFunctionNames"] = "ANY", []any{pick.Name}
		case "any":
			if len(declared) == 0 {
				return nil, errors.New("tool_choice requires a declared client function")
			}
			call["mode"] = "ANY"
		case "allowed_tools":
			switch pick.Mode {
			case "auto":
				call["mode"] = "VALIDATED"
			case "required":
				call["mode"] = "ANY"
			default:
				return nil, errors.New("unsupported allowed_tools mode")
			}
			allowed := make([]any, 0, len(pick.Tools))
			for _, tool := range pick.Tools {
				if tool.Type != "function" || (tool.Name != "" && tool.Function.Name != "" && tool.Name != tool.Function.Name) {
					return nil, errors.New("allowed_tools must contain named client functions")
				}
				name := tool.Name
				if name == "" {
					name = tool.Function.Name
				}
				allowed = append(allowed, name)
			}
			if len(allowed) == 0 {
				return nil, errors.New("allowed_tools must not be empty")
			}
			call["allowedFunctionNames"] = allowed
		case "auto":
			call["mode"] = "AUTO"
		case "none":
			// 兼容协议显式禁止本轮使用全部工具，包括供应商执行的搜索和代码工具。
			delete(req, "tools")
			delete(call, "allowedFunctionNames")
			call["mode"] = "NONE"
		default:
			return nil, errors.New("unsupported tool_choice for Gemini")
		}
	}
	mode, _ := call["mode"].(string)
	names, exists := call["allowedFunctionNames"]
	permitted := declared
	if exists {
		values, ok := names.([]any)
		if !ok {
			return nil, errors.New("allowedFunctionNames must be an array")
		}
		if len(values) > 0 {
			permitted = make(map[string]string, len(values))
		}
		for i, value := range values {
			name, ok := value.(string)
			wire := antigravityWireToolName(name)
			if original, found := declared[wire]; !ok || !found || original != name {
				return nil, errors.New("tool choice refers to an undeclared client function")
			}
			values[i], permitted[wire] = wire, name
		}
	}
	if strings.EqualFold(mode, "NONE") {
		return nil, nil
	}
	return permitted, nil
}

var errAntigravityToolChoice = errors.New("invalid Gemini tool choice")
var errAntigravityClientTool = errors.New("upstream returned an undeclared or incomplete Gemini function call")

// 整帧通过检查后才写给客户端。原生流可保留带名称的参数分片，兼容协议只能发布完整调用。
func (m *antigravityClientTools) restore(data []byte, nativeStream bool) ([]byte, error) {
	if m == nil {
		return data, nil
	}
	var root map[string]any
	if _, conflict := requestmodel.ConflictingField("application/json", data); conflict {
		return nil, errAntigravityClientTool
	}
	if err := decodeOpenAIJSONUseNumber(data, &root); err != nil || root == nil {
		return nil, errAntigravityClientTool
	}
	if err := normalizeAntigravityField(root, "response", ""); err != nil {
		return nil, errAntigravityClientTool
	}
	resp := root
	if v, exists := root["response"]; exists {
		var ok bool
		if resp, ok = v.(map[string]any); !ok {
			return nil, errAntigravityClientTool
		}
	}
	candidates, err := antigravityObjectList(resp, "candidates")
	if err != nil {
		return nil, errAntigravityClientTool
	}
	changed := false
	for pos, candidate := range candidates {
		index := pos
		if rawIndex, ok := candidate["index"].(json.Number); ok {
			n, err := rawIndex.Int64()
			if err != nil || n < 0 {
				return nil, errAntigravityClientTool
			}
			index = int(n)
		}
		if err := normalizeAntigravityField(candidate, "content", ""); err != nil {
			return nil, errAntigravityClientTool
		}
		content, _ := candidate["content"].(map[string]any)
		parts, err := antigravityObjectList(content, "parts")
		if err != nil {
			return nil, errAntigravityClientTool
		}
		for _, part := range parts {
			if err := normalizeAntigravityField(part, "functionCall", "function_call"); err != nil {
				return nil, errAntigravityClientTool
			}
			value, exists := part["functionCall"]
			if !exists {
				continue
			}
			fn, _ := value.(map[string]any)
			if err := normalizeAntigravityField(fn, "name", ""); err != nil {
				return nil, errAntigravityClientTool
			}
			if err := normalizeAntigravityField(fn, "args", ""); err != nil {
				return nil, errAntigravityClientTool
			}
			name, _ := fn["name"].(string)
			original, ok := m.permitted[name]
			if !ok {
				return nil, errAntigravityClientTool
			}
			if err := normalizeAntigravityField(fn, "partialArgs", "partial_args"); err != nil {
				return nil, errAntigravityClientTool
			}
			if err := normalizeAntigravityField(fn, "willContinue", "will_continue"); err != nil {
				return nil, errAntigravityClientTool
			}
			if (!nativeStream || !m.streamArguments) && (fn["partialArgs"] != nil || (fn["willContinue"] != nil && fn["willContinue"] != false)) {
				return nil, errAntigravityClientTool
			}
			if args, present := fn["args"]; present {
				if _, ok := args.(map[string]any); !ok {
					return nil, errAntigravityClientTool
				}
			}
			fn["name"], changed = original, true
			if m.awaitingFinish == nil {
				m.awaitingFinish = make(map[int]bool)
			}
			m.awaitingFinish[index] = true
		}
		reason, _ := candidate["finishReason"].(string)
		if reason != "" && reason != "FINISH_REASON_UNSPECIFIED" {
			delete(m.awaitingFinish, index)
		}
	}
	if !changed {
		return data, nil
	}
	return json.Marshal(root)
}

func (m *antigravityClientTools) endOfStream() error {
	if m != nil && len(m.awaitingFinish) > 0 {
		return errors.New("upstream ended before the Gemini tool call finished")
	}
	return nil
}

func (m *antigravityClientTools) restoreLine(line string) (string, error) {
	if m == nil {
		return line, nil
	}
	data, found := strings.CutPrefix(strings.TrimSpace(line), "data:")
	data = strings.TrimSpace(data)
	if !found || data == "" || data == "[DONE]" {
		return line, nil
	}
	frame, err := m.restore([]byte(data), false)
	if err != nil {
		return "", err
	}
	return "data: " + string(frame), nil
}
