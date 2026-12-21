package admin

import (
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) GetCodexDiagnosticFingerprint(c *gin.Context) {
	info, err := service.ModelTraceDiagnosticInfo()
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, info)
}

func (h *AccountHandler) RefreshCodexDiagnosticFingerprint(c *gin.Context) {
	if h.codexTicketSettings == nil {
		response.Error(c, http.StatusServiceUnavailable, "Fingerprint synchronization is unavailable")
		return
	}
	if err := h.codexTicketSettings.RefreshModelTraceDiagnostics(c.Request.Context()); err != nil {
		logger.LegacyPrintf("admin.modeltrace", "manual_sync_failed: err=%v", err)
		response.Error(c, http.StatusBadGateway, "ModelTrace could not be updated; the current version is retained")
		return
	}
	h.GetCodexDiagnosticFingerprint(c)
}
