//go:build unit

package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/internal/setupassistant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSetupAssistantRefresh(t *testing.T) {
	repo := &settingHandlerPublicRepoStub{values: map[string]string{
		service.SettingKeySiteName: "Sample", service.SettingKeyAPIBaseURL: "https://edge.invalid/v1",
	}}
	cfg := &config.Config{SetupAssistant: config.SetupAssistantConfig{GeneralGroupID: 2, ImageGroupID: 3, ImageModel: "sample-image", ImageRate: 0.7}}
	cfg.Server.FrontendURL = "https://fallback.invalid"
	h := NewSettingHandler(service.NewSettingService(repo, cfg), "")
	r := gin.New()
	r.GET("/a", h.SetupAssistant)
	r.GET("/a/:file", h.SetupAssistant)
	read := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "https://host-injection.invalid/a"+path, nil))
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		return w
	}
	profile := func() setupassistant.Profile {
		w := read("")
		require.Equal(t, 200, w.Code)
		var result struct {
			Data setupassistant.Profile `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result.Data
	}
	first := profile()
	require.Equal(t, "https://fallback.invalid", first.Origin)
	path := "/skill.zip?revision=" + first.Revision
	require.Equal(t, "application/zip", read(path).Header().Get("Content-Type"))
	repo.values[service.SettingKeyFrontendURL] = "https://console.invalid"
	repo.values[service.SettingKeyAPIBaseURL] = "https://new-edge.invalid"
	require.Equal(t, 409, read(path).Code)
	current := profile()
	require.Equal(t, "https://console.invalid", current.Origin)
	require.NotEqual(t, current.Revision, first.Revision)
	require.Contains(t, current.Prompt, "https://new-edge.invalid/v1/images/generations")
	delete(repo.values, service.SettingKeyAPIBaseURL)
	require.Equal(t, 503, read(path).Code)
	repo.values[service.SettingKeyHideCcsImportButton] = "true"
	require.False(t, profile().Enabled)
	require.Equal(t, 404, read(path).Code)
}
