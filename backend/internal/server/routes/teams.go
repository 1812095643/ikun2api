package routes

import (
	"github.com/MACOS-DO/sub4api/internal/handler"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

// RegisterTeamRoutes mounts user-facing team collaboration endpoints (`/api/v1/teams*`).
func RegisterTeamRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	optionalJWTAuth middleware.OptionalJWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	if v1 == nil || h == nil || h.Teams == nil || h.Teams.User == nil || jwtAuth == nil || panelRateLimiter == nil {
		return
	}

	// Optional-auth invitation preview for `/teams/invite/:token` landing UX.
	preview := v1.Group("/teams")
	if panelRateLimiter != nil {
		preview.Use(panelRateLimiter.PublicIP())
	}
	if optionalJWTAuth != nil {
		preview.Use(gin.HandlerFunc(optionalJWTAuth))
	}
	if settingService != nil {
		preview.Use(middleware.BackendModeUserGuard(settingService))
	}
	if panelRateLimiter != nil {
		preview.Use(panelRateLimiter.Global())
	}
	preview.POST("/invitations/preview", h.Teams.User.GetInvitationPreview)

	// Authenticated team management routes (interactive JWT; uak_ rejected at middleware + handler).
	teams := v1.Group("/teams")
	if jwtAuth != nil {
		teams.Use(gin.HandlerFunc(jwtAuth))
	}
	if settingService != nil {
		teams.Use(middleware.BackendModeUserGuard(settingService))
	}
	if panelRateLimiter != nil {
		teams.Use(panelRateLimiter.Global())
	}
	if auditLog != nil {
		teams.Use(gin.HandlerFunc(auditLog))
	}

	heavyLimit := panelRateLimiter.Heavy()

	// Team listing & creation
	teams.GET("", h.Teams.User.ListMyTeams)
	teams.POST("", h.Teams.User.CreateTeam)

	// User's invitations
	teams.GET("/invitations/mine", h.Teams.User.ListMyInvitations)
	teams.POST("/invitations/accept", h.Teams.User.AcceptInvitation)
	teams.POST("/invitations/:invite_id/accept", h.Teams.User.AcceptInvitationByID)
	teams.POST("/invitations/:invite_id/decline", h.Teams.User.DeclineInvitation)

	// Team CRUD & lifecycle
	teams.GET("/:id", h.Teams.User.GetTeamDetail)
	teams.PATCH("/:id", h.Teams.User.UpdateTeam)
	teams.DELETE("/:id", heavyLimit, h.Teams.User.DissolveTeam)

	// Team wallet
	teams.POST("/:id/wallet/deposit", h.Teams.User.DepositToTeam)
	teams.POST("/:id/wallet/withdraw", heavyLimit, h.Teams.User.WithdrawFromTeam)
	teams.GET("/:id/wallet/ledger", h.Teams.User.ListWalletLedger)

	// Members & ownership
	teams.GET("/:id/members", h.Teams.User.ListMembers)
	teams.PATCH("/:id/members/:user_id", h.Teams.User.UpdateMember)
	teams.POST("/:id/members/:user_id/reset-quota", h.Teams.User.ResetMemberQuota)
	teams.DELETE("/:id/members/:user_id", h.Teams.User.RemoveMember)
	teams.POST("/:id/leave", h.Teams.User.LeaveTeam)
	teams.POST("/:id/transfer-ownership", heavyLimit, h.Teams.User.TransferOwnership)

	// Team invitations management
	teams.GET("/:id/invitations", h.Teams.User.ListTeamInvitations)
	teams.POST("/:id/invitations", h.Teams.User.CreateInvitation)
	teams.DELETE("/:id/invitations/:invite_id", h.Teams.User.RevokeInvitation)

	// Team usage logs, summary & per-member breakdown
	teams.GET("/:id/usage", heavyLimit, h.Teams.User.GetTeamUsage)
	teams.GET("/:id/usage/summary", heavyLimit, h.Teams.User.GetTeamUsageSummary)
	teams.GET("/:id/usage/members", heavyLimit, h.Teams.User.GetTeamMemberUsageBreakdown)

	// Team API keys (scoped to team membership & role; owner/admin manage all, member manages own if allowed)
	if h.Teams.Keys != nil {
		teams.GET("/:id/api-keys", h.Teams.Keys.List)
		teams.GET("/:id/api-keys/:key_id/secret", h.Teams.Keys.RevealSecret)
		teams.POST("/:id/api-keys", heavyLimit, h.Teams.Keys.Create)
		teams.PUT("/:id/api-keys/:key_id", heavyLimit, h.Teams.Keys.Update)
		teams.DELETE("/:id/api-keys/:key_id", h.Teams.Keys.Delete)
	}
}

func registerAdminTeamRoutes(a *gin.RouterGroup, h *handler.Handlers, step middleware.StepUpAuthMiddleware, limiter *middleware.PanelRateLimiter) {
	if h.Teams == nil || h.Teams.Admin == nil {
		return
	}
	a = a.Group("")
	a.Use(func(c *gin.Context) {
		if reason, machine := middleware.MachineCredentialReason(c); machine {
			middleware.AbortWithError(c, 403, reason, "Team administration requires an interactive session")
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	})
	t := h.Teams.Admin
	teams := a.Group("/teams")
	teams.GET("", t.List)
	teams.GET("/:id", t.Get)
	teams.PUT("/:id", gin.HandlerFunc(step), t.Update)
	teams.POST("/:id/status", gin.HandlerFunc(step), t.SetStatus)
	teams.POST("/:id/balance", limiter.Heavy(), gin.HandlerFunc(step), t.AdjustBalance)
	teams.GET("/:id/members", t.ListMembers)
	teams.DELETE("/:id/members/:user_id", gin.HandlerFunc(step), t.RemoveMember)
	teams.GET("/:id/usage", limiter.Heavy(), t.ListUsage)
	teams.GET("/:id/usage/summary", limiter.Heavy(), t.GetUsageSummary)
	teams.GET("/:id/ledger", limiter.Heavy(), t.ListLedger)
	teams.DELETE("/:id", gin.HandlerFunc(step), t.Dissolve)
	a.GET("/users/:id/teams", t.ListUserTeams)
}
