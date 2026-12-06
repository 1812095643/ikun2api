package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const deepSeekToolBillingIDPrefix = "deepseek_tool:"

func (tool DeepSeekTool) upstreamTimeout() time.Duration {
	switch tool {
	case DeepSeekToolOCR:
		return 200 * time.Second
	case DeepSeekToolASR:
		return 12 * time.Minute
	case DeepSeekToolTTS:
		return 32 * time.Minute
	default:
		return time.Minute
	}
}

func (s *OpenAIGatewayService) ForwardDeepSeekTool(ctx context.Context, c *gin.Context, account *Account, tool DeepSeekTool, input DeepSeekToolRequest, body []byte) (*OpenAIForwardResult, error) {
	quote, ok := ctx.Value(deepSeekToolQuoteKey{}).(deepSeekToolQuote)
	if !ok || quote.tool != tool || account.Platform != PlatformDeepseek || account.Type != AccountTypeAPIKey {
		return nil, errors.New("DeepSeek tool is missing trusted pricing or an eligible account")
	}
	baseURL := account.GetOpenAIBaseURL()
	// 官方 Anthropic 路径和工具路径属于同一个主机。自定义账号保持原地址，不能把中转密钥发给官方。
	if strings.TrimRight(baseURL, "/") == DefaultDeepseekAnthropicBaseURL {
		baseURL = DefaultDeepseekBaseURL
	}
	base, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	token, _, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	upstreamCtx, cancel := context.WithTimeout(ctx, tool.upstreamTimeout())
	defer cancel()
	upstreamCtx = WithHTTPUpstreamRedirectsDisabled(upstreamCtx)
	if tool == DeepSeekToolOCR || tool == DeepSeekToolASR || tool == DeepSeekToolTTS {
		upstreamCtx = WithHTTPUpstreamProfile(upstreamCtx, HTTPUpstreamProfileLongStream)
	}
	path := tool.Path()
	req, err := http.NewRequestWithContext(upstreamCtx, http.MethodPost, buildOpenAIEndpointURL(base, path), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", firstNonEmpty(c.GetHeader("Content-Type"), "application/json"))
	req.Header.Set("Accept", "application/json")
	if tool == DeepSeekToolTTS {
		req.Header.Set("Accept", "audio/*, application/octet-stream, application/json")
	}
	SetActualOpenAIUpstreamEndpoint(c, path)
	started := time.Now()
	resp, err := s.doOpenAIUpstream(req, resolveAccountProxyURL(account), account)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		// POST 可能已被上游接受，连接异常不能安全重发。
		return nil, fmt.Errorf("DeepSeek tool request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, s.writeDeepSeekToolError(ctx, c, account, resp)
	}
	result := &OpenAIForwardResult{
		// 每次调用的账单独立；同一笔结算重试复用该 ID，客户端请求头不能决定账单 ID。
		RequestID: deepSeekToolBillingIDPrefix + generateRequestID(), UpstreamHeaders: resp.Header,
		Model: tool.Model(), UpstreamEndpoint: path,
	}
	var units int
	if tool == DeepSeekToolTTS && deepSeekIsAudioResponse(resp.Header.Get("Content-Type")) {
		s.setDeepSeekToolResponseHeaders(c, resp.Header, true)
		if resp.ContentLength > 0 {
			c.Header("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
		}
		result.Stream = true
		audio, disconnected, err := streamDeepSeekToolAudio(ctx, c, resp.Body)
		if err != nil {
			return nil, err
		}
		if audio {
			units = input.ReserveUnits
		}
		result.ClientDisconnect = disconnected
	} else {
		limit := min(resolveUpstreamResponseReadLimit(s.cfg), 4<<20)
		read := func() ([]byte, error) { return readUpstreamResponseBodyLimited(resp.Body, limit) }
		if tool == DeepSeekToolOCR {
			s.setDeepSeekToolResponseHeaders(c, resp.Header, true)
			result.Stream = true
			limit = min(resolveUpstreamResponseReadLimit(s.cfg), 64<<20)
			read = func() ([]byte, error) {
				data, disconnected, err := readDeepSeekToolOCR(c, resp.Body, limit)
				result.ClientDisconnect = disconnected
				return data, err
			}
		}
		data, err := read()
		if err != nil {
			return nil, err
		}
		if !gjson.ValidBytes(data) || !gjson.ParseBytes(data).IsObject() {
			return nil, errors.New("Upstream did not return a valid tool response")
		}
		if gjson.GetBytes(data, "error").Exists() {
			message := sanitizeOpenAIPassthroughClientErrorText(account, extractUpstreamErrorMessage(data))
			setOpsUpstreamError(c, http.StatusOK, message, "")
			if !result.ClientDisconnect {
				writeDeepSeekToolClientError(c, http.StatusBadGateway, message)
			}
			return nil, nil
		}
		units = deepSeekToolResultUnits(tool, data)
		if units == 0 && (tool == DeepSeekToolASR || tool == DeepSeekToolOCR || tool == DeepSeekToolTTS) {
			return nil, errors.New("Upstream tool response was missing a billable result")
		}
		if !c.Writer.Written() {
			s.setDeepSeekToolResponseHeaders(c, resp.Header, tool == DeepSeekToolOCR)
			c.Header("Content-Type", "application/json")
		}
		if !result.ClientDisconnect {
			_, writeErr := c.Writer.Write(data)
			result.ClientDisconnect = writeErr != nil
		}
	}
	if units == 0 {
		return nil, nil
	}
	result.Duration = time.Since(started)
	result.deepSeekToolUsage = &deepSeekToolUsage{quote: quote, units: units}
	return result, nil
}

func (s *OpenAIGatewayService) writeDeepSeekToolError(ctx context.Context, c *gin.Context, account *Account, resp *http.Response) error {
	status := resp.StatusCode
	if status < 400 {
		return fmt.Errorf("Unexpected upstream tool status: %d", status)
	}
	data, err := readUpstreamResponseBodyLimited(resp.Body, min(resolveUpstreamResponseReadLimit(s.cfg), 1<<20))
	if err != nil {
		return err
	}
	message := sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(data))
	setOpsUpstreamError(c, status, message, "")
	// 只在供应商明确拒绝受理时切换账号；工具权限和速率不等同于模型账号故障。
	switch status {
	case http.StatusUnauthorized, http.StatusPaymentRequired:
		s.handleFailoverSideEffects(ctx, resp, account, data)
		return newOpenAIUpstreamFailoverError(status, resp.Header, data, message, false)
	case http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests:
		return &UpstreamFailoverError{
			StatusCode: status, ResponseHeaders: resp.Header.Clone(), ResponseBody: data,
			Stage: GatewayFailureStageRequestCompatibility, Scope: GatewayFailureScopeRequest,
		}
	}
	writeDeepSeekToolClientError(c, status, sanitizeOpenAIPassthroughClientErrorText(account, message))
	return nil
}

func writeDeepSeekToolClientError(c *gin.Context, status int, message string) {
	kind := "upstream_error"
	if status >= 500 || message == "" {
		message = "Upstream tool request failed"
	}
	if status >= 400 && status < 500 {
		kind = "invalid_request_error"
	}
	c.JSON(status, gin.H{"error": gin.H{"type": kind, "message": message}})
}

func (s *OpenAIGatewayService) setDeepSeekToolResponseHeaders(c *gin.Context, headers http.Header, stream bool) {
	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), headers, s.responseHeaderFilter)
	c.Header("Content-Type", firstNonEmpty(headers.Get("Content-Type"), "application/json"))
	c.Writer.Header().Del("Content-Length")
	if stream {
		c.Header("X-Accel-Buffering", "no")
	}
}

func deepSeekIsAudioResponse(contentType string) bool {
	mimeType, _, err := mime.ParseMediaType(contentType)
	return err == nil && (strings.HasPrefix(mimeType, "audio/") || mimeType == "application/octet-stream")
}

func streamDeepSeekToolAudio(clientCtx context.Context, c *gin.Context, r io.Reader) (hasAudio, disconnected bool, err error) {
	buf := make([]byte, 32<<10)
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			hasAudio = true
			if _, err := c.Writer.Write(buf[:n]); err != nil {
				return true, true, nil
			}
			c.Writer.Flush()
		}
		if clientCtx.Err() != nil {
			return hasAudio, true, nil
		}
		if readErr == io.EOF {
			if !hasAudio {
				return false, false, errors.New("Upstream tool returned no audio")
			}
			return hasAudio, false, nil
		}
		if readErr != nil {
			return hasAudio, false, readErr
		}
	}
}

func readDeepSeekToolOCR(c *gin.Context, r io.Reader, limit int64) (data []byte, disconnected bool, err error) {
	reader := bufio.NewReaderSize(r, 32<<10)
	// 上游用换行保活。先透传保活，再核验完整 JSON 后输出正文和结算页数。
	var prefixBytes int64
	for {
		if _, err := reader.Peek(1); err != nil {
			return nil, disconnected, err
		}
		prefix, _ := reader.Peek(reader.Buffered())
		size := len(prefix) - len(bytes.TrimLeft(prefix, " \r\n\t"))
		prefixBytes += int64(size)
		if prefixBytes >= limit {
			return nil, disconnected, ErrUpstreamResponseBodyTooLarge
		}
		if size > 0 {
			if !disconnected {
				_, writeErr := c.Writer.Write(prefix[:size])
				disconnected = writeErr != nil
				if !disconnected {
					c.Writer.Flush()
				}
			}
			_, _ = reader.Discard(size)
		}
		if size != len(prefix) {
			break
		}
	}
	data, err = readUpstreamResponseBodyLimited(reader, limit-prefixBytes)
	return data, disconnected, err
}

func deepSeekToolResultUnits(tool DeepSeekTool, body []byte) int {
	switch tool {
	case DeepSeekToolSearch:
		results := gjson.GetBytes(body, "results")
		if results.IsArray() && len(results.Array()) > 0 {
			return 1
		}
	case DeepSeekToolFetch:
		content := gjson.GetBytes(body, "content")
		if content.Type == gjson.String && strings.TrimSpace(content.Str) != "" {
			return 1
		}
	case DeepSeekToolOCR:
		pages := gjson.GetBytes(body, "page_count")
		count := pages.Int()
		if pages.Type == gjson.Number && pages.Num == float64(count) && count > 0 && count <= deepSeekOCRMaxPages {
			return int(count)
		}
	case DeepSeekToolASR:
		ms := gjson.GetBytes(body, "duration_ms")
		if gjson.GetBytes(body, "text").Type == gjson.String && ms.Type == gjson.Number && ms.Num > 0 && ms.Num <= 1000*deepSeekASRMaxSeconds {
			return int(math.Ceil(ms.Num / 1000))
		}
	}
	return 0
}
