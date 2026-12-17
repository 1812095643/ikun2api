package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/apicompat"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
)

// compatMessagesBody 复用现有协议转换器，不在渠道内维护第二套工具或消息转换。
func (s *GatewayService) compatMessagesBody(raw []byte, protocol string) ([]byte, apicompat.ResponsesClientToolMapping, error) {
	var request apicompat.ResponsesRequest
	var mapping apicompat.ResponsesClientToolMapping
	if protocol == "chat_completions" {
		var chat apicompat.ChatCompletionsRequest
		if err := json.Unmarshal(raw, &chat); err != nil {
			return nil, mapping, err
		}
		converted, err := chatCompletionsToResponses(s.cfg, &chat)
		if err != nil {
			return nil, mapping, err
		}
		request = *converted
	} else {
		normalized, _, err := normalizeOpenAIResponsesLegacyIngressWithConfig(s.cfg, raw)
		if err != nil {
			return nil, mapping, err
		}
		adapted, clientTools, err := adaptResponsesClientToolsForAnthropic(normalized)
		if err != nil {
			return nil, mapping, err
		}
		mapping = clientTools
		if err := json.Unmarshal(adapted, &request); err != nil {
			return nil, mapping, err
		}
	}
	converted, err := apicompat.ResponsesToAnthropicRequest(&request, apicompat.ResponsesToAnthropicOptions{SkipNativeModelPolicy: true, AllowImageURLs: true})
	if err != nil {
		return nil, mapping, err
	}
	var effort string
	if request.Reasoning != nil {
		effort = request.Reasoning.Effort
	}
	if protocol == "responses" {
		if _, turnEffort := latestResponsesInputEffort(raw, nil); turnEffort != "" {
			effort = turnEffort
		}
	}
	if effort != "" {
		// 通用转换可能将 xhigh 合并到 max，Web 出站时必须区分两个档位。
		if converted.OutputConfig == nil {
			converted.OutputConfig = &apicompat.AnthropicOutputConfig{}
		}
		converted.OutputConfig.Effort = effort
	}
	// 两个兼容入口先统一成 Responses 格式，只将客户端声明的输出契约带入本轮。
	if request.Text != nil && len(request.Text.Format) > 0 {
		var format struct {
			Type   string          `json:"type"`
			Schema json.RawMessage `json:"schema"`
		}
		if err = json.Unmarshal(request.Text.Format, &format); err != nil {
			return nil, mapping, err
		}
		if format.Type == "json_object" {
			format.Type = "json_schema"
			format.Schema = json.RawMessage(`{"type":"object"}`)
		}
		if format.Type == "json_schema" {
			if converted.OutputConfig == nil {
				converted.OutputConfig = &apicompat.AnthropicOutputConfig{}
			}
			converted.OutputConfig.Format, err = json.Marshal(format)
			if err != nil {
				return nil, mapping, err
			}
		}
	}
	// 内部使用 Messages SSE，交付层再按调用方选择输出流式或完整结果。
	converted.Stream = true
	body, err := json.Marshal(converted)
	return body, mapping, err
}

func (s *GatewayService) PrepareClaudeWebCompatibleSession(ctx context.Context, c *gin.Context, parsed *ParsedRequest, userID int64, protocol string) (context.Context, error) {
	if s.settingService == nil || s.settingService.claudeWeb == nil {
		return ctx, nil
	}
	// 和原生 Messages 共用可信范围、持久绑定及原分组内的换号恢复。
	body, _, err := s.compatMessagesBody(parsed.Body.Bytes(), protocol)
	if err != nil {
		return ctx, &claudeweb.RequestError{Message: "Unable to convert request. Please check the request parameters.", Cause: err}
	}
	messages, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
	if err != nil {
		return ctx, &claudeweb.RequestError{Message: "Invalid request. Please check the request parameters.", Cause: err}
	}
	messages.GroupID, messages.SessionContext = parsed.GroupID, parsed.SessionContext
	messages.MetadataUserID = parsed.MetadataUserID
	return s.PrepareClaudeWebSession(ctx, c, messages, userID)
}

type claudeWebCompatWriter struct {
	*responsesWebSearchRoundWriter
	pipe  *io.PipeWriter
	ready chan struct{}
	once  sync.Once
}

func (w *claudeWebCompatWriter) WriteHeaderNow() {
	w.responsesWebSearchRoundWriter.WriteHeaderNow()
	w.once.Do(func() { close(w.ready) })
}
func (w *claudeWebCompatWriter) Write(data []byte) (int, error) {
	w.WriteHeaderNow()
	n, err := w.pipe.Write(data)
	w.size += n
	return n, err
}
func (w *claudeWebCompatWriter) WriteString(data string) (int, error) { return w.Write([]byte(data)) }
func (w *claudeWebCompatWriter) Flush()                               { w.WriteHeaderNow() }

func (s *GatewayService) forwardClaudeWebCompatible(ctx context.Context, c *gin.Context, account *Account, raw []byte, parsed *ParsedRequest, protocol string) (*ForwardResult, error) {
	body, mapping, err := s.compatMessagesBody(raw, protocol)
	if err != nil {
		if protocol == "responses" {
			writeResponsesError(c, http.StatusBadRequest, "invalid_request_error", "Unable to convert request.")
		} else {
			writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", "Unable to convert request.")
		}
		return nil, err
	}
	messages, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
	if err != nil {
		return nil, err
	}
	messages.GroupID, messages.SessionContext = parsed.GroupID, parsed.SessionContext
	messages.MetadataUserID = parsed.MetadataUserID
	messages.OnUpstreamAccepted = parsed.OnUpstreamAccepted
	start := time.Now()
	reader, writer := io.Pipe()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer reader.Close()
	inner := c.Copy()
	inner.Request = c.Request.WithContext(ctx)
	sink := &claudeWebCompatWriter{
		responsesWebSearchRoundWriter: &responsesWebSearchRoundWriter{header: make(http.Header), status: http.StatusOK, size: -1},
		pipe:                          writer, ready: make(chan struct{}),
	}
	inner.Writer = sink
	type outcome struct {
		result *ForwardResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		var turnEffort string
		if protocol == "responses" {
			_, turnEffort = latestResponsesInputEffort(raw, nil)
		}
		result, err := s.settingService.claudeWeb.forward(ctx, inner, account, messages, turnEffort != "")
		var switchAccount *claudeWebAccountSwitch
		if errors.As(err, &switchAccount) {
			sink.WriteHeader(http.StatusServiceUnavailable)
		}
		sink.WriteHeaderNow()
		_ = writer.Close()
		done <- outcome{result, err}
	}()
	select {
	case <-ctx.Done():
		_ = reader.CloseWithError(ctx.Err())
		return nil, ctx.Err()
	case <-sink.ready:
	}
	response := &http.Response{StatusCode: sink.status, Header: sink.header.Clone(), Body: reader}
	if response.StatusCode >= http.StatusBadRequest {
		_, _ = io.Copy(io.Discard, io.LimitReader(reader, 1<<20))
		completed := <-done
		copyClaudeWebOps(c, inner)
		var switchAccount *claudeWebAccountSwitch
		if errors.As(completed.err, &switchAccount) {
			return nil, completed.err
		}
		status := response.StatusCode
		message := claudeWebClientMessage(status, completed.err)
		if retryAfter := response.Header.Get("Retry-After"); retryAfter != "" && !c.Writer.Written() {
			c.Header("Retry-After", retryAfter)
		}
		if protocol == "responses" {
			writeResponsesError(c, status, claudeWebErrorType(status), message)
		} else {
			writeChatCompletionsError(c, status, claudeWebErrorType(status), message)
		}
		return completed.result, completed.err
	}
	var convertErr error
	if protocol == "responses" {
		if parsed.Stream {
			_, convertErr = s.handleResponsesStreamingResponse(response, c, parsed.Model, account.GetMappedModel(parsed.Model), nil, start, mapping)
		} else {
			_, convertErr = s.handleResponsesBufferedStreamingResponse(response, c, parsed.Model, account.GetMappedModel(parsed.Model), nil, start, mapping)
		}
	} else if parsed.Stream {
		_, convertErr = s.handleCCStreamingFromAnthropic(response, c, parsed.Model, account.GetMappedModel(parsed.Model), nil, start)
	} else {
		_, convertErr = s.handleCCBufferedFromAnthropic(response, c, parsed.Model, account.GetMappedModel(parsed.Model), nil, start)
	}
	// 转换中断时关闭管道并等待生成端保存检查点，避免遗留阻塞写入。
	_ = reader.CloseWithError(convertErr)
	if convertErr != nil {
		cancel()
	}
	completed := <-done
	copyClaudeWebOps(c, inner)
	if completed.result != nil {
		completed.result.Stream = parsed.Stream
	}
	return completed.result, errors.Join(completed.err, convertErr)
}

func copyClaudeWebOps(target, source *gin.Context) {
	for _, key := range []string{OpsUpstreamStatusCodeKey, OpsUpstreamErrorMessageKey, OpsUpstreamErrorDetailKey, OpsUpstreamErrorsKey, OpsStreamErrorKey, OpsStreamErrorsKey} {
		if value, exists := source.Get(key); exists {
			target.Set(key, value)
		}
	}
	if HasOpsClientBusinessLimited(source) {
		MarkOpsClientBusinessLimited(target, OpsClientBusinessLimitedReason(source))
	}
}
