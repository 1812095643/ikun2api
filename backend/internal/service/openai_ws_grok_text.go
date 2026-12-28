package service

import "encoding/json"

// grokWSTextInput holds the decoded messages for one turn, never shared history.
// Only text with no tool, image or compaction semantics can be kept out of the
// request-level adapters. Use the regular path for small frames and any doubt.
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
		// Preserve the key's position and array type through the metadata
		// adapters. patchGrokBody restores the real input before routing.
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

// Never expose a partial body to the cache seed derivation or HTTP transport.
// Reuse the same message filtering and string-to-message conversion as HTTP.
func (text grokWSTextInput) patchGrokBody(body []byte, model string) ([]byte, error) {
	patched, err := patchGrokResponsesBody(body, model)
	if err != nil || text == nil {
		return patched, err
	}
	return writeGrokResponsesModelInput(patched, text)
}
