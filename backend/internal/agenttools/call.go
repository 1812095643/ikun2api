package agenttools

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// PreparedCall 是白名单工具转换后的内部调用描述。它只包含已注册的固定
// 方法和路径，调用方不能通过参数替换成任意 URL 或 HTTP 方法。
type PreparedCall struct {
	Method         string
	Path           string
	Query          url.Values
	Body           []byte
	IdempotencyKey string
}

// PrepareCall 将 function calling 参数转换成内部业务路由调用。它不发送请求，
// 也不代表已经完成管理员鉴权、审批或业务执行。
func PrepareCall(tool ToolSpec, arguments map[string]any) (PreparedCall, error) {
	if err := ValidateCall(tool, arguments); err != nil {
		return PreparedCall{}, err
	}
	if tool.Approval != ApprovalNone {
		return PreparedCall{}, fmt.Errorf("该工具需要独立审批或二次验证；审批执行器尚未接入，当前不能构造执行请求")
	}
	if tool.Risk != RiskReadOnly {
		return PreparedCall{}, fmt.Errorf("当前目录阶段只允许准备只读调用")
	}
	path := tool.Path
	for _, segment := range strings.Split(path, "/") {
		if !strings.HasPrefix(segment, ":") {
			continue
		}
		name := strings.TrimPrefix(segment, ":")
		value, ok := arguments[name]
		if !ok {
			return PreparedCall{}, fmt.Errorf("缺少路径参数 %s", name)
		}
		path = strings.Replace(path, segment, url.PathEscape(scalarString(value)), 1)
	}
	query := url.Values{}
	if raw, ok := arguments["query"].(map[string]any); ok {
		for key, value := range raw {
			query.Set(key, scalarString(value))
		}
	}
	var body []byte
	if raw, ok := arguments["body"]; ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return PreparedCall{}, fmt.Errorf("编码工具请求体: %w", err)
		}
		body = encoded
	}
	return PreparedCall{
		Method:         tool.Method,
		Path:           path,
		Query:          query,
		Body:           body,
		IdempotencyKey: stringValue(arguments["idempotency_key"]),
	}, nil
}

func scalarString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	default:
		return fmt.Sprint(value)
	}
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	text, _ := value.(string)
	return text
}
