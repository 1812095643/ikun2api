package handler

import (
	"context"
	"mime"
	"net/http"
	"time"

	middleware "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

// SeedanceTasks exposes Ark's native asynchronous video task protocol.
func (h *OpenAIGatewayHandler) SeedanceTasks(c *gin.Context) {
	if c.Request.Method == http.MethodPost && c.GetHeader("Content-Type") != "" {
		mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "application/json" {
			h.errorResponse(c, http.StatusUnsupportedMediaType, "invalid_request_error", "Seedance requires application/json")
			return
		}
	}
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key.Group == nil || (key.Group.Platform != service.PlatformOpenAI && key.Group.Platform != service.PlatformComposite) {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "Seedance requires an OpenAI or composite group")
		return
	}
	setActualUpstreamEndpoint(c, EndpointSeedanceTasks)
	if h.Video(c, "ark") {
		return
	}
	if c.Request.Method == http.MethodGet && c.Param("task_id") == "" {
		h.errorResponse(c, 503, "video_error", "视频任务服务暂不可用")
		return
	}
	endpoint := service.SeedanceEndpointCreate
	taskID := ""
	if c.Request.Method != http.MethodPost {
		taskID = service.SeedanceTaskKey(c.Param("task_id"))
		endpoint = service.SeedanceEndpointStatus
		if c.Request.Method == http.MethodDelete {
			endpoint = service.SeedanceEndpointDelete
		}
	}
	h.handleGrokMedia(c, endpoint, taskID)
}

// 默认按 Ark 实际返回的 Token 计费。仅渠道明确启用视频价档后才按秒或按次结算。
// 同一任务多次查询沿用原有去重键。
func prepareSeedanceCompletionBilling(ctx context.Context, h *OpenAIGatewayHandler, key *service.APIKey, subject middleware.AuthSubject, taskID string, result *service.OpenAIForwardResult) *service.OpenAIForwardResult {
	if result == nil || (result.Usage.OutputTokens <= 0 && !result.SeedanceVideoDelivered) {
		return nil
	}
	pending, err := h.gatewayService.LoadGrokVideoPendingBilling(ctx, taskID, subject.UserID, key.ID)
	if err != nil || pending == nil {
		return nil
	}
	useVideoRate := result.SeedanceVideoDelivered && h.gatewayService.HasStructuredChannelVideoRate(ctx, key, firstNonEmptyString(pending.BillingModel, pending.Model))
	if !useVideoRate && result.Usage.OutputTokens <= 0 {
		return nil
	}
	claimed, err := h.gatewayService.ClaimGrokVideoBilling(ctx, taskID, subject.UserID, key.ID)
	if err != nil || !claimed {
		return nil
	}
	merged := *result
	if useVideoRate {
		merged.VideoCount = 1
		if merged.VideoDurationSeconds <= 0 {
			merged.VideoDurationSeconds = pending.VideoDurationSeconds
		}
		if merged.VideoResolution == "" {
			merged.VideoResolution = pending.VideoResolution
		}
		if merged.VideoWithAudio == nil {
			merged.VideoWithAudio = pending.VideoWithAudio
		}
	} else {
		merged.VideoCount = 0
	}
	merged.Model = pending.Model
	merged.BillingModel = firstNonEmptyString(pending.BillingModel, pending.Model)
	merged.UpstreamModel = firstNonEmptyString(pending.UpstreamModel, result.UpstreamModel)
	merged.RequestID = service.StableGrokVideoBillingRequestID(taskID)
	merged.ResponseID = taskID
	merged.Duration = service.GrokVideoE2EDuration(pending.CreatedAt, time.Now())
	return &merged
}
