package handler

import (
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"

	"github.com/gin-gonic/gin"
)

func (h *UserHandler) ListLoginSessions(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	sessions, err := h.authService.ListLoginSessions(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, struct {
		CurrentID string                 `json:"current_id"`
		Sessions  []service.LoginSession `json:"sessions"`
	}{CurrentID: c.GetString(middleware.ContextKeySessionID), Sessions: sessions})
}

func (h *UserHandler) RevokeLoginSession(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	currentID := c.GetString(middleware.ContextKeySessionID)
	if response.ErrorFrom(c, h.authService.RevokeLoginSession(c.Request.Context(), subject.UserID, currentID, c.Param("id"))) {
		return
	}
	response.Success(c, nil)
}

func (h *UserHandler) RevokeOtherLoginSessions(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if response.ErrorFrom(c, h.authService.RevokeOtherLoginSessions(c.Request.Context(), subject.UserID, c.GetString(middleware.ContextKeySessionID))) {
		return
	}
	response.Success(c, nil)
}
