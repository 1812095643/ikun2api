package handler

import (
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// SetupAssistant serves the generated profile and the exact matching ZIP.
// Both endpoints use the console's existing authentication and rate limits.
func (h *SettingHandler) SetupAssistant(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	b, err := h.settingService.SetupAssistant(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "Setup assistant configuration unavailable")
		return
	}
	if c.Param("file") != "" {
		if b == nil || c.Param("file") != "skill.zip" {
			response.NotFound(c, "Setup assistant unavailable")
			return
		}
		if c.Query("revision") != b.Profile.Revision {
			response.Error(c, http.StatusConflict, "Reload setup assistant")
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", `attachment; filename="setup-assistant.zip"`)
		c.Data(http.StatusOK, "application/zip", b.Archive)
		return
	}
	if b == nil {
		response.Success(c, gin.H{"enabled": false})
		return
	}
	response.Success(c, b.Profile)
}
