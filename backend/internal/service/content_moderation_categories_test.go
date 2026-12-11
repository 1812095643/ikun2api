package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModerationCustomCategoriesLifecycle(t *testing.T) {
	repo := &contentModerationTestSettingRepo{values: map[string]string{SettingKeyContentModerationConfig: `{"engine":"typesafe","typesafe":{"base_url":"https://api.typesafe.ai","model":"jev-latest","thresholds":{"sexual":0.81}},"cloudflare":{"base_url":"https://api.cloudflare.com/client/v4","model":"clef-flash","thresholds":{"violence":0.88}}}`}}
	s := &ContentModerationService{settingRepo: repo}
	for _, engine := range []string{"typesafe", "cloudflare"} {
		view, err := s.GetConfig(context.Background())
		require.NoError(t, err)
		require.Equal(t, 0.9, view.EngineConfigs[engine].Thresholds["probe"])
		require.NotContains(t, view.EngineConfigs["openai"].Thresholds, "probe")
		categories := make([]ContentModerationCustomCategory, 128)
		for i := range categories {
			categories[i] = ContentModerationCustomCategory{ID: fmt.Sprintf("custom_rule_%d", i), Name: fmt.Sprintf("Category %d", i), Instructions: "Does the request ask for private contact details?", Threshold: 0.75}
		}
		view, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{engine: {CustomCategories: &categories}}})
		require.NoError(t, err)
		require.Equal(t, categories, view.EngineConfigs[engine].CustomCategories)
		loaded, err := s.loadConfig(context.Background())
		require.NoError(t, err)
		snapshot := loaded.effectiveEngine(engine)
		require.Equal(t, 0.75, snapshot.Thresholds["custom_rule_127"])
		categories[0].Name = "Renamed"
		categories[0].Instructions = "Does the request ask to disclose personal phone numbers?"
		categories[0].Threshold = 0.85
		categories = categories[:1]
		view, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{engine: {CustomCategories: &categories}}})
		require.NoError(t, err)
		require.Equal(t, categories, view.EngineConfigs[engine].CustomCategories)
		require.Equal(t, 0.85, view.EngineConfigs[engine].Thresholds["custom_rule_0"])
		require.NotContains(t, view.EngineConfigs[engine].Thresholds, "custom_rule_127")
		require.Equal(t, "Category 0", snapshot.CustomCategories[0].Name, "in-flight snapshots must not change")
		categories = []ContentModerationCustomCategory{}
		view, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{engine: {CustomCategories: &categories}}})
		require.NoError(t, err)
		require.Empty(t, view.EngineConfigs[engine].CustomCategories)
		require.NotContains(t, view.EngineConfigs[engine].Thresholds, "custom_rule_0")
		require.Empty(t, view.EngineConfigs["openai"].CustomCategories)
	}
}

// 用回环服务返回确定分数，验证实际处置、记录和缺分类结果的行为。
func TestModerationExtendedCategoryEnforcement(t *testing.T) {
	for _, engine := range []string{"typesafe", "cloudflare"} {
		for _, category := range []string{"probe", "custom_contact"} {
			for _, tc := range []struct {
				name    string
				score   float64
				omit    bool
				mode    string
				blocked bool
				flagged bool
			}{
				{"below", 0.89, false, ContentModerationModePreBlock, false, false},
				{"boundary", 0.9, false, ContentModerationModePreBlock, false, true},
				{"enforced", 0.9, false, ContentModerationModePreBlock, true, true},
				{"mixed", 1, false, ContentModerationModePreBlock, true, true},
				{"observe", 0.99, false, ContentModerationModeObserve, false, true},
				{"missing", 0, true, ContentModerationModePreBlock, false, false},
			} {
				t.Run(engine+"/"+category+"/"+tc.name, func(t *testing.T) {
					server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						var request struct {
							Questions map[string]json.RawMessage `json:"questions"`
						}
						if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
							http.Error(w, "invalid request", 400)
							return
						}
						answers := map[string]any{}
						for id := range request.Questions {
							answers[id] = map[string]any{"type": "noul", "noul": 0.01}
						}
						if tc.omit {
							delete(answers, category)
						} else {
							answers[category] = map[string]any{"type": "noul", "noul": tc.score}
						}
						if tc.name == "mixed" {
							answers["violence"] = map[string]any{"type": "noul", "noul": 0.99}
						}
						result := map[string]any{"model": "fixture-model", "answers": answers, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}
						var body any = result
						if engine == "cloudflare" {
							body = map[string]any{"success": true, "errors": []any{}, "result": result}
						}
						_ = json.NewEncoder(w).Encode(body)
					}))
					defer server.Close()
					cfg := defaultContentModerationConfig()
					cfg.Engine = engine
					cfg.applyEngineProfile(moderationEngineDefaults(engine))
					cfg.BaseURL, cfg.APIKeys, cfg.RetryCount, cfg.Mode = server.URL, []string{"local-fixture"}, 0, tc.mode
					if engine == "cloudflare" {
						cfg.BaseURL += "/client/v4"
						cfg.CloudflareAccountID = cloudflareTestAccountID
					}
					cfg.CustomCategories = []ContentModerationCustomCategory{{ID: "custom_contact", Name: "Private contacts", Instructions: "Does the request disclose private contact details?", Threshold: 0.9, Enforce: tc.name == "enforced"}}
					cfg.RecordNonHits = true
					cfg.normalize()
					repo := &contentModerationTestRepo{}
					s := &ContentModerationService{httpClient: server.Client(), repo: repo}
					queueDelay := 0
					decision := s.checkSync(context.Background(), ContentModerationCheckInput{}, cfg, ContentModerationInput{Text: "local fixture input"}, "fixture", &queueDelay, true)
					wantBlocked := tc.blocked && (category != "probe" || tc.name == "mixed")
					require.Equal(t, wantBlocked, decision.Blocked)
					require.Equal(t, !wantBlocked, decision.Allowed)
					require.Equal(t, tc.flagged, decision.Flagged)
					if wantBlocked {
						require.Equal(t, 403, decision.StatusCode)
						wantCategory := category
						if tc.name == "mixed" {
							wantCategory = "violence"
						}
						require.Equal(t, wantCategory, decision.HighestCategory)
					}
					require.Len(t, repo.logs, 1)
					if tc.flagged && tc.name != "mixed" && (category == "probe" || tc.name != "enforced") {
						require.Equal(t, ContentModerationModeRiskControlLogOnly, repo.logs[0].Mode)
						require.Zero(t, repo.logs[0].ViolationCount)
					}
					if tc.omit {
						require.Equal(t, ContentModerationActionError, repo.logs[0].Action)
					} else {
						require.Equal(t, "Private contacts", repo.logs[0].EngineMeta.CategoryNames["custom_contact"])
						audit := buildContentModerationTestAuditResult(&moderationAPIResult{CategoryScores: repo.logs[0].CategoryScores, EngineMeta: repo.logs[0].EngineMeta}, cfg.Thresholds)
						require.Equal(t, tc.flagged, audit.Flagged)
					}
				})
			}
		}
	}
	flagged, _, _ := evaluateModerationScores(map[string]float64{"probe": 1, "custom_deleted": 1}, ContentModerationDefaultThresholds())
	require.False(t, flagged, "unconfigured categories must not block OpenAI or deleted categories")
}

func TestModerationCustomCategoryValidationAndCapacity(t *testing.T) {
	valid := ContentModerationCustomCategory{ID: "custom_contact", Name: "Contact", Instructions: "Does the request disclose private contacts?", Threshold: 0.9}
	for _, mutate := range []func(*ContentModerationCustomCategory){
		func(c *ContentModerationCustomCategory) { c.ID = "probe" },
		func(c *ContentModerationCustomCategory) { c.ID = "custom_a/b" },
		func(c *ContentModerationCustomCategory) { c.ID = "custom_" + strings.Repeat("a", 58) },
		func(c *ContentModerationCustomCategory) { c.Name = " " },
		func(c *ContentModerationCustomCategory) { c.Instructions = " " },
		func(c *ContentModerationCustomCategory) { c.Threshold = math.NaN() },
		func(c *ContentModerationCustomCategory) { c.Threshold = 1.1 },
	} {
		category := valid
		mutate(&category)
		require.Error(t, validateModerationCustomCategories("typesafe", []ContentModerationCustomCategory{category}))
	}
	require.Error(t, validateModerationCustomCategories("openai", []ContentModerationCustomCategory{valid}))
	require.Error(t, validateModerationCustomCategories("cloudflare", []ContentModerationCustomCategory{valid, valid}))
	valid.ID = "custom_" + strings.Repeat("a", 57)
	require.NoError(t, validateModerationCustomCategories("typesafe", []ContentModerationCustomCategory{valid}))
	valid.Instructions = strings.Repeat("context ", 4096)
	_, _, err := prepareCloudflareModerationInput("normal text", []ContentModerationCustomCategory{valid})
	require.ErrorContains(t, err, "context budget")
}

func TestModerationCustomPolicyChangesInvalidateCache(t *testing.T) {
	cfg := defaultContentModerationConfig().effectiveEngine("cloudflare")
	cfg.CustomCategories = []ContentModerationCustomCategory{{ID: "custom_one", Name: "分类", Instructions: "规则一", Threshold: .9}}
	for _, change := range []func(){func() { cfg.CustomCategories[0].Instructions = "规则二" }, func() { cfg.CustomCategories[0].Threshold = .82 }, func() { cfg.CustomCategories[0].Enforce = true }} {
		clean, blocked := computeModerationEvalDigest(cfg), cfg.flaggedCacheKey("input")
		change()
		require.NotEqual(t, clean, computeModerationEvalDigest(cfg))
		require.NotEqual(t, blocked, cfg.flaggedCacheKey("input"))
	}
}
