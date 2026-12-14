//go:build unit

package admin

import (
	"context"
	"net/http"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type webChatGroupReader struct{ service.GroupRepository }

func (webChatGroupReader) ListActive(context.Context) ([]service.Group, error) {
	return []service.Group{
		{ID: 2, Status: service.StatusActive, Platform: service.PlatformDeepseek},
		{ID: 3, Status: service.StatusActive, Platform: service.PlatformAnthropic, ClaudeCodeOnly: true},
	}, nil
}

func TestWebChatAdminSwitch(t *testing.T) {
	t.Setenv("IKUN_WEB_CHAT_GROUPS", "")
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	h.settingService.SetDefaultSubscriptionGroupReader(webChatGroupReader{})
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Gateway.LogUpstreamErrorBody = true
	// 独立的读取端也要立即看到更改，包括管理员关闭功能。
	reader := service.NewSettingService(repo, cfg)
	read := func() *service.WebChatSettings {
		settings, err := reader.GetWebChatSettings(context.Background())
		require.NoError(t, err)
		return settings
	}
	save := func(p service.WebChatSettings, status int) {
		rec := doUpdateSettings(t, h, map[string]any{"web_chat": p}, nil)
		require.Equal(t, status, rec.Code)
		if status == http.StatusOK {
			require.Equal(t, p.Enabled, gjson.Get(rec.Body.String(), "data.web_chat.enabled").Bool())
		}
	}
	require.False(t, read().Enabled)
	save(service.WebChatSettings{Enabled: true, AllGroups: true}, http.StatusOK)
	require.True(t, read().Allows(2))
	require.True(t, read().Allows(100))
	save(service.WebChatSettings{Enabled: true, GroupIDs: []int64{2, 2}}, http.StatusOK)
	require.Equal(t, []int64{2}, read().GroupIDs)
	require.True(t, read().Allows(2))
	require.False(t, read().Allows(100))
	for _, ids := range [][]int64{nil, {0}, {3}, {2, 999}} {
		save(service.WebChatSettings{Enabled: true, GroupIDs: ids}, http.StatusBadRequest)
		require.True(t, read().Allows(2))
		require.False(t, read().Allows(3))
	}
	save(service.WebChatSettings{GroupIDs: []int64{2}}, http.StatusOK)
	t.Setenv("IKUN_WEB_CHAT_GROUPS", "2")
	cfg.Gateway.LogUpstreamErrorBody = false
	require.False(t, read().Allows(2))
	require.Equal(t, []int64{2}, read().GroupIDs)
	repo.values[service.SettingKeyWebChat] = `{"enabled":true,"all_groups":true,"group_ids":"invalid"}`
	require.False(t, read().Enabled)
}

func TestWebChatLegacySettings(t *testing.T) {
	t.Setenv("IKUN_WEB_CHAT_GROUPS", " 2,3,2,0,invalid")
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	rec := doUpdateSettings(t, h, map[string]any{"site_name": "Renamed"}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, repo.values, service.SettingKeyWebChat)
	require.JSONEq(t, `{"enabled":true,"all_groups":false,"group_ids":[2,3]}`, gjson.Get(rec.Body.String(), "data.web_chat").Raw)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	simple := service.NewSettingService(repo, cfg)
	require.Error(t, simple.UpdateSettings(context.Background(), &service.SystemSettings{WebChat: &service.WebChatSettings{Enabled: true, AllGroups: true}}))
	cfg.RunMode = config.RunModeStandard
	cfg.Gateway.LogUpstreamErrorBody = true
	policy, err := simple.GetWebChatSettings(context.Background())
	require.NoError(t, err)
	require.False(t, policy.Enabled)
}
