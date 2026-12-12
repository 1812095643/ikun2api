//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMenuVisibilityPartialUpdatePreservesOtherSettings(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		service.SettingKeySiteName:       "Independent site",
		service.SettingKeyMenuVisibility: `{"/news":false}`,
	})
	r := doUpdateSettings(t, h, map[string]any{"site_name": "New name"}, nil)
	require.Equal(t, http.StatusOK, r.Code)
	require.Equal(t, `{"/news":false}`, repo.values[service.SettingKeyMenuVisibility])
	r = doUpdateSettings(t, h, map[string]any{"menu_visibility": map[string]bool{"/news": true, "/admin/tickets": false}}, nil)
	require.Equal(t, http.StatusOK, r.Code)
	require.Equal(t, "New name", repo.values[service.SettingKeySiteName])
	require.Equal(t, map[string]bool{"/news": true, "/admin/tickets": false}, service.ParseMenuVisibility(repo.values[service.SettingKeyMenuVisibility]))
}

func TestAffiliatePromoTemplatePartialUpdateAndClear(t *testing.T) {
	const template = "{site}\n{link}\n{code}"
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		service.SettingKeySiteName: "Preview site",
	})
	r := doUpdateSettings(t, h, map[string]any{"affiliate_promo_template": template}, nil)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Equal(t, template, repo.values[service.SettingKeyAffiliatePromoTemplate])
	var saved struct {
		Data struct {
			Template string `json:"affiliate_promo_template"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &saved))
	require.Equal(t, template, saved.Data.Template)

	r = doUpdateSettings(t, h, map[string]any{"site_name": "Updated site"}, nil)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Equal(t, template, repo.values[service.SettingKeyAffiliatePromoTemplate])

	r = doUpdateSettings(t, h, map[string]any{"affiliate_promo_template": ""}, nil)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Empty(t, repo.values[service.SettingKeyAffiliatePromoTemplate])
}

func TestMenuVisibilityRejectsInvalidPathsAtomically(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{service.SettingKeySiteName: "Keep"})
	for _, path := range []string{"https://other.example", "//other.example", "/../settings", "/news?token=secret"} {
		r := doUpdateSettings(t, h, map[string]any{"site_name": "Unexpected", "menu_visibility": map[string]bool{path: false}}, nil)
		require.Equal(t, http.StatusBadRequest, r.Code)
		require.Equal(t, "Keep", repo.values[service.SettingKeySiteName])
	}
}

func TestCustomPageURLSupportsLocalDeployments(t *testing.T) {
	for _, value := range []string{"/status-detection/", "/page?a=1", "https://example.com/page"} {
		require.NoError(t, validateCustomPageURL(value), value)
	}
	for _, value := range []string{"//example.com/page", `/\example.com`, "/%5cexample.com", "javascript:alert(1)", "/page\n"} {
		require.Error(t, validateCustomPageURL(value), value)
	}
}

func TestMenuLabelsPartialUpdateAndValidation(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{service.SettingKeyMenuLabels: "{\"/news\":\"资讯\"}", service.SettingKeySiteName: "Keep"})
	r := doUpdateSettings(t, h, map[string]any{"site_name": "Updated"}, nil)
	require.Equal(t, http.StatusOK, r.Code)
	require.Equal(t, "资讯", service.ParseMenuLabels(repo.values[service.SettingKeyMenuLabels])["/news"])
	r = doUpdateSettings(t, h, map[string]any{"menu_labels": map[string]string{"/admin/accounts": "账号池", "/news": "网站资讯"}}, nil)
	require.Equal(t, http.StatusOK, r.Code)
	require.Equal(t, "账号池", service.ParseMenuLabels(repo.values[service.SettingKeyMenuLabels])["/admin/accounts"])
	for _, bad := range []map[string]string{{"https://evil.example": "x"}, {"/news": "bad\nname"}} {
		r = doUpdateSettings(t, h, map[string]any{"site_name": "Unexpected", "menu_labels": bad}, nil)
		require.Equal(t, http.StatusBadRequest, r.Code)
		require.Equal(t, "Updated", repo.values[service.SettingKeySiteName])
	}
	require.Equal(t, map[string]string{"/news": "网站资讯"}, service.PublicMenuLabels(service.ParseMenuLabels(repo.values[service.SettingKeyMenuLabels])))
}

func TestCustomMenuAcceptsPoolShareQueryLinks(t *testing.T) {
	for _, link := range []string{
		"https://example.test/share/pool?token=pool_TEST_ONLY&tab=accounts",
		"https://example.test/share/pool?token=pool_TEST_ONLY&tab=usage",
		"/share/pool?token=pool_TEST_ONLY&tab=usage",
	} {
		h, repo := newStepUpSwitchTestHandler(t, nil)
		r := doUpdateSettings(t, h, map[string]any{"custom_menu_items": []map[string]any{{
			"id": "pool-share-test", "label": "共享号池", "url": link, "visibility": "user",
		}}}, nil)
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())
		var items []struct {
			URL string `json:"url"`
		}
		require.NoError(t, json.Unmarshal([]byte(repo.values[service.SettingKeyCustomMenuItems]), &items))
		require.Len(t, items, 1)
		require.Equal(t, link, items[0].URL)
	}
}
