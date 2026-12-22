package routes

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/handler"
	"github.com/MACOS-DO/sub4api/internal/handler/admin"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/internal/workspace"
	"github.com/gin-gonic/gin"
	"strings"
)

func TestRequireAgentToolJWTRejectsMachineCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{"", service.AuditAuthMethodAdminAPIKey, service.AuditAuthMethodMCPOAuth, "worker", service.AuditAuthMethodPasskey} {
		context, _ := gin.CreateTestContext(httptest.NewRecorder())
		context.Set("auth_method", method)
		setAgentToolAdminSession(context)
		if requireAgentToolJWT(context) {
			t.Fatalf("机器凭证被允许访问工具目录: %s", method)
		}
		if context.Writer.Status() != 403 {
			t.Fatalf("机器凭证返回状态不正确: %s/%d", method, context.Writer.Status())
		}
	}

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Set("auth_method", service.AuditAuthMethodJWT)
	setAgentToolAdminSession(context)
	if !requireAgentToolJWT(context) {
		t.Fatal("绑定有效登录会话的管理员 JWT 被拒绝")
	}
}

func TestRequireAgentToolJWTRejectsUnmanagedOrIncompleteSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name   string
		mutate func(*gin.Context)
	}{
		{name: "missing user"},
		{name: "missing session", mutate: func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
			c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
			c.Set(string(middleware.ContextKeySessionManaged), true)
		}},
		{name: "unmanaged session", mutate: func(c *gin.Context) {
			setAgentToolAdminSession(c)
			c.Set(string(middleware.ContextKeySessionManaged), false)
		}},
		{name: "expired token", mutate: func(c *gin.Context) {
			setAgentToolAdminSession(c)
			c.Set(string(middleware.ContextKeySessionExpiresAt), time.Now().Add(-time.Second))
		}},
		{name: "non-admin", mutate: func(c *gin.Context) {
			setAgentToolAdminSession(c)
			c.Set(string(middleware.ContextKeyUserRole), service.RoleUser)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Set("auth_method", service.AuditAuthMethodJWT)
			if test.mutate != nil {
				test.mutate(context)
			}
			if requireAgentToolJWT(context) {
				t.Fatal("无效的管理员会话被允许")
			}
		})
	}
}

func setAgentToolAdminSession(c *gin.Context) {
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
	c.Set(middleware.ContextKeySessionID, "admin-login-session")
	c.Set(string(middleware.ContextKeySessionManaged), true)
	c.Set(string(middleware.ContextKeySessionTokenVersion), int64(1))
	c.Set(string(middleware.ContextKeySessionExpiresAt), time.Now().Add(time.Hour))
}

func TestAssistantRequiresSingleBearer(t *testing.T) {
	for _, tt := range []struct {
		auth    []string
		upgrade string
		allowed bool
	}{
		{nil, "", false}, {[]string{"Bearer "}, "", false},
		{[]string{"Bearer a", "Bearer b"}, "", false},
		{[]string{"Bearer a"}, "websocket", false},
		{[]string{"Bearer a"}, "", true},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/api/v1/admin/ai-assistant/status", nil)
		c.Request.Header["Authorization"] = tt.auth
		c.Request.Header.Set("Upgrade", tt.upgrade)
		setAgentToolAdminSession(c)
		c.Set("auth_method", service.AuditAuthMethodJWT)
		if assistantHTTPJWT(c) != tt.allowed {
			t.Fatal("助理入口会话判断不符合预期")
		}
	}
}

func TestAssistantRegistryMatchesRealAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler.Handlers{Admin: &handler.AdminHandlers{}, Teams: &handler.TeamHandlers{Admin: &admin.TeamHandler{}}, Workspace: &workspace.Handler{}, Invoices: &handler.InvoiceHandler{}}
	next := func(c *gin.Context) { c.Next() }
	r := gin.New()
	v1 := r.Group("/api/v1")
	RegisterAdminRoutes(v1, h, next, next, next, nil, nil)
	RegisterUserRoutes(v1, h, next, next, nil, nil)
	h.Workspace.RegisterAdmin(v1, next, next, next, next)
	RegisterPaymentRoutes(v1, h.Payment, h.PaymentWebhook, h.Admin.Payment, next, next, next, nil, nil, nil)
	RegisterInvoiceRoutes(v1, h.Invoices, next, next, next, nil, nil)
	bound := map[string]bool{}
	for _, route := range r.Routes() {
		if strings.Contains(route.Path, "/mcp") {
			t.Errorf("仍注册了旧管理协议 %s", route.Path)
		}
		bound[route.Method+" "+route.Path] = true
	}
	for _, s := range agenttools.Catalog() {
		if !bound[s.Method+" "+s.Path] {
			t.Errorf("缺失业务路由 %s: %s %s", s.Name, s.Method, s.Path)
		}
	}
}

func TestSupportSettingsAndReviewRequireManagedAdminJWT(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{"", "admin_api_key", "worker", "ai_assistant", "jwt"} {
		router := gin.New()
		group := router.Group("/admin", func(c *gin.Context) {
			setAgentToolAdminSession(c)
			c.Set("auth_method", method)
			if method == "jwt" {
				c.Set(string(middleware.ContextKeyUserRole), service.RoleUser)
			}
		})
		registerAdminAssistant(group, nil, nil)
		for _, path := range []struct{ method, path string }{
			{"GET", "settings"}, {"POST", "knowledge"}, {"PUT", "tickets/1/takeover"}, {"POST", "tickets/1/drafts"},
			{"GET", "tickets/1/drafts/current"}, {"POST", "tickets/1/drafts/1/send"},
		} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(path.method, "/admin/ai-assistant/support/"+path.path, nil)
			req.Header.Set("Authorization", "Bearer test")
			router.ServeHTTP(w, req)
			if w.Code != 403 {
				t.Fatalf("身份 %q 不应访问 %s: %d", method, path.path, w.Code)
			}
		}
	}
}
