package claudeweb

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var ErrUnsupportedWebParameter = errors.New("unsupported parameter")

type RequestError struct {
	Message string
	Cause   error
}

func (e *RequestError) Error() string { return e.Message }
func (e *RequestError) Unwrap() error { return e.Cause }

// Sonnet 5.5 使用模型默认温度；兼容自动附带采样参数的客户端。
func usesDefaultTemperature(model string) bool {
	return strings.TrimSuffix(model, "-thinking") == "claude-sonnet-5-5"
}

// 只拦截上游已经明确拒绝的组合，不推断其他模型的参数能力。
func ValidateParameters(model string, prompt Prompt) error {
	if prompt.Temperature != nil {
		switch model {
		case "claude-haiku-5-5", "claude-sonnet-4-6", "claude-sonnet-5", "claude-sonnet-5-thinking":
			return &RequestError{Message: "Parameter temperature is not supported by this model.", Cause: ErrUnsupportedWebParameter}
		}
	}
	if len(prompt.Stop) > 0 {
		switch model {
		case "claude-opus-5-5", "claude-sonnet-5", "claude-sonnet-5-5":
			return &RequestError{Message: "Parameter stop_sequences is not supported by this model.", Cause: ErrUnsupportedWebParameter}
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
		return &RequestError{Message: fmt.Sprintf("Parameter %s is not supported by this model.", field), Cause: ErrUnsupportedWebParameter}
	}
	return nil
}
