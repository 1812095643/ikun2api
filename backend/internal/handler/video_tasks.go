package handler

import (
	"bytes"
	"database/sql"
	"errors"
	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func (h *OpenAIGatewayHandler) videoError(c *gin.Context, e error) {
	if c.Writer.Written() {
		return
	}
	code := 400
	msg := e.Error()
	switch {
	case errors.Is(e, service.ErrVideoConflict), errors.Is(e, service.ErrVideoChanged):
		code = 409
	case errors.Is(e, sql.ErrNoRows):
		code = 404
		msg = "视频任务不存在"
	case errors.Is(e, service.ErrVideoBusy):
		code = 429
		c.Header("Retry-After", "3")
	case errors.Is(e, service.ErrVideoFunds):
		code = 402
	case strings.Contains(msg, "SQLSTATE") || strings.Contains(msg, "redis:") || strings.Contains(msg, "tcp ") || strings.Contains(msg, "context deadline"):
		code = 503
		msg = "视频任务服务暂不可用"
	}
	h.errorResponse(c, code, "video_error", msg)
}
func (h *OpenAIGatewayHandler) Video(c *gin.Context, op string) bool {
	if h == nil || h.gatewayService == nil || h.gatewayService.Videos == nil {
		return false
	}
	v := h.gatewayService.Videos
	ctx := c.Request.Context()
	k, ok := middleware.GetAPIKeyFromContext(c)
	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if !ok || !authed || k.Group == nil || subject.UserID != k.UserID {
		h.errorResponse(c, 403, "permission_error", "请检查分组权限")
		return true
	}
	c.Header("Cache-Control", "private, no-store")
	if op == "ark" && c.Request.Method == http.MethodGet && c.Param("task_id") == "" {
		data, e := v.ListArk(ctx, k, c.Request.URL.Query())
		if e != nil {
			h.videoError(c, e)
		} else {
			c.JSON(200, data)
		}
		return true
	}
	if c.Request.Method != "POST" {
		id := firstNonEmptyString(c.Param("request_id"), c.Param("task_id"))
		t, e := v.Lookup(ctx, k.UserID, k.ID, k.Group.ID, id)
		if errors.Is(e, sql.ErrNoRows) && op != service.PlatformMiniMax && !strings.HasPrefix(id, "vid_") {
			return false
		}
		if e != nil {
			h.videoError(c, e)
			return true
		}
		// 原生查询只读各自创建的任务。文件端点仍共用本地归属校验。
		wrongNative := op != "content" && t.Operation != op && (op == service.PlatformMiniMax || t.Operation == service.PlatformMiniMax || t.Native && t.Operation == "ark")
		if (t.Ark != nil && t.Ark.Deleted) || wrongNative || op == "ark" && t.Connection.Protocol != "ark" {
			h.videoError(c, sql.ErrNoRows)
			return true
		}
		if !k.Group.ModelAllowlist.Allows(t.Model) {
			h.errorResponse(c, 403, "permission_error", "当前分组未开放此视频模型")
			return true
		}
		if op == "content" {
			if err := v.Download(ctx, c.Writer, c.Request.Header, t); err != nil {
				h.videoError(c, err)
			}
			return true
		}
		if c.Request.Method == "DELETE" {
			if err := v.Delete(ctx, t); err != nil {
				h.videoError(c, err)
			} else {
				if op == "ark" {
					c.JSON(200, gin.H{"Result": gin.H{}})
				} else {
					c.Status(204)
				}
			}
			return true
		}
		c.JSON(200, v.Describe(ctx, t, false))
		return true
	}
	body, e := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if e != nil {
		h.errorResponse(c, 400, "invalid_request_error", "请检查视频请求体大小")
		return true
	}
	m, e := service.ParseVideoInput(c.GetHeader("Content-Type"), body)
	if e != nil {
		h.videoError(c, e)
		return true
	}
	model, _ := m["model"].(string)
	setOpsRequestContext(c, model, false)
	setOpsEndpointContext(c, "", int16(service.RequestTypeSync))
	reqLog := requestLogger(c, "handler.video")
	sub, _ := middleware.GetSubscriptionFromContext(c)
	if op == "" && strings.HasSuffix(c.Request.URL.Path, "/generations") {
		op = "generations"
	}
	if op == "ark" {
		if _, e = service.ParseSeedanceRequest(body); e != nil {
			h.videoError(c, e)
			return true
		}
	}
	if decision := h.checkSecurityAudit(c, reqLog, k, subject, service.ContentModerationProtocolOpenAIImages, model, body); decision != nil && !decision.AllowNextStage {
		h.openAISecurityAuditError(c, decision)
		return true
	}
	t, e := v.Create(ctx, k, 0, op, strings.TrimSpace(c.GetHeader("Idempotency-Key")), m, false, func(a *service.Account) error {
		if a.IsGrokOAuth() {
			eligible, _, err := h.ensureGrokMediaAccountEligibility(ctx, a)
			if err != nil || !eligible {
				return service.ErrVideoIneligible
			}
		}
		if err := service.CheckAccountContentModeration(ctx, c, a); err != nil {
			return err
		}
		return h.billingCacheService.CheckBillingEligibility(ctx, k.User, k, k.Group, sub, service.QuotaPlatform(ctx, k))
	})
	if errors.Is(e, service.ErrVideoLegacy) {
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		return false
	}
	if e != nil {
		h.videoError(c, e)
		return true
	}
	setOpsSelectedAccount(c, t.Account, t.Platform)
	code := http.StatusOK
	if t.Phase == "releasing" {
		code = 400
	}
	if op == "ark" {
		if t.Remote != "" {
			c.JSON(http.StatusOK, gin.H{"id": t.PublicID()})
			return true
		}
		status, code := http.StatusBadGateway, "UpstreamUnavailable"
		if t.Ark != nil && t.Ark.HTTPStatus >= 400 && t.Ark.HTTPStatus < 500 {
			status = t.Ark.HTTPStatus
			if t.Ark.ErrorCode != "" {
				code = t.Ark.ErrorCode
			}
		}
		c.JSON(status, gin.H{"error": gin.H{"code": code, "message": t.Reason}})
		return true
	}
	if op == service.PlatformMiniMax {
		if t.Remote == "" {
			h.videoError(c, errors.New(t.Reason))
		} else {
			c.JSON(code, gin.H{"task_id": t.PublicID()})
		}
		return true
	}
	c.JSON(code, v.Describe(ctx, t, false))
	return true
}
func (h *OpenAIGatewayHandler) VideoPreview(c *gin.Context) {
	id := c.Param("id")
	token, e := c.Cookie("video_preview")
	v := h.gatewayService.Videos
	ctx := c.Request.Context()
	if e != nil || token == "" || v == nil || v.PreviewTicket(ctx, id, token) == "" {
		c.Status(403)
		return
	}
	t, e := v.AdminTask(ctx, id)
	if e != nil || !t.Admin || !t.Ready() {
		c.Status(404)
		return
	}
	if err := v.Download(ctx, c.Writer, c.Request.Header, t); err != nil {
		h.videoError(c, err)
	}
}
func (h *OpenAIGatewayHandler) videoTestResponse(c *gin.Context, v *service.VideoTasks, t *service.VideoTask) {
	ctx := c.Request.Context()
	if t.Admin && t.Ready() && t.Delivery == "proxy" {
		token := v.PreviewTicket(ctx, t.ID, "")
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie("video_preview", token, 600, "/api/v1/video-test-preview/"+t.ID, "", c.Request.TLS != nil, true)
	}
	response.Success(c, v.Describe(ctx, t, true))
}
func (h *OpenAIGatewayHandler) VideoPanel(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			response.Error(c, 401, "请重新登录")
			return
		}
		ctx := c.Request.Context()
		v := h.gatewayService.Videos
		if v == nil {
			response.Error(c, 503, "视频服务暂不可用")
			return
		}
		c.Header("Cache-Control", "private, no-store")
		id := c.Param("id")
		if admin && c.Request.Method == "PUT" {
			var plan service.VideoTariff
			if c.ShouldBindJSON(&plan) != nil {
				response.Error(c, 400, "请检查流量费用配置")
				return
			}
			if err := v.SaveTariff(ctx, plan); err != nil {
				h.videoError(c, err)
				return
			}
			response.Success(c, plan)
			return
		}
		if admin && c.Request.Method == "POST" && id == "" {
			var m map[string]any
			if c.ShouldBindJSON(&m) != nil {
				response.Error(c, 400, "请检查请求格式")
				return
			}
			account, _ := strconv.ParseInt(c.Query("account_id"), 10, 64)
			if account <= 0 {
				response.Error(c, 400, "请选择账号")
				return
			}
			quote := c.Query("quote") == "1"
			t, e := v.Create(ctx, &service.APIKey{UserID: subject.UserID}, account, "", c.GetHeader("Idempotency-Key"), m, quote, nil)
			if e != nil {
				h.videoError(c, e)
				return
			}
			h.videoTestResponse(c, v, t)
			return
		}
		if admin && id != "" {
			t, e := v.AdminTask(ctx, id)
			if e != nil {
				h.videoError(c, e)
				return
			}
			if c.Request.Method == "POST" {
				var in struct{ Action, Reason, Remote string }
				if c.ShouldBindJSON(&in) != nil {
					response.Error(c, 400, "请填写处理原因")
					return
				}
				if e = v.Reconcile(ctx, t, subject.UserID, in.Action, in.Reason, in.Remote); e != nil {
					h.videoError(c, e)
					return
				}
			}
			if strings.HasSuffix(c.Request.URL.Path, "/content") {
				if !t.Admin {
					response.Error(c, 403, "仅允许预览测试任务")
					return
				}
				if err := v.Download(ctx, c.Writer, c.Request.Header, t); err != nil {
					h.videoError(c, err)
				}
				return
			}
			h.videoTestResponse(c, v, t)
			return
		}
		data, e := v.List(ctx, subject.UserID, admin, c.Request.URL.Query())
		if e != nil {
			h.videoError(c, e)
			return
		}
		response.Success(c, data)
	}
}
