package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/MACOS-DO/sub4api/internal/pkg/ip"
	middleware2 "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func (h *OpenAIGatewayHandler) DeepSeekTool(tool service.DeepSeekTool) gin.HandlerFunc {
	return func(c *gin.Context) {
		h.deepSeekTool(c, tool)
	}
}

func (h *OpenAIGatewayHandler) deepSeekTool(c *gin.Context, tool service.DeepSeekTool) {
	streamStarted := false
	defer h.recoverResponsesPanic(c, &streamStarted)
	setOpenAIClientTransportHTTP(c)
	requestStart := time.Now()
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if apiKey.Group == nil || apiKey.Group.Platform != service.PlatformDeepseek || apiKey.GroupID == nil {
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalFeatureGate)
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "This tool is only available for DeepSeek groups")
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}
	reqLog := requestLogger(c, "handler.openai_gateway.deepseek_tool",
		zap.String("tool", string(tool)), zap.Int64("user_id", subject.UserID), zap.Int64("api_key_id", apiKey.ID))
	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}
	stream := tool == service.DeepSeekToolTTS || tool == service.DeepSeekToolOCR
	setOpsRequestContext(c, tool.Model(), stream)
	setOpsEndpointContext(c, "", int16(service.RequestTypeFromLegacy(stream, false)))
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if !handleRequestBodyReadError(c, reqLog, err) {
			status, message := requestBodyReadFailure(reqLog, c.Request, err)
			h.errorResponse(c, status, "invalid_request_error", message)
		}
		return
	}
	input, err := tool.ParseRequest(c.GetHeader("Content-Type"), body)
	if err != nil {
		if !handleRequestBodyReadError(c, reqLog, err) {
			var sizeError *http.MaxBytesError
			if errors.As(err, &sizeError) {
				h.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", pkghttputil.BodyTooLargeMessage(sizeError.Limit))
			} else {
				h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
			}
		}
		return
	}
	if input.AuditText != "" {
		auditBody, _ := json.Marshal(map[string]any{
			"messages": []map[string]string{{"role": "user", "content": input.AuditText}},
		})
		if decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, service.ContentModerationProtocolOpenAIChat, tool.Model(), auditBody); decision != nil && !decision.AllowNextStage {
			h.openAISecurityAuditError(c, decision)
			return
		}
	}

	clientCtx := c.Request.Context()
	ctx := h.gatewayService.WithDeepSeekToolPricing(clientCtx, apiKey, tool)
	ctx = service.WithOpenAIProfitControlSuppressed(ctx)
	// 识别任务受理后即使客户端断开仍会结算；在途槽位随实际处理结束释放。
	recognition := tool == service.DeepSeekToolOCR || tool == service.DeepSeekToolASR
	var cancel context.CancelFunc
	var stopClientCancel func() bool
	if recognition {
		ctx, cancel = context.WithCancel(context.WithoutCancel(ctx))
		stopClientCancel = context.AfterFunc(clientCtx, cancel)
		defer func() { stopClientCancel(); cancel() }()
	}
	c.Request = c.Request.WithContext(ctx)
	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	service.SetOpsLatencyMs(c, service.OpsAuthLatencyMsKey, time.Since(requestStart).Milliseconds())
	releaseUser, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &streamStarted, reqLog)
	if !acquired {
		return
	}
	if releaseUser != nil {
		defer releaseUser()
	}
	writeBillingError := func(err error) {
		status, code, message, retryAfter := billingErrorDetails(err)
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
		}
		h.errorResponse(c, status, code, message)
	}
	if err := h.billingCacheService.CheckBillingEligibility(ctx, apiKey.User, apiKey, apiKey.Group, subscription, service.QuotaPlatform(ctx, apiKey)); err != nil {
		writeBillingError(err)
		return
	}
	done, err := reserveInflightBalance(c, h.billingCacheService, h.gatewayService, apiKey, subscription, service.InflightEstimateRequest{
		Model: tool.Model(), Kind: service.InflightEstimateDeepSeekTool, Units: input.ReserveUnits,
	})
	if err != nil {
		writeBillingError(err)
		return
	}
	defer done()
	ctx = c.Request.Context()

	routingStart := time.Now()
	failed := make(map[int64]struct{})
	var last *service.UpstreamFailoverError
	for switches := 0; ; switches++ {
		if clientCtx.Err() != nil {
			return
		}
		// 原生工具没有 model，不能拿固定的聊天模型名来决定哪些 DeepSeek 账号可用。
		selection, _, err := h.gatewayService.SelectAccountWithSchedulerForCapability(ctx, apiKey.GroupID, "", "", "", failed,
			service.OpenAIUpstreamTransportHTTPSSE, service.OpenAIEndpointCapabilityDeepSeekTool, false, false, false, service.PlatformDeepseek)
		if err != nil || selection == nil || selection.Account == nil {
			if clientCtx.Err() != nil {
				return
			}
			if last != nil {
				h.handleFailoverExhausted(c, last, false)
			} else {
				markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
				h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "No available accounts for this tool")
			}
			return
		}
		account := selection.Account
		if rejectSelectedAccountIfModerated(c, account.ID, selectionReleaseFunc(selection), h.openAISecurityAuditError) {
			return
		}
		setOpsSelectedAccount(c, account.ID, account.Platform)
		releaseAccount, status := h.acquireResponsesAccountSlot(c, apiKey.GroupID, "", selection, false, &streamStarted, reqLog)
		if status != openAISlotAcquireOK {
			return
		}
		service.SetOpsLatencyMs(c, service.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())
		writerSize := c.Writer.Size()
		result, err := func() (*service.OpenAIForwardResult, error) {
			if releaseAccount != nil {
				defer releaseAccount()
			}
			if recognition {
				stopClientCancel()
			}
			if clientCtx.Err() != nil {
				return nil, clientCtx.Err()
			}
			started := time.Now()
			observeGatewayForwardStart(c, started)
			defer func() {
				service.SetOpsLatencyMs(c, service.OpsResponseLatencyMsKey, time.Since(started).Milliseconds())
			}()
			return h.gatewayService.ForwardDeepSeekTool(ctx, c, account, tool, input, body)
		}()
		if result != nil {
			result.ClientDisconnect = result.ClientDisconnect || clientCtx.Err() != nil
			h.gatewayService.ReportOpenAIAccountScheduleResult(account, tool.Model(), true, nil)
			h.recordDeepSeekToolUsage(c, reqLog, apiKey, account, subscription, body, result, requestStart)
		}
		if err == nil || clientCtx.Err() != nil {
			return
		}
		var failure *service.UpstreamFailoverError
		if c.Writer.Size() == writerSize && errors.As(err, &failure) {
			if failure.ShouldReportAccountScheduleFailure() {
				h.gatewayService.ReportOpenAIAccountScheduleResult(account, tool.Model(), false, nil, failure)
			}
			if !failure.ShouldRetryNextAccount() || switches >= h.maxAccountSwitches {
				h.handleFailoverExhausted(c, failure, false)
				return
			}
			h.gatewayService.RecordOpenAIAccountSwitch()
			failed[account.ID], last = struct{}{}, failure
			if recognition {
				stopClientCancel = context.AfterFunc(clientCtx, cancel)
			}
			continue
		}
		reqLog.Warn("deepseek_tool.forward_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		service.SetOpsUpstreamError(c, http.StatusBadGateway, "Upstream tool request did not complete", "")
		if c.Writer.Size() == writerSize {
			h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Upstream tool request failed")
		} else if tool == service.DeepSeekToolOCR {
			// 已发出的只是 JSON 前导空白，仍可给客户端一个可解析的错误响应。
			h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Upstream recognition did not complete")
		}
		return
	}
}

func (h *OpenAIGatewayHandler) recordDeepSeekToolUsage(c *gin.Context, reqLog *zap.Logger, key *service.APIKey,
	account *service.Account, subscription *service.UserSubscription, body []byte, result *service.OpenAIForwardResult, pricingAt time.Time) {
	mapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), key.GroupID, result.Model)
	input := &service.OpenAIRecordUsageInput{
		Result: result, APIKey: key, User: key.User, Account: account, Subscription: subscription,
		InboundEndpoint: result.UpstreamEndpoint, UpstreamEndpoint: result.UpstreamEndpoint,
		UserAgent: c.GetHeader("User-Agent"), IPAddress: ip.GetClientIP(c),
		RequestPayloadHash: service.HashUsageRequestPayload(body), APIKeyService: h.apiKeyService,
		QuotaPlatform: service.QuotaPlatform(c.Request.Context(), key), PricingAt: pricingAt,
		ChannelUsageFields: service.ChannelUsageFields{ChannelID: mapping.ChannelID},
	}
	h.submitMandatoryUsageRecordTask(c.Request.Context(), func(ctx context.Context) {
		if err := h.gatewayService.RecordUsage(ctx, input); err != nil {
			reqLog.Error("deepseek_tool.record_usage_failed", zap.Int64("account_id", account.ID), zap.Error(err))
		}
	})
}
