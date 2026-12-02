package middleware

import (
	"net/http"
	"strings"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

// 团队 Key 仅开放已接入同一结算链路的端点。异步任务、桥接凭据和侧带连接不降级用个人钱包。
func allowTeamGatewayPath(method, path string) bool {
	if method == http.MethodGet {
		return path == "/v1/models" || path == "/models" || path == "/v1/models/:model" || path == "/v1/usage" || path == "/v1/sub2api/billing" ||
			path == "/v1beta/models" || path == "/v1beta/models/:model"
	}
	if method != http.MethodPost {
		return false
	}
	switch path {
	case "/v1/messages", "/messages", "/v1/messages/count_tokens", "/messages/count_tokens",
		"/v1/responses", "/responses", "/v1/responses/*subpath", "/responses/*subpath",
		"/v1/chat/completions", "/chat/completions", "/v1/embeddings", "/embeddings",
		"/v1/images/generations", "/images/generations", "/v1/images/edits", "/images/edits", "/v1beta/models/*modelAction",
		"/v1/alpha/search":
		return true
	}
	return false
}
func authorizeGatewayTeamKey(c *gin.Context, keys *service.APIKeyService, key **service.APIKey, google bool) bool {
	apiKey := *key
	if apiKey.TeamID <= 0 {
		return true
	}
	var err error
	if !allowTeamGatewayPath(c.Request.Method, c.FullPath()) ||
		strings.Contains(c.Request.URL.Path, "/bridge/") {
		err = service.ErrTeamBillingPath
	} else {
		var available float64
		available, err = keys.AuthorizeTeamKey(c.Request.Context(), apiKey)
		if err == nil {
			freshKey := *apiKey
			freshUser := *apiKey.User
			freshUser.Balance = available
			freshUser.FrozenBalance = 0
			freshKey.User = &freshUser
			*key = &freshKey
			return true
		}
	}
	status, reason, msg := infraerrors.Code(err), infraerrors.Reason(err), infraerrors.Message(err)
	if status >= 500 {
		status, reason, msg = 503, "TEAM_BILLING_UNAVAILABLE", "Team billing temporarily unavailable"
	}
	if google {
		abortWithGoogleError(c, status, msg)
	} else {
		AbortWithError(c, status, reason, msg)
	}
	return false
}
