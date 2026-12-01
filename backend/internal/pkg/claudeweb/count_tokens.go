package claudeweb

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ValidateTokenCountRequest 与来源适配器保持一致，只校验输入，不访问上游或建立会话。
func ValidateTokenCountRequest(raw []byte) error {
	var request struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &request) != nil {
		return &RequestError{Message: "Request body must be a JSON object."}
	}
	if strings.TrimSpace(request.Model) == "" || len(request.Messages) == 0 {
		return &RequestError{Message: "model and messages are required."}
	}
	for i, message := range request.Messages {
		if message.Role != "user" && message.Role != "assistant" {
			return &RequestError{Message: fmt.Sprintf("messages[%d].role must be user or assistant.", i)}
		}
		var text string
		if json.Unmarshal(message.Content, &text) == nil && strings.TrimSpace(text) != "" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(message.Content, &blocks) != nil || len(blocks) == 0 {
			return &RequestError{Message: fmt.Sprintf("messages[%d].content must be text or a non-empty content block array.", i)}
		}
		for _, block := range blocks {
			if strings.TrimSpace(block.Type) == "" {
				return &RequestError{Message: fmt.Sprintf("messages[%d].content blocks require type.", i)}
			}
		}
	}
	return nil
}
