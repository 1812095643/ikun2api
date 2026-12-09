package routes

import (
	"github.com/MACOS-DO/sub4api/internal/handler"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func RegisterInvoiceRoutes(v1 *gin.RouterGroup, h *handler.InvoiceHandler, jwtAuth middleware.JWTAuthMiddleware,
	adminAuth middleware.AdminAuthMiddleware, auditLog middleware.AuditLogMiddleware,
	settings *service.SettingService, limit *middleware.PanelRateLimiter) {
	if h == nil {
		return
	}
	user := v1.Group("/invoices", gin.HandlerFunc(jwtAuth), middleware.BackendModeUserGuard(settings), limit.Global(), gin.HandlerFunc(auditLog))
	user.Use(func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() })
	user.GET("/billing-orders", h.BillingOrders)
	user.GET("/eligible-orders", h.EligibleOrders)
	user.GET("/headers", h.Headers)
	user.POST("/headers", h.SaveHeader)
	user.PUT("/headers/:id", h.SaveHeader)
	user.DELETE("/headers/:id", h.DeleteHeader)
	user.GET("/requests", h.List(false))
	user.POST("/requests", limit.Heavy(), h.Create)
	user.GET("/requests/:id", h.Detail(false))
	user.POST("/requests/:id/revision", h.Revision)
	user.POST("/requests/:id/confirm", h.Confirm)
	user.POST("/requests/:id/pay-balance", limit.Heavy(), h.PayBalance)
	user.POST("/requests/:id/resend", limit.Heavy(), h.Resend)

	admin := v1.Group("/admin/invoices", gin.HandlerFunc(adminAuth), limit.Global(), gin.HandlerFunc(auditLog), middleware.AdminComplianceGuard(settings))
	admin.Use(func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() })
	admin.GET("/stats", h.Stats)
	admin.GET("/template", h.GetTemplate)
	admin.PUT("/template", h.SaveTemplate)
	admin.GET("/requests", h.List(true))
	admin.GET("/requests/:id", h.Detail(true))
	admin.POST("/requests/:id/review", h.Review)
	admin.DELETE("/requests/:id", h.RemoveRejected)
	admin.POST("/requests/:id/reject", h.Reject)
	admin.POST("/requests/:id/upload", limit.Heavy(), h.Upload)
}
