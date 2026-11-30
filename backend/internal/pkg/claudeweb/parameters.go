package claudeweb

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var ErrUnsupportedWebParameter = errors.New("网页生成接口不支持参数")

// 只拦截上游已经明确拒绝的组合，不推断其他模型的参数能力。
func ValidateParameters(model string, prompt Prompt) error {
	if prompt.Temperature != nil {
		switch model {
		case "claude-haiku-5-5", "claude-sonnet-4-6", "claude-sonnet-5", "claude-sonnet-5-thinking", "claude-sonnet-5-5":
			return fmt.Errorf("%w temperature，请移除该字段后重试", ErrUnsupportedWebParameter)
		}
	}
	if len(prompt.Stop) > 0 {
		switch model {
		case "claude-opus-5-5", "claude-sonnet-5", "claude-sonnet-5-5":
			return fmt.Errorf("%w stop_sequences，请移除停止序列后重试", ErrUnsupportedWebParameter)
		}
	}
	return nil
}

func rejectedWebParameter(body []byte) error {
	var response struct {
		Type  string
		Error struct{ Type, Message string }
	}
	if json.Unmarshal(body, &response) != nil || response.Type != "error" || response.Error.Type != "invalid_request_error" {
		return nil
	}
	field, ok := strings.CutSuffix(response.Error.Message, ": Extra inputs are not permitted")
	if ok && (field == "temperature" || field == "stop_sequences" || field == "top_p") {
		return fmt.Errorf("%w %s，请移除该字段后重试", ErrUnsupportedWebParameter, field)
	}
	return nil
}
