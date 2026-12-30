package service

import "encoding/json"

// 仅在当前轮保留已解码的纯文本，不跨请求共享。工具、图片、压缩记录仍走完整转换流程。
type grokWSTextInput []any

const grokWSTextThreshold = 1 << 20

func prepareWSBridgeTurnBody(account *Account, payload []byte, inherited openAIWSHTTPBridgeToolState) ([]byte, grokWSTextInput, error) {
	if account == nil || account.Platform != PlatformGrok || len(payload) < grokWSTextThreshold ||
		len(inherited.LoweredTools) != 0 || hasResponsesClientToolMapping(inherited.ClientMapping) {
		body, err := prepareOpenAIWSHTTPBridgeBody(account, payload)
		return body, nil, err
	}
	request, err := decodeOpenAIWSHTTPBridgeBody(account, payload)
	if err != nil {
		return nil, nil, err
	}
	text := grokWSPlainTextInput(request)
	if text != nil {
		// 转换元数据时保留字段位置和数组类型，路由前由 patchGrokBody 写回完整输入。
		request["input"] = []any{}
	}
	body, err := json.Marshal(request)
	return body, text, err
}

func grokWSPlainTextInput(request map[string]any) grokWSTextInput {
	if _, present := request["tools"]; present {
		return nil
	}
	if _, present := request["tool_choice"]; present {
		return nil
	}
	items, _ := request["input"].([]any)
	size := 0
	for _, raw := range items {
		switch item := raw.(type) {
		case string:
			size += len(item)
		case map[string]any:
			content, ok := item["content"].(string)
			if !ok || len(item) != 3 || item["type"] != "message" || item["role"] != "user" {
				return nil
			}
			size += len(content)
		default:
			return nil
		}
	}
	if size < grokWSTextThreshold {
		return nil
	}
	return items
}

// 缓存标识和实际发送必须使用相同的完整正文，复用常规请求的消息过滤和字符串转换。
func (text grokWSTextInput) patchGrokBody(body []byte, model string) ([]byte, error) {
	patched, err := patchGrokResponsesBody(body, model)
	if err != nil || text == nil {
		return patched, err
	}
	return writeGrokResponsesModelInput(patched, text)
}
