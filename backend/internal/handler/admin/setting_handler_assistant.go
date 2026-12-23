package admin

import (
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// 不经整站设置响应，避免将密钥、地址、站点 HTML 和图片传入助理。
func (h *SettingHandler) AssistantSummary(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	ctx := c.Request.Context()
	cfg, err := h.settingService.GetAllSettings(ctx)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	data := gin.H{
		"site_name": cfg.SiteName, "site_logo_configured": strings.TrimSpace(cfg.SiteLogo) != "",
		"registration_enabled": cfg.RegistrationEnabled, "email_verify_enabled": cfg.EmailVerifyEnabled,
		"smtp_password_configured": cfg.SMTPPasswordConfigured, "smtp_use_tls": cfg.SMTPUseTLS,
		"affiliate_enabled": cfg.AffiliateEnabled, "risk_control_enabled": cfg.RiskControlEnabled,
		"ops_monitoring_enabled":  cfg.OpsMonitoringEnabled && h.opsService != nil && h.opsService.IsMonitoringEnabled(ctx),
		"channel_monitor_enabled": cfg.ChannelMonitorEnabled,
	}
	if h.paymentConfigService != nil {
		payment, err := h.paymentConfigService.GetPaymentConfig(ctx)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if payment != nil {
			data["payment_enabled"] = payment.Enabled
		}
	}
	response.Success(c, data)
}

func (h *SettingHandler) SetupAssistantStatus(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	b, err := h.settingService.SetupAssistant(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if b == nil {
		response.Success(c, gin.H{"enabled": false})
		return
	}
	p := b.Profile
	response.Success(c, gin.H{"enabled": p.Enabled, "general_group_id": p.GeneralGroup, "preferred_group_id": p.PreferredGroup, "image_group_id": p.ImageGroup, "image_rate": p.ImageRate, "text_model": p.TextModel})
}
