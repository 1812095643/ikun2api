package routes

import (
	"net/http"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/workspace"
	"github.com/gin-gonic/gin"
)

func assistantHTTPJWT(c *gin.Context) bool {
	authorization := c.Request.Header.Values("Authorization")
	if len(authorization) != 1 || !strings.HasPrefix(strings.ToLower(authorization[0]), "bearer ") ||
		strings.TrimSpace(authorization[0][7:]) == "" || c.GetHeader("Upgrade") != "" || c.GetHeader("Sec-WebSocket-Protocol") != "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "请使用当前管理员网页登录凭证"})
		return false
	}
	return requireAgentToolJWT(c)
}

func registerAdminAssistant(admin *gin.RouterGroup, r *adminassistant.Runtime, work *workspace.Handler) {
	g := admin.Group("/ai-assistant")
	bind := func(method, path, action string) {
		g.Handle(method, path, func(c *gin.Context) {
			c.Header("Cache-Control", "private, no-store")
			if !assistantHTTPJWT(c) {
				return
			}
			if r == nil {
				if action == "status" {
					c.JSON(http.StatusOK, adminassistant.Status{})
				} else {
					c.JSON(http.StatusServiceUnavailable, gin.H{"message": "AI 助理运行环境尚未就绪"})
				}
				return
			}
			subject, _ := middleware.GetAuthSubjectFromContext(c)
			version, _ := c.Get(string(middleware.ContextKeySessionTokenVersion))
			expiry, _ := c.Get(string(middleware.ContextKeySessionExpiresAt))
			session := adminassistant.Session{UserID: subject.UserID, ID: c.GetString(middleware.ContextKeySessionID),
				Version: version.(int64), ExpiresAt: expiry.(time.Time)}
			target := c.Param("agent")
			if draft := c.Param("draft"); draft != "" {
				target = draft
			}
			r.Serve(c.Writer, c.Request, session, action, c.Param("id"), target)
		})
	}
	bindWorkspace := func(method, path string, handler gin.HandlerFunc) {
		g.Handle(method, path, func(c *gin.Context) {
			c.Header("Cache-Control", "private, no-store")
			if !assistantHTTPJWT(c) {
				return
			}
			if work == nil {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"message": "工单服务暂不可用"})
				return
			}
			subject, ok := middleware.GetAuthSubjectFromContext(c)
			if !ok || subject.UserID < 1 {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"message": "请使用有效的管理员网页登录凭证"})
				return
			}
			c.Set("workspace_admin", true)
			handler(c)
		})
	}
	bind(http.MethodGet, "/status", "status")
	bind(http.MethodGet, "/im", "im_list")
	bind(http.MethodPost, "/im", "im_begin")
	bind(http.MethodPost, "/im/:id/confirm", "im_confirm")
	bind(http.MethodDelete, "/im/:id", "im_revoke")
	bind(http.MethodPut, "/enabled", "toggle")
	bind(http.MethodPut, "/limits", "limits")
	bind(http.MethodGet, "/model-keys", "choices")
	bind(http.MethodGet, "/models/:id", "models")
	bind(http.MethodGet, "/avatars/:id", "avatar")
	bind(http.MethodPost, "/avatars", "upload")
	bind(http.MethodPost, "/tasks/:id/agents/:agent/decision", "decision")
	bind(http.MethodGet, "/conversations", "list")
	bind(http.MethodPost, "/conversations", "create")
	bind(http.MethodPatch, "/conversations/:id", "rename")
	bind(http.MethodDelete, "/conversations/:id", "delete")
	bind(http.MethodGet, "/conversations/:id", "snapshot")
	bind(http.MethodGet, "/conversations/:id/events", "events")
	bind(http.MethodPost, "/conversations/:id/tasks", "dispatch")
	bind(http.MethodGet, "/tasks/:id/receipts", "receipts")
	bind(http.MethodGet, "/tasks/:id/steps", "steps")
	bind(http.MethodPost, "/tasks/:id/stop", "stop")
	bind(http.MethodPost, "/tasks/:id/agents/:agent/stop", "stop")
	bind(http.MethodPost, "/tasks/:id/agents/:agent/resume", "resume")
	bind(http.MethodPut, "/controls/:agent", "control")
	bind(http.MethodGet, "/settings/:agent", "get_config")
	bind(http.MethodPut, "/settings/:agent", "set_config")
	bind(http.MethodGet, "/memory/:id", "get_memory")
	bind(http.MethodPut, "/memory/:id", "set_memory")
	bind(http.MethodPost, "/support/tickets/:id/drafts", "support_draft")
	bindWorkspace(http.MethodGet, "/support/settings", work.GetAISupportSettings)
	bindWorkspace(http.MethodPut, "/support/settings", work.SaveAISupportSettings)
	bindWorkspace(http.MethodGet, "/support/knowledge", work.ListAISupportKnowledge)
	bindWorkspace(http.MethodPost, "/support/knowledge", work.SaveAISupportKnowledge)
	bindWorkspace(http.MethodPut, "/support/knowledge/:knowledge", work.SaveAISupportKnowledge)
	bindWorkspace(http.MethodPost, "/support/knowledge/:knowledge/publish", work.PublishAISupportKnowledge)
	bindWorkspace(http.MethodPost, "/support/knowledge/:knowledge/retract", work.RetractAISupportKnowledge)
	bindWorkspace(http.MethodDelete, "/support/knowledge/:knowledge", work.DeleteAISupportKnowledge)
	bindWorkspace(http.MethodPut, "/support/tickets/:id/takeover", work.SetTicketTakeover)
	bind(http.MethodGet, "/support/tickets/:id/drafts/current", "support_current")
	bind(http.MethodPost, "/support/tickets/:id/drafts/:draft/send", "support_send")
	bind(http.MethodPost, "/support/tickets/:id/drafts/:draft/discard", "support_discard")
}
