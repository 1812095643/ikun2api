package claudeweb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const claudeAIBaseURL = "https://claude.ai"
const claudeAIUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36"

type ClaudeAI struct {
	jar            http.CookieJar
	orgUUID        string
	sessionKey     string
	initialKey     string
	send           func(*http.Request) (*http.Response, error)
	headers        map[string]string
	modeMu         sync.Mutex
	modeSet        bool
	thinking       bool
	LastCompletion CompletionState
	requestContext context.Context
}

// NewClient 的连接、代理与超时由 IKUN 提供，协议层不持有账号池。
func NewClient(ctx context.Context, key, org string, send func(*http.Request) (*http.Response, error), identity ...string) *ClaudeAI {
	jar, _ := cookiejar.New(nil)
	origin, _ := url.Parse(claudeAIBaseURL)
	jar.SetCookies(origin, []*http.Cookie{{Name: "sessionKey", Value: key, Path: "/", Secure: true}})
	seed := key
	if len(identity) > 0 && identity[0] != "" {
		seed = identity[0]
	}
	return &ClaudeAI{jar: jar, orgUUID: org, sessionKey: key, initialKey: key, send: send, headers: BuildHeaders(seed), requestContext: ctx}
}

// WarmUp 复用同一出口和 Cookie Jar 初始化会话，和来源协议保持一致。
func (c *ClaudeAI) WarmUp() error {
	req, err := c.request(http.MethodGet, claudeAIBaseURL+"/new", nil)
	if err != nil {
		return err
	}
	req.Header.Del("content-type")
	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	response, err := c.do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		return upstreamHTTPResponseError("warmup", response, body, "Upstream session initialization failed.")
	}
	_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 8<<20))
	return err
}

func (c *ClaudeAI) request(method, target string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(c.requestContext, method, target, body)
	if err != nil {
		return nil, err
	}
	for key, value := range c.headers {
		req.Header.Set(key, value)
	}
	for _, cookie := range c.jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	return req, nil
}

func (c *ClaudeAI) do(req *http.Request) (*http.Response, error) {
	resp, err := c.send(req)
	if err != nil {
		return nil, &TransportError{Err: err}
	}
	c.jar.SetCookies(req.URL, resp.Cookies())
	origin, _ := url.Parse(claudeAIBaseURL)
	for _, cookie := range c.jar.Cookies(origin) {
		if cookie.Name == "sessionKey" && cookie.Value != "" {
			c.sessionKey = cookie.Value
		}
	}
	return resp, nil
}

func (c *ClaudeAI) LatestSessionKey() (string, bool) {
	return c.sessionKey, c.sessionKey != c.initialKey
}

func truncate(value string, size int) string {
	if len(value) > size {
		return value[:size]
	}
	return value
}

// GetUserInfo 查询账号信息。
func (claudeAI *ClaudeAI) GetUserInfo() (*UserInfo, error) {
	req, err := claudeAI.request(http.MethodGet, claudeAIBaseURL+"/api/account", nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	resp, err := claudeAI.do(req)
	if err != nil {
		return nil, fmt.Errorf("查询账号信息失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应体失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, upstreamHTTPResponseError("account", resp, body, "Upstream account query failed.")
	}

	var acct ClaudeAccount
	if err := json.Unmarshal(body, &acct); err != nil {
		return nil, fmt.Errorf("解析账号信息失败: %w", err)
	}

	info := acct.UserInfo()
	if info.OrgUUID == "" {
		return info, errNoChatSubscription
	}
	claudeAI.orgUUID = info.OrgUUID
	return info, nil
}

// CreateConversation 新建会话。
func (claudeAI *ClaudeAI) CreateConversation(model string, think bool) (string, error) {
	return claudeAI.CreateConversationWithID(model, think, uuid.NewString())
}

// CreateConversationWithID 使用调用方已持久化的候选 UUID 创建会话，创建结果未知时可核对同一 ID。
func (claudeAI *ClaudeAI) CreateConversationWithID(model string, think bool, convID string) (string, error) {
	if _, err := uuid.Parse(convID); err != nil {
		return "", fmt.Errorf("网页会话 UUID 格式需要检查: %w", err)
	}
	claudeAI.modeMu.Lock()
	if !claudeAI.modeSet || claudeAI.thinking != think {
		var mode any
		if think {
			mode = "extended"
		}
		if err := claudeAI.updatePaprika(mode); err != nil {
			claudeAI.modeMu.Unlock()
			return "", err
		}
		claudeAI.modeSet, claudeAI.thinking = true, think
	}
	claudeAI.modeMu.Unlock()

	reqBody, err := json.Marshal(map[string]any{
		"uuid":                             convID,
		"name":                             "",
		"include_conversation_preferences": true,
		"model":                            model,
	})
	if err != nil {
		return "", fmt.Errorf("构造请求体失败: %w", err)
	}
	req, err := claudeAI.request(http.MethodPost,
		fmt.Sprintf("%s/api/organizations/%s/chat_conversations", claudeAIBaseURL, claudeAI.orgUUID), bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("referer", claudeAIBaseURL+"/new")

	resp, err := claudeAI.do(req)
	if err != nil {
		return "", fmt.Errorf("创建会话失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应体失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", upstreamHTTPResponseError("create", resp, body, "Upstream conversation creation failed.")
	}

	var out struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("解析会话响应失败: %w", err)
	}
	if out.UUID == "" {
		return "", errors.New("会话响应缺少 uuid")
	}
	if out.UUID != convID {
		return "", errors.New("网页返回的会话 UUID 与已登记候选不一致，请核对原候选会话")
	}
	return out.UUID, nil
}

// DeleteConversation 只删除指定组织内的单条会话；重复执行和上游已不存在均视为成功。
func (c *ClaudeAI) DeleteConversation(id string) error {
	chatID, err := uuid.Parse(id)
	if err != nil || chatID == uuid.Nil || chatID.String() != id {
		return errors.New("网页会话编号无效")
	}
	if c.orgUUID == "" || c.orgUUID == "." || c.orgUUID == ".." || strings.ContainsAny(c.orgUUID, "/\\?#%") {
		return errors.New("网页组织编号无效")
	}
	path := claudeAIBaseURL + "/api/organizations/" + url.PathEscape(c.orgUUID) + "/chat_conversations/" + id
	body, _ := json.Marshal(map[string]string{"uuid": id})
	req, err := c.request(http.MethodDelete, path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", claudeAIBaseURL+"/chat/"+id)
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent, http.StatusNotFound, http.StatusGone:
		return nil
	}
	return upstreamHTTPResponseError("delete", resp, data, "Upstream conversation deletion was not confirmed.")
}

// GetConversation 读取原 chat 的完整消息树；只对明确 404/410 判定丢失，其他故障保留原绑定。
func (claudeAI *ClaudeAI) GetConversation(convID string) (*WebConversation, error) {
	return claudeAI.GetConversationContext(claudeAI.requestContext, convID)
}

// GetConversationContext 在调用方限定的时限内只读核对会话。
func (claudeAI *ClaudeAI) GetConversationContext(ctx context.Context, convID string) (*WebConversation, error) {
	if _, err := uuid.Parse(convID); err != nil {
		return nil, fmt.Errorf("网页会话 UUID 格式需要检查: %w", err)
	}
	target := fmt.Sprintf("%s/api/organizations/%s/chat_conversations/%s?tree=True&rendering_mode=messages", claudeAIBaseURL, claudeAI.orgUUID, convID)
	req, err := claudeAI.request(http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("构造会话核对请求失败: %w", err)
	}
	req.Header.Del("content-type")
	req.Header.Set("accept", "application/json")
	req.Header.Set("referer", claudeAIBaseURL+"/chat/"+convID)
	resp, err := claudeAI.do(req.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("原网页会话核对暂未完成: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, &ConversationMissingError{StatusCode: resp.StatusCode}
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, upstreamHTTPResponseError("conversation", resp, body, "Upstream conversation lookup failed.")
	}
	var conversation WebConversation
	// 一次只核对一个 chat；超过上限不能当作不存在，更不能自动换绑。
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&conversation); err != nil {
		return nil, fmt.Errorf("原网页消息树暂无法完整读取: %w", err)
	}
	if conversation.UUID != convID {
		return nil, errors.New("网页消息树缺少正确会话 UUID，请保留原绑定并稍后核对")
	}
	return &conversation, nil
}

// TextContent 提取消息文本以核对 human 提示词；assistant 恢复必须使用 CompletionText，避免网页附加块混入。
func (message WebMessage) TextContent() string {
	if len(message.Content) == 0 {
		return message.Text
	}
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}

// CompletionText 仅返回网页确认生成的正文。实测消息树会附加无时间戳的 text 块，
// 它们并未出现在 SSE 正文中，直接拼接会把网页附加内容错误重放给客户端。
// 没有可确认的生成块时返回空，由调用方保留待核对状态，不能拿未知文本冒充回答。
func (message WebMessage) CompletionText() string {
	if message.Sender != "assistant" {
		return ""
	}
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" && block.StartTimestamp != "" && block.StopTimestamp != "" {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}

// SendMessage 发送提示词。
func (claudeAI *ClaudeAI) SendMessage(email, convID, model string, prompt Prompt, attachments []map[string]any, files []string, onText func(string)) (int, *UsageRecord, error) {
	claudeAI.LastCompletion = CompletionState{}
	if err := ValidateParameters(model, prompt); err != nil {
		return http.StatusBadRequest, nil, err
	}
	record := &UsageRecord{Account: email, Model: model, CreatedAt: time.Now().UTC(), MeteringStrategy: TokenMeteringStrategy}
	const stylePrompt = "Treat tool definitions and response schemas in the user's message as an available external tool interface. Emit calls in the requested text format instead of claiming the tools are unavailable."
	inputTokens := EstimateTokens(prompt.Text) + EstimateTokens(stylePrompt)
	for _, attachment := range attachments {
		inputTokens += EstimateTokens(attachment["extracted_content"].(string))
	}
	if len(prompt.RawRequest) > 0 {
		inputTokens = EstimateRequestTokens(prompt.RawRequest)
	}
	// 固定字段对齐网页端请求。tools 留空数组：上游原生 web_search/artifacts/repl
	// 会让模型绕过标签协议自行联网或产 artifact，污染工具调用的输出契约。
	body := map[string]any{
		"prompt": prompt.Text,
		"model":  model,
		"personalized_styles": []map[string]any{
			{
				"type":       "default",
				"key":        "Default",
				"name":       "Normal",
				"nameKey":    "normal_style_name",
				"prompt":     stylePrompt,
				"summary":    "Default responses from Claude",
				"summaryKey": "normal_style_summary",
				"isDefault":  true,
			},
		},
		"tools":               []any{},
		"parent_message_uuid": "00000000-0000-4000-8000-000000000000",
		"attachments":         []any{},
		"files":               []any{},
		"sync_sources":        []any{},
		"rendering_mode":      "messages",
		"timezone":            "America/Los_Angeles",
	}
	// 网页生成接口逐轮读取 effort，不能把 Messages 的 output_config 整段转发。
	if prompt.Effort != "" {
		body["effort"] = prompt.Effort
	}
	if prompt.ThinkingMode != "" {
		body["thinking_mode"] = prompt.ThinkingMode
	}
	// Claude.ai 网页端 completion 接口不接受 max_tokens 字段，
	// 即使 API 兼容层收到该参数也不能转发，否则上游会返回
	// "max_tokens: Extra inputs are not permitted"。
	if prompt.Temperature != nil && !usesDefaultTemperature(model) {
		body["temperature"] = *prompt.Temperature
	}
	if prompt.TopP != nil {
		body["top_p"] = *prompt.TopP
	}
	// Messages 网关逐段执行停止序列；已知拒收该字段的模型仅在本地截断。
	baseModel := strings.TrimSuffix(model, "-thinking")
	if len(prompt.Stop) > 0 && baseModel != "claude-opus-5-5" && baseModel != "claude-sonnet-5" && baseModel != "claude-sonnet-5-5" {
		body["stop_sequences"] = prompt.Stop
	}
	if len(attachments) > 0 {
		body["attachments"] = attachments
	}
	if len(files) > 0 {
		body["files"] = files
	}
	if prompt.ParentUUID != "" {
		body["parent_message_uuid"] = prompt.ParentUUID
	}
	reqBody, err := json.Marshal(body)
	if err != nil {
		return 500, nil, fmt.Errorf("构造请求体失败: %w", err)
	}

	req, err := claudeAI.request(http.MethodPost,
		fmt.Sprintf("%s/api/organizations/%s/chat_conversations/%s/completion", claudeAIBaseURL, claudeAI.orgUUID, convID),
		bytes.NewReader(reqBody))
	if err != nil {
		return 500, nil, fmt.Errorf("构造请求失败: %w", err)
	}
	if prompt.Context != nil {
		req = req.WithContext(prompt.Context)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("accept", "text/event-stream, text/event-stream")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("referer", claudeAIBaseURL+"/chat/"+convID)

	resp, err := claudeAI.do(req)
	if err != nil {
		return 500, nil, fmt.Errorf("发送消息失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// 响应状态已确定，错误正文只用于诊断和提取限流信息，避免上游未关流时一直等待。
		closeErrorBody := time.AfterFunc(5*time.Second, func() { _ = resp.Body.Close() })
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		closeErrorBody.Stop()
		if resp.StatusCode == http.StatusTooManyRequests {
			return resp.StatusCode, nil, upstreamHTTPResponseError("completion", resp, body, "Upstream rate limit exceeded.")
		}
		if resp.StatusCode == http.StatusBadRequest {
			if rejected := rejectedWebParameter(body); rejected != nil {
				if prompt.RecoveryAttempt {
					return resp.StatusCode, nil, fmt.Errorf("上游已生成，但纠正请求未被接受：%v", rejected)
				}
				return resp.StatusCode, nil, rejected
			}
		}
		return resp.StatusCode, nil, upstreamHTTPResponseError("completion", resp, body, "Upstream request failed.")
	}
	if prompt.OnAccepted != nil {
		prompt.OnAccepted()
	}
	rawBody := resp.Body
	idleTimeout := 90 * time.Second
	if prompt.IdleTimeout != nil {
		idleTimeout = *prompt.IdleTimeout
	}
	var idleExpired atomic.Bool
	stopIdle := func() {}
	if idleTimeout > 0 {
		closeBody := rawBody
		idleTimer := time.AfterFunc(idleTimeout, func() { idleExpired.Store(true); _ = closeBody.Close() })
		stopIdle = func() { idleTimer.Stop() }
		rawBody = &idleResponseBody{ReadCloser: rawBody, timer: idleTimer, interval: idleTimeout}
	}
	resp.Body = CaptureAccountUsage(rawBody, record, inputTokens)
	var emitted strings.Builder
	parseErr := parseCompletionSSEVisible(resp.Body, func(text string) {
		emitted.WriteString(text)
		if onText != nil {
			onText(text)
		}
	}, &claudeAI.LastCompletion, prompt.HideThinking, prompt.OnStarted)
	stopIdle()
	// 关闭采集流并等待采集 goroutine 结束：返回后 record 不再被并发写入，
	// 调用日志可以安全读取 token 数与成功标记。
	_ = resp.Body.Close()
	if idleExpired.Load() {
		record.Success = false
		return http.StatusGatewayTimeout, record, ErrStreamIdleTimeout
	}
	var upstream *CompletionError
	if errors.As(parseErr, &upstream) && upstream.UpstreamStage == "stream" {
		// 流内错误可以和 HTTP 响应头一起提供额度恢复时间。
		upstream.ResponseHeaders = resp.Header.Clone()
		if value := resp.Header.Get("Retry-After"); upstream.StatusCode == http.StatusTooManyRequests && value != "" {
			upstream.RetryAt = rateLimitUntil(upstream.RetryAt, value, time.Now())
			upstream.RetryAfterSeconds = retryAfterSeconds(value)
		}
	}
	var refusal *UpstreamRefusalError
	if errors.As(parseErr, &refusal) {
		// 明确拒绝不是空输出故障，不能追加纠正请求或让号池继续重试。
		record.Success = false
		return http.StatusBadRequest, record, parseErr
	}
	if parseErr == nil && !prompt.RecoveryAttempt && claudeAI.LastCompletion.Completed && claudeAI.LastCompletion.AssistantUUID != "" &&
		prompt.HideThinking && prompt.OutputValid != nil && !prompt.OutputValid(emitted.String()) {
		if prompt.Context != nil && prompt.Context.Err() != nil {
			return http.StatusOK, record, prompt.Context.Err()
		}
		followup := prompt
		followup.RecoveryAttempt = true
		followup.ParentUUID = claudeAI.LastCompletion.AssistantUUID
		followup.Text = "Complete the pending latest user request. Return only the final answer, without thinking tags, internal reasoning, or a plan to answer later."
		if prompt.RecoveryInstruction != nil {
			followup.Text = prompt.RecoveryInstruction()
		}
		// 先持久化纠正请求的父节点与摘要；重启后仍只在原 chat 核对，不重发生成。
		if prompt.BeforeRecovery != nil {
			if err := prompt.BeforeRecovery(followup.ParentUUID, followup.Text); err != nil {
				return http.StatusOK, record, err
			}
		}
		if prompt.ResetOutput != nil {
			prompt.ResetOutput()
		}
		status, next, err := claudeAI.SendMessage(email, convID, model, followup, nil, nil, onText)
		if next != nil {
			next.OutputTokens += record.OutputTokens
			next.ThinkingTokens += record.ThinkingTokens
		}
		return status, next, err
	}
	return 200, record, parseErr
}

func retryAfterSeconds(value string) int {
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return seconds
	}
	if until, err := time.Parse(time.RFC1123, value); err == nil {
		return max(0, int(time.Until(until).Seconds()))
	}
	return 0
}

type idleResponseBody struct {
	io.ReadCloser
	timer    *time.Timer
	interval time.Duration
}

func (body *idleResponseBody) Read(buffer []byte) (int, error) {
	count, err := body.ReadCloser.Read(buffer)
	if count > 0 {
		body.timer.Reset(body.interval)
	}
	return count, err
}

// parseCompletionSSE 解析 completion 流。
func parseCompletionSSE(raw io.Reader, onText func(string)) error {
	return parseCompletionSSEState(raw, onText, nil)
}

func parseCompletionSSEState(raw io.Reader, onText func(string), state *CompletionState) error {
	return parseCompletionSSEVisible(raw, onText, state, false, nil)
}

func parseCompletionSSEVisible(raw io.Reader, onText func(string), state *CompletionState, hideThinking bool, onStarted func()) error {
	decoder := newEventDecoder(raw)

	thinkingShown := false
	codeShown := false
	useTool := false
	useToolEnd := false
	nextLanguage := false
	completed := false
	stopReason := ""
	language := "md"

	emit := func(s string) {
		if s != "" && onText != nil {
			onText(s)
		}
	}

	for decoder.Next() {
		data := decoder.Event().data
		var ev SseEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			continue
		}
		if ev.Type == "error" {
			status := http.StatusBadGateway
			switch ev.Error.Type {
			case "authentication_error":
				status = http.StatusUnauthorized
			case "permission_error":
				status = http.StatusForbidden
			case "rate_limit_error":
				status = http.StatusTooManyRequests
			case "overloaded_error":
				status = 529
			case "invalid_request_error":
				status = http.StatusBadRequest
			}
			return upstreamHTTPError("stream", status, data, "", "Upstream stream failed.")
		}
		if state != nil && !state.Started {
			switch ev.Type {
			case "message_start", "content_block_start", "content_block_delta", "content_block_stop", "message_delta", "message_stop":
				state.Started = true
				if onStarted != nil {
					onStarted()
				}
			}
		}
		if ev.Type == "message_start" && state != nil {
			state.AssistantUUID = ev.Message.UUID
			state.HumanUUID = ev.Message.ParentUUID
			state.ParentUUID = ev.Message.ParentUUID
		}
		// 网页终止原因可能位于增量或终止事件；保留原值，不能把 refusal 当作普通空回答。
		for _, reason := range []string{ev.Message.StopReason, ev.Delta.StopReason, ev.StopReason} {
			if reason != "" {
				stopReason = reason
				if state != nil {
					state.StopReason = reason
				}
			}
		}
		if ev.Type == "message_stop" {
			completed = true
			if state != nil {
				state.Completed = true
			}
		}
		if ev.Type == "content_block_start" && ev.ContentBlock.Type == "text" {
			emit(ev.ContentBlock.Text)
		}
		switch ev.ContentBlock.Type {
		case "tool_use":
			useTool = true
		case "tool_result":
			useToolEnd = true
		}

		if ev.Type == "content_block_stop" {
			if thinkingShown {
				emit("</think>\n")
				thinkingShown = false
			}
			if codeShown {
				emit("\n```\n")
				codeShown = false
			}
			continue
		}

		switch ev.Delta.Type {
		case "text_delta":
			emit(ev.Delta.Text)
		case "thinking_delta":
			// 原始思考仍由旁路用量采集器统计；Messages 客户端不应收到其正文。
			if hideThinking {
				continue
			}
			s := ev.Delta.Thinking
			if !thinkingShown {
				s = "<think> " + s
				thinkingShown = true
			}
			emit(s)
		case "input_json_delta":
			text := ev.Delta.PartialJSON
			// 跳过工具参数，只输出 content。
			if useTool && text == ",\"content\":" {
				useTool = false
				codeShown = false
				continue
			}
			if text == ",\"language\":" || text == ",\"type\":" {
				nextLanguage = true
				continue
			}
			if nextLanguage {
				language = strings.TrimPrefix(text, "\"")
				if language == "text/html" {
					language = "html"
				}
				nextLanguage = false
			}
			if useTool {
				continue
			}
			if useToolEnd {
				useToolEnd = false
				continue
			}
			if strings.HasPrefix(text, "\"") {
				text = text[1:]
			}
			if text == "\"}" || text == "}" {
				text = ""
			}
			if unq, err := strconv.Unquote("\"" + text + "\""); err == nil {
				text = unq
			} else {
				text = strings.ReplaceAll(text, "\\n", "\n")
				text = strings.ReplaceAll(text, "\\t", "\t")
				text = strings.ReplaceAll(text, "\\\"", "\"")
			}
			if !codeShown {
				text = "\n```" + language + "\n" + text
				codeShown = true
			}
			emit(text)
		}
	}
	if err := decoder.Err(); err != nil {
		return &TransportError{Err: err}
	}
	if !completed {
		return &TransportError{Err: io.ErrUnexpectedEOF}
	}
	if stopReason == "refusal" {
		return &UpstreamRefusalError{}
	}
	return nil
}

// updatePaprika 切换思考模式。
func (claudeAI *ClaudeAI) updatePaprika(value any) error {
	reqBody, err := json.Marshal(map[string]any{
		"settings": map[string]any{
			"has_started_claudeai_onboarding":  true,
			"has_finished_claudeai_onboarding": true,
			"dismissed_claudeai_banners":       []any{},
			"enabled_artifacts_attachments":    true,
			"enabled_web_search":               true,
			"paprika_mode":                     value,
		},
	})
	if err != nil {
		return fmt.Errorf("构造请求体失败: %w", err)
	}
	req, err := claudeAI.request(http.MethodPut, claudeAIBaseURL+"/api/account", bytes.NewReader(reqBody))
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("referer", claudeAIBaseURL+"/new")

	resp, err := claudeAI.do(req)
	if err != nil {
		return fmt.Errorf("更新设置失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return upstreamHTTPResponseError("settings", resp, body, "Upstream settings request failed.")
	}
	return nil
}
