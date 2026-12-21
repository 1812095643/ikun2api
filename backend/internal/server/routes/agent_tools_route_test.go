package routes

import (
	"net/http/httptest"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestRequireAgentToolJWTRejectsMachineCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{"", service.AuditAuthMethodAdminAPIKey, service.AuditAuthMethodMCPOAuth, "worker", service.AuditAuthMethodPasskey} {
		context, _ := gin.CreateTestContext(httptest.NewRecorder())
		context.Set("auth_method", method)
		if requireAgentToolJWT(context) {
			t.Fatalf("机器凭证被允许访问工具目录: %s", method)
		}
		if context.Writer.Status() != 403 {
			t.Fatalf("机器凭证返回状态不正确: %s/%d", method, context.Writer.Status())
		}
	}

	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Set("auth_method", service.AuditAuthMethodJWT)
	if !requireAgentToolJWT(context) {
		t.Fatal("管理员 JWT 被拒绝")
	}
}
