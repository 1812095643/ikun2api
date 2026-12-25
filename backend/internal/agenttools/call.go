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
		return PreparedCall{}, fmt.Errorf("此工具需要独立审批")
	}
	return prepare(tool, arguments)
}

// PrepareInternal 仅组装已登记的业务参数；敏感调用由协调器在消费审批后传入执行编号。
func PrepareInternal(name string, arguments map[string]any, operation string) (PreparedCall, error) {
	tool, ok := Find(name)
	if !ok || ValidateCall(tool, arguments) != nil || (tool.Approval != ApprovalNone && !isCanonicalUUID(operation)) {
		return PreparedCall{}, ErrApprovalUnavailable
	}
	return prepare(tool, arguments)
}

func prepare(tool ToolSpec, arguments map[string]any) (PreparedCall, error) {
	if tool.Approval == ApprovalManual {
		return PreparedCall{}, fmt.Errorf("此项只允许人工操作")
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
		v := scalarString(value)
		if v == "" || v == "." || v == ".." || strings.ContainsAny(v, "/?#%\\:\x00") {
			return PreparedCall{}, fmt.Errorf("请检查资源编号")
		}
		path = strings.Replace(path, segment, url.PathEscape(v), 1)
	}
	query := url.Values{}
	if raw, ok := arguments["query"].(map[string]any); ok {
		for key, value := range raw {
			// 用量页的两个搜索接口读取 q；其他管理接口仍使用工具约定的 search。
			if key == "search" && (tool.Name == "admin_usage_search_users" || tool.Name == "admin_usage_search_api_keys") {
				key = "q"
			}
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
