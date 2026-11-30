package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
)

type claudeWebRequestIdentity struct {
	Context    string
	Definition string
	Logical    string
	Delivery   string
	Legacy     string
}

// 网页不接收 max_tokens；生成身份与交付上限分开，流式和元数据变化不产生第二次生成。
func (s *ClaudeWebService) webRequestIdentity(raw []byte, history []json.RawMessage) (claudeWebRequestIdentity, error) {
	var envelope map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&envelope); err != nil {
		return claudeWebRequestIdentity{}, err
	}
	var legacyEnvelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &legacyEnvelope); err != nil {
		return claudeWebRequestIdentity{}, err
	}
	legacy := map[string]json.RawMessage{}
	for _, key := range []string{"model", "system", "tools", "tool_choice", "temperature", "top_p", "max_tokens", "stop_sequences", "thinking", "output_config"} {
		if value := legacyEnvelope[key]; len(value) > 0 {
			legacy[key] = value
		}
	}
	legacyBytes, _ := json.Marshal(legacy)
	// cache_control 只影响本地展示，不改变网页会话的系统提示或工具目录。
	stripWebCacheControls(envelope["system"])
	stripWebCacheControls(envelope["tools"])
	hash := func(value any) string {
		encoded, _ := json.Marshal(value)
		return s.hash(encoded)
	}
	context := map[string]any{"model": envelope["model"], "system": envelope["system"]}
	definition := map[string]any{"system": envelope["system"], "tools": envelope["tools"]}
	generation := map[string]any{"messages": history}
	for _, key := range []string{"model", "system", "tools", "tool_choice", "temperature", "top_p", "stop_sequences", "thinking", "output_config"} {
		if value, exists := envelope[key]; exists && value != nil {
			generation[key] = value
		}
	}
	logical := hash(generation)
	return claudeWebRequestIdentity{
		Context: hash(context), Definition: hash(definition), Logical: logical,
		Delivery: hash([]any{logical, envelope["max_tokens"]}), Legacy: s.hash(legacyBytes),
	}, nil
}

func stripWebCacheControls(value any) {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			stripWebCacheControls(item)
		}
	case map[string]any:
		delete(value, "cache_control")
		// 工具参数 Schema 中同名业务属性不能被当成缓存标记清掉。
		if nested, ok := value["content"]; ok {
			stripWebCacheControls(nested)
		}
	}
}

type claudeWebTurnError struct {
	status  int
	message string
}

func (e *claudeWebTurnError) Error() string { return e.message }

func claudeWebTerminalError(turn *claudeWebTurn) error {
	status := 0
	switch turn.State {
	case "invalid_output":
		status = 502
	case "parameter_rejected", "refused":
		status = 400
	}
	if status == 0 {
		return nil
	}
	message := turn.Error
	if message == "" {
		message = fmt.Sprintf("网页本轮已终止（%s），请检查原请求", turn.State)
	}
	return &claudeWebTurnError{status: status, message: message}
}

func claudeWebErrorType(status int) string {
	if status == 429 {
		return "rate_limit_error"
	}
	if status == 400 || status == 403 || status == 409 {
		return "invalid_request_error"
	}
	return "api_error"
}

func claudeWebErrorStatus(err error, fallback int) int {
	var state *claudeWebTurnError
	if errors.As(err, &state) {
		return state.status
	}
	var refusal *claudeweb.UpstreamRefusalError
	if errors.Is(err, claudeweb.ErrUnsupportedWebParameter) || errors.As(err, &refusal) {
		return 400
	}
	return fallback
}

func claudeWebLockIdentity(binding *claudeWebBinding) string {
	if binding.Client != "" {
		// 首轮建好数据库绑定后仍使用同一把锁，不能由 scope/client 改成会话主键。
		return binding.Scope + ":" + binding.Client
	}
	return binding.ID
}

func (binding *claudeWebBinding) sourceRequest(fallback *ParsedRequest) *ParsedRequest {
	if binding.Source != nil {
		return binding.Source
	}
	return fallback
}

func claudeWebBillingPayloadHash(result *ForwardResult, account *Account, payloadHash string) string {
	if result != nil && account != nil && account.IsClaudeWeb() && strings.HasPrefix(result.RequestID, "claude_web:") {
		// 轮次 ID 来自持久检查点；切流式、重排 JSON 或接管输出上限不能造成账本指纹冲突。
		return result.RequestID
	}
	return payloadHash
}
