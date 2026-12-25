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

func TestNotificationChannelWritesRequireManagedAdminWithoutTOTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		method, role string
		managed      bool
		want         int
	}{
		{service.AuditAuthMethodJWT, service.RoleAdmin, true, 503},
		{service.AuditAuthMethodJWT, service.RoleUser, true, 403},
		{service.AuditAuthMethodJWT, service.RoleAdmin, false, 403},
		{service.AuditAuthMethodAdminAPIKey, service.RoleAdmin, true, 403},
		{"worker", service.RoleAdmin, true, 403},
	} {
		router := gin.New()
		group := router.Group("/admin", func(c *gin.Context) {
			setAgentToolAdminSession(c)
			c.Set("auth_method", tc.method)
			c.Set(string(middleware.ContextKeyUserRole), tc.role)
			c.Set(string(middleware.ContextKeySessionManaged), tc.managed)
		})
		// 不连接生产通知服务：合规请求应到达渠道处理器，由它报告服务未就绪，而非卡在 TOTP。
		h := &handler.Handlers{Admin: &handler.AdminHandlers{Ops: admin.NewOpsHandler(nil), Setting: &admin.SettingHandler{}}}
		registerSettingsRoutes(group, h, func(c *gin.Context) { c.AbortWithStatus(403) })
		for _, method := range []string{"PUT", "DELETE"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(method, "/admin/settings/notifications/channels/feishu", nil)
			req.Header.Set("Authorization", "Bearer test")
			router.ServeHTTP(w, req)
			if w.Code != tc.want || tc.want == 503 && !strings.Contains(w.Body.String(), "通知服务暂不可用") {
				t.Fatalf("%s %s/%s 受管=%v: %d %s", method, tc.method, tc.role, tc.managed, w.Code, w.Body.String())
			}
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
	covered := map[string]bool{}
	for _, page := range agenttools.Coverage() {
		for _, route := range page.ManualRoutes {
			covered[strings.Replace(route, "GET /admin/", "GET /api/v1/admin/", 1)] = true
		}
	}
	for _, s := range agenttools.Catalog() {
		covered[s.Method+" "+s.Path] = true
		if !bound[s.Method+" "+s.Path] {
			t.Errorf("缺失业务路由 %s: %s %s", s.Name, s.Method, s.Path)
		}
	}
	for route := range bound {
		if strings.HasPrefix(route, "GET /api/v1/admin/") && !strings.HasPrefix(route, "GET /api/v1/admin/ai-assistant/") && !covered[route] {
			t.Errorf("管理查询需要登记为工具或明确保留人工使用: %s", route)
		}
	}
}

func TestAgentAwareStepUpOnlyAcceptsServerVerifiedAssistantGrant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	called := 0
	stepUp := middleware.StepUpAuthMiddleware(func(c *gin.Context) {
		called++
		c.Next()
	})
	for _, test := range []struct {
		name       string
		method     string
		grant      bool
		wantCalled int
	}{
		{name: "forged assistant flag", method: "ai_assistant", grant: true, wantCalled: 1},
		{name: "unverified assistant operation", method: "ai_assistant", grant: false, wantCalled: 2},
		{name: "browser administrator", method: service.AuditAuthMethodJWT, grant: false, wantCalled: 3},
	} {
		router := gin.New()
		router.GET("/", func(c *gin.Context) {
			c.Set("auth_method", test.method)
			c.Set("ai_step_up_granted", test.grant)
		}, agentAwareStepUp(stepUp), func(c *gin.Context) { c.Status(204) })
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest("GET", "/", nil))
		if recorder.Code != 204 || called != test.wantCalled {
			t.Fatalf("%s 绕过二次验证边界不正确: status=%d called=%d want=%d", test.name, recorder.Code, called, test.wantCalled)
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
