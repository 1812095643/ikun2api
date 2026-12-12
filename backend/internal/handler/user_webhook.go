package handler

import (
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *UserHandler) webhookUserID(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请先登录")
		return 0, false
	}
	if h.userWebhooks == nil {
		response.Error(c, http.StatusServiceUnavailable, "Webhook 暂时无法使用")
		return 0, false
	}
	return subject.UserID, true
}

func (h *UserHandler) ListNotifyWebhooks(c *gin.Context) {
	id, ok := h.webhookUserID(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	statuses, err := h.userWebhooks.List(c.Request.Context(), id)
	if !response.ErrorFrom(c, err) {
		response.Success(c, statuses)
	}
}

func (h *UserHandler) UpdateNotifyWebhook(c *gin.Context) {
	id, ok := h.webhookUserID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	var req struct {
		URL           *string                         `json:"url"`
		SigningSecret *string                         `json:"signing_secret"`
		Credential    *string                         `json:"credential"`
		Destination   *service.UserWebhookDestination `json:"destination"`
		Enabled       *bool                           `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请检查推送配置后重试")
		return
	}
	status, err := h.userWebhooks.Update(c.Request.Context(), id, c.Param("kind"), service.UserWebhookUpdate{
		URL: req.URL, SigningSecret: req.SigningSecret, Credential: req.Credential,
		Destination: req.Destination, Enabled: *req.Enabled,
	})
	c.Header("Cache-Control", "no-store")
	if !response.ErrorFrom(c, err) {
		response.Success(c, status)
	}
}

func (h *UserHandler) DeleteNotifyWebhook(c *gin.Context) {
	id, ok := h.webhookUserID(c)
	if ok && !response.ErrorFrom(c, h.userWebhooks.Delete(c.Request.Context(), id, c.Param("kind"))) {
		c.Status(http.StatusNoContent)
	}
}

func (h *UserHandler) TestNotifyWebhook(c *gin.Context) {
	id, ok := h.webhookUserID(c)
	if ok && !response.ErrorFrom(c, h.userWebhooks.TestSend(c.Request.Context(), id, c.Param("kind"))) {
		c.Status(http.StatusNoContent)
	}
}
