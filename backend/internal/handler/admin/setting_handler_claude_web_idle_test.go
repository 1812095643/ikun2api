package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSettingHandlerClaudeWebIdlePolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &settingHandlerRepoStub{values: map[string]string{}}
	svc := service.NewSettingService(repo, &config.Config{Default: config.DefaultConfig{UserConcurrency: 5}})
	handler := NewSettingHandler(svc, nil, nil, nil, nil, nil, nil)
	request := func(body string, status int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if body == "" {
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings", nil)
			handler.GetSettings(c)
		} else {
			c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			handler.UpdateSettings(c)
		}
		require.Equal(t, status, w.Code)
		if status != http.StatusOK {
			return nil
		}
		var resp struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Data
	}
	check := func(on bool, minutes int) {
		t.Helper()
		d := request("", 200)
		require.Equal(t, on, d["claude_web_idle_cleanup_enabled"])
		require.Equal(t, float64(minutes), d["claude_web_idle_timeout_minutes"])
	}
	check(true, 20)
	request(`{"claude_web_idle_cleanup_enabled":null,"claude_web_idle_timeout_minutes":null}`, 200)
	check(true, 20)
	request(`{"claude_web_idle_cleanup_enabled":false,"claude_web_idle_timeout_minutes":45}`, 200)
	check(false, 45)
	request(`{"claude_web_simulate_cache":true}`, 200)
	check(false, 45)
	require.NotContains(t, repo.lastUpdates, service.SettingKeyClaudeWebIdleCleanupEnabled)
	require.NotContains(t, repo.lastUpdates, service.SettingKeyClaudeWebIdleTimeoutMinutes)
	for _, bad := range []string{"0", "-1", "2.5", "43201"} {
		request(`{"claude_web_idle_timeout_minutes":`+bad+`}`, 400)
	}
	check(false, 45)
	request(`{"claude_web_idle_cleanup_enabled":true}`, 200)
	check(true, 45)
	for _, v := range []string{"1", "43200"} {
		d := request(`{"claude_web_idle_timeout_minutes":`+v+`}`, 200)
		require.Equal(t, true, d["claude_web_idle_cleanup_enabled"])
		require.Equal(t, v, repo.values[service.SettingKeyClaudeWebIdleTimeoutMinutes])
	}
}
