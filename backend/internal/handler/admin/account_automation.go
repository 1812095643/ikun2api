package admin

import (
	"strconv"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) AccountModelSyncSettings(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
		return
	}
	cfg, err := h.upstreamBillingProbe.ModelSyncSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, cfg)
	}
}

func (h *AccountHandler) SaveAccountModelSyncSettings(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
		return
	}
	var cfg service.ModelSyncSettings
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.BadRequest(c, "Invalid settings")
		return
	}
	if !response.ErrorFrom(c, h.upstreamBillingProbe.UpdateModelSyncSettings(c.Request.Context(), cfg)) {
		response.Success(c, cfg)
	}
}

func (h *AccountHandler) RunAccountAutomation(sync bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.upstreamBillingProbe == nil {
			response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid account ID")
			return
		}
		account, err := h.adminService.GetAccount(c.Request.Context(), id)
		if response.ErrorFrom(c, err) {
			return
		}
		var state service.AccountAutomationState
		if sync {
			state, err = h.upstreamBillingProbe.SyncAccountModelsNow(c.Request.Context(), account)
		} else {
			var cfg service.AccountAutomationConfig
			if bindErr := c.ShouldBindJSON(&cfg); bindErr != nil {
				response.BadRequest(c, "Invalid settings")
				return
			}
			state, err = h.upstreamBillingProbe.SetAccountAutomation(c.Request.Context(), account, cfg)
		}
		if !response.ErrorFrom(c, err) {
			response.Success(c, state)
		}
	}
}
