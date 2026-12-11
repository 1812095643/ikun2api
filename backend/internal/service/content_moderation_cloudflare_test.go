package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const cloudflareTestAccountID = "0123456789abcdef0123456789abcdef"

func cloudflareTestConfig(base string) *ContentModerationConfig {
	cfg := defaultContentModerationConfig()
	cfg.Engine = ContentModerationEngineCloudflare
	cfg.applyEngineProfile(moderationEngineDefaults(cfg.Engine))
	cfg.BaseURL = base + "/client/v4"
	cfg.CloudflareAccountID = cloudflareTestAccountID
	cfg.APIKeys = []string{"cloudflare-test-token"}
	return cfg
}

func cloudflareTestEnvelope() map[string]any {
	questions, _ := cloudflareModerationQuestions(nil)
	answers := make(map[string]any, len(questions))
	for id := range questions {
		answers[id] = map[string]any{"type": "noul", "noul": 0.1}
	}
	answers["sexual_minors"] = map[string]any{"type": "noul", "noul": 0.99}
	return map[string]any{"success": true, "errors": []any{}, "result": map[string]any{
		"model": "clef-flash-reported", "answers": answers,
		"usage": map[string]any{"input_tokens": 123, "output_tokens": 0},
	}}
}

func cloudflareTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buffer bytes.Buffer
	require.NoError(t, png.Encode(&buffer, image.NewGray(image.Rect(0, 0, width, height))))
	return buffer.Bytes()
}

func cloudflareTestDataURL(format string, data []byte) string {
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func TestContentModerationCloudflareHTTPAndImageEvidence(t *testing.T) {
	dataURL := cloudflareTestDataURL("png", cloudflareTestPNG(t, 2, 2))
	for _, gateway := range []string{"", "moderation-gateway"} {
		t.Run(gateway, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				require.Equal(t, http.MethodPost, r.Method)
				require.Equal(t, "/client/v4/accounts/"+cloudflareTestAccountID+"/ai/run/@cf/cloudflare/clef-flash", r.URL.Path)
				require.Equal(t, "Bearer cloudflare-test-token", r.Header.Get("Authorization"))
				require.Equal(t, gateway, r.Header.Get("cf-aig-gateway-id"))
				require.Equal(t, "application/json", r.Header.Get("Content-Type"))
				var payload cloudflareModerationRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
				require.Equal(t, "clef-flash", payload.Model)
				require.Equal(t, "完整待审文本", payload.State)
				require.Equal(t, []string{dataURL, dataURL}, payload.Images)
				for id, question := range payload.Questions {
					require.NotContains(t, id, "/")
					require.Equal(t, "noul", question.Type)
					require.NotEmpty(t, question.Instructions)
				}
				require.NoError(t, json.NewEncoder(w).Encode(cloudflareTestEnvelope()))
			}))
			defer server.Close()
			cfg := cloudflareTestConfig(server.URL)
			cfg.CloudflareGatewayID = gateway
			s := &ContentModerationService{httpClient: server.Client()}
			input := ContentModerationInput{Text: "完整待审文本", Images: []string{"https://private.invalid/image", dataURL, "data:image/gif;base64,R0lG", dataURL}}
			result, err := s.callModeration(context.Background(), cfg, input.moderationInputForEngine(cfg.Engine))
			require.NoError(t, err)
			require.Equal(t, int32(1), calls.Load())
			require.Equal(t, 0.99, result.CategoryScores["sexual/minors"])
			require.Equal(t, "clef-flash-reported", result.EngineMeta.Model)
			require.Equal(t, 2, result.EngineMeta.SkippedImages)
			require.Equal(t, 2, result.EngineMeta.AuditedImages)
			require.Equal(t, int64(123), result.EngineMeta.Usage.InputTokens)
			require.Zero(t, result.EngineMeta.Usage.OutputTokens)
			audit := buildContentModerationTestAuditResult(result, cfg.Thresholds)
			require.True(t, audit.Flagged)
			require.Equal(t, "sexual/minors", audit.HighestCategory)
			require.Equal(t, result.EngineMeta, audit.EngineMeta)
		})
	}
}

func TestContentModerationCloudflareStrictResponse(t *testing.T) {
	_, categories := cloudflareModerationQuestions(nil)
	cases := map[string]func(map[string]any){
		"failed":          func(e map[string]any) { e["success"] = false },
		"missing success": func(e map[string]any) { delete(e, "success") },
		"error":           func(e map[string]any) { e["errors"] = []any{map[string]any{"message": "secret"}} },
		"missing result":  func(e map[string]any) { delete(e, "result") },
		"missing model":   func(e map[string]any) { delete(e["result"].(map[string]any), "model") },
		"missing usage":   func(e map[string]any) { delete(e["result"].(map[string]any), "usage") },
		"missing output tokens": func(e map[string]any) {
			delete(e["result"].(map[string]any)["usage"].(map[string]any), "output_tokens")
		},
		"negative tokens":   func(e map[string]any) { e["result"].(map[string]any)["usage"].(map[string]any)["input_tokens"] = -1 },
		"fractional tokens": func(e map[string]any) { e["result"].(map[string]any)["usage"].(map[string]any)["input_tokens"] = 1.5 },
		"missing answer":    func(e map[string]any) { delete(e["result"].(map[string]any)["answers"].(map[string]any), "hate") },
		"extra answer": func(e map[string]any) {
			e["result"].(map[string]any)["answers"].(map[string]any)["unknown"] = map[string]any{"type": "noul", "noul": 0}
		},
		"null answer": func(e map[string]any) { e["result"].(map[string]any)["answers"].(map[string]any)["hate"] = nil },
		"wrong type": func(e map[string]any) {
			e["result"].(map[string]any)["answers"].(map[string]any)["hate"] = map[string]any{"type": "score", "noul": 0.1}
		},
		"negative score": func(e map[string]any) {
			e["result"].(map[string]any)["answers"].(map[string]any)["hate"] = map[string]any{"type": "noul", "noul": -0.01}
		},
		"over score": func(e map[string]any) {
			e["result"].(map[string]any)["answers"].(map[string]any)["hate"] = map[string]any{"type": "noul", "noul": 1.01}
		},
		"string score": func(e map[string]any) {
			e["result"].(map[string]any)["answers"].(map[string]any)["hate"] = map[string]any{"type": "noul", "noul": "NaN"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			envelope := cloudflareTestEnvelope()
			mutate(envelope)
			body, err := json.Marshal(envelope)
			require.NoError(t, err)
			result, err := decodeCloudflareModerationResponse(bytes.NewReader(body), 0, 0, categories)
			require.Error(t, err)
			require.Nil(t, result)
			require.NotContains(t, err.Error(), "secret")
		})
	}
	for _, body := range []string{"{}", "{", `{"success":true,"result":{"model":"m","answers":{"hate":{"type":"noul","noul":1e999}}}}`, strings.Repeat(" ", (1<<20)+1)} {
		result, err := decodeCloudflareModerationResponse(strings.NewReader(body), 0, 0, categories)
		require.Error(t, err)
		require.Nil(t, result)
	}
}

func TestContentModerationCloudflareConfigValidation(t *testing.T) {
	cfg := cloudflareTestConfig("https://api.cloudflare.com")
	require.NoError(t, validateCloudflareModerationConfig(cfg, true))
	for _, account := range []string{"", "short", strings.Repeat("g", 32), cloudflareTestAccountID + "/../", cloudflareTestAccountID + "\n"} {
		copy := *cfg
		copy.CloudflareAccountID = account
		require.Error(t, validateCloudflareModerationConfig(&copy, true))
	}
	for _, gateway := range []string{"x\r\nAuthorization: secret", "a/b", "a?b", "a b", "-first", strings.Repeat("a", 65)} {
		copy := *cfg
		copy.CloudflareGatewayID = gateway
		require.Error(t, validateCloudflareModerationConfig(&copy, true))
	}
	for _, base := range []string{"http://api.cloudflare.com/client/v4", "https://user:secret@api.cloudflare.com/client/v4", "https://api.cloudflare.com/client/v4?q=secret", "https://api.cloudflare.com/client/v4#secret", "https://api.cloudflare.com/client/v4/accounts/bad", "https://api.cloudflare.com/client/%76%34", "//api.cloudflare.com/client/v4"} {
		copy := *cfg
		copy.BaseURL = base
		err := validateCloudflareModerationConfig(&copy, true)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "secret")
	}
	cfg.Model = "@cf/cloudflare/clef-flash"
	require.Error(t, validateCloudflareModerationConfig(cfg, true))
}

func TestContentModerationCloudflareMediaBoundaries(t *testing.T) {
	pngBytes := cloudflareTestPNG(t, 2, 2)
	valid := cloudflareTestDataURL("png", pngBytes)
	prepare := func(text string, images ...string) (cloudflareModerationRequest, int, error) {
		return prepareCloudflareModerationInput((ContentModerationInput{Text: text, Images: images}).moderationInputForEngine("cloudflare"), nil)
	}
	request, skipped, err := prepare("", valid)
	require.NoError(t, err)
	require.Len(t, request.Images, 1)
	require.Zero(t, skipped)
	_, skipped, err = prepare("", "https://example.invalid/a.png", "data:image/gif;base64,R0lG")
	require.ErrorContains(t, err, "no text or supported")
	require.Equal(t, 2, skipped)
	_, _, err = prepare("", valid, valid, valid, valid)
	require.NoError(t, err)
	_, _, err = prepare("", valid, valid, valid, valid, valid)
	require.ErrorContains(t, err, "at most 4")
	for _, invalid := range []string{"data:image/png;base64,!!!", "data:image/png;base64,", cloudflareTestDataURL("jpeg", pngBytes), cloudflareTestDataURL("png", []byte("not an image"))} {
		_, _, err = prepare("text does not excuse malformed media", invalid)
		require.Error(t, err)
	}
	tooLarge := make([]byte, cloudflareMaxImageBytes+1)
	copy(tooLarge, pngBytes)
	_, _, err = prepare("", cloudflareTestDataURL("png", tooLarge))
	require.ErrorContains(t, err, "4 MiB")
	threeMiB := make([]byte, 3<<20)
	copy(threeMiB, pngBytes)
	largeURL := cloudflareTestDataURL("png", threeMiB)
	_, _, err = prepare("", largeURL, largeURL, largeURL)
	require.ErrorContains(t, err, "8 MiB total")
	_, _, err = prepare("", cloudflareTestDataURL("png", cloudflareTestPNG(t, 4001, 4000)))
	require.ErrorContains(t, err, "16 megapixels")
	var jpegBytes bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegBytes, image.NewGray(image.Rect(0, 0, 2, 2)), nil))
	_, _, err = prepare("", cloudflareTestDataURL("jpeg", jpegBytes.Bytes()))
	require.NoError(t, err)
	_, _, err = prepare(strings.Repeat("界", maxModerationInputRunes))
	require.ErrorContains(t, err, "text was not truncated")
}

func TestContentModerationCloudflareProfilesAndKeyIsolation(t *testing.T) {
	repo := &contentModerationTestSettingRepo{values: map[string]string{SettingKeyContentModerationConfig: `{"enabled":true,"mode":"pre_block","api_key":"shared-token","base_url":"https://openai.example","model":"omni","typesafe":{"base_url":"https://typesafe.example","model":"jev-test","api_keys":["shared-token"],"thresholds":{"sexual":0.91}}}`}}
	s := &ContentModerationService{settingRepo: repo}
	engine := "cloudflare"
	account := cloudflareTestAccountID
	gateway := "audit-gateway"
	keys := []string{"shared-token"}
	thresholds := map[string]float64{"sexual": 0.82}
	view, err := s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{Engine: &engine, EngineConfigs: map[string]UpdateContentModerationEngineInput{
		"cloudflare": {CloudflareAccountID: &account, CloudflareGatewayID: &gateway, APIKeys: &keys, Thresholds: &thresholds},
	}})
	require.NoError(t, err)
	require.Equal(t, "clef-flash", view.Model)
	require.Equal(t, account, view.CloudflareAccountID)
	require.Equal(t, gateway, view.CloudflareGatewayID)
	require.Equal(t, 0.82, view.Thresholds["sexual"])
	var stored ContentModerationConfig
	require.NoError(t, json.Unmarshal([]byte(repo.values[SettingKeyContentModerationConfig]), &stored))
	require.Equal(t, "omni", stored.Model)
	require.Equal(t, keys, stored.APIKeys)
	require.Equal(t, keys, stored.TypeSafe.APIKeys)
	require.Equal(t, keys, stored.Cloudflare.APIKeys)
	raw, err := json.Marshal(view)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "shared-token")
	s.markAPIKeyError("shared-token", "cloudflare moderation API status 401", 1, 401, "cloudflare")
	require.True(t, s.isAPIKeyFrozen("shared-token", time.Now(), "cloudflare"))
	require.False(t, s.isAPIKeyFrozen("shared-token", time.Now(), "typesafe"))
	require.False(t, s.isAPIKeyFrozen("shared-token", time.Now(), "openai"))
	require.NotEqual(t, scopedModerationKeyHash("shared-token", "cloudflare"), scopedModerationKeyHash("shared-token", "typesafe"))
	engine = "typesafe"
	view, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{Engine: &engine})
	require.NoError(t, err)
	require.Equal(t, "jev-test", view.Model)
	require.Equal(t, 0.91, view.Thresholds["sexual"])
	require.Equal(t, 0.82, view.EngineConfigs["cloudflare"].Thresholds["sexual"])
	engine = "openai"
	view, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{Engine: &engine})
	require.NoError(t, err)
	require.Equal(t, "omni", view.Model)
	require.Equal(t, 1, view.APIKeyCount)
	_, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{"cloudflare": {ClearAPIKey: true, CloudflareAccountID: new(string)}}})
	require.NoError(t, err)
}

func TestContentModerationCloudflareRetriesAndFailurePolicy(t *testing.T) {
	for _, status := range []int{400, 401, 429, 500, 200} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"secret":"cloudflare-test-token","success":true,"result":{}}`)
			}))
			defer server.Close()
			repo := &contentModerationTestRepo{}
			s := &ContentModerationService{httpClient: server.Client(), repo: repo}
			cfg := cloudflareTestConfig(server.URL)
			cfg.APIKeys = []string{"cloudflare-test-token", "second-token"}
			cfg.RetryCount = 1
			cfg.RecordNonHits = true
			decision := s.checkSync(context.Background(), ContentModerationCheckInput{UserID: 123}, cfg, ContentModerationInput{Text: "audit", Images: []string{"https://invalid/image"}}, "hash", nil, true)
			require.True(t, decision.Allowed)
			require.False(t, decision.Flagged)
			want := int32(2)
			if status == 400 {
				want = 1
			}
			require.Equal(t, want, calls.Load())
			require.Len(t, repo.logs, 1)
			require.Equal(t, "error", repo.logs[0].Action)
			require.Empty(t, repo.logs[0].EngineMeta.Model)
			require.Equal(t, 1, repo.logs[0].EngineMeta.SkippedImages)
			statuses := s.apiKeyStatuses(cfg.APIKeys, "cloudflare")
			for _, item := range statuses {
				require.NotContains(t, item.LastError, "cloudflare-test-token")
			}
			require.False(t, s.isAPIKeyFrozen(cfg.APIKeys[0], time.Now(), "typesafe"))
		})
	}
}

func TestContentModerationCloudflareTestProfileDoesNotActivate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer saved-cloudflare-token", r.Header.Get("Authorization"))
		require.Empty(t, r.Header.Get("cf-aig-gateway-id"))
		require.NoError(t, json.NewEncoder(w).Encode(cloudflareTestEnvelope()))
	}))
	defer server.Close()
	cfg := defaultContentModerationConfig()
	cfg.Cloudflare = moderationEngineDefaults("cloudflare")
	cfg.Cloudflare.BaseURL = server.URL + "/client/v4"
	cfg.Cloudflare.CloudflareAccountID = cloudflareTestAccountID
	cfg.Cloudflare.CloudflareGatewayID = "saved-gateway"
	cfg.Cloudflare.APIKeys = []string{"saved-cloudflare-token"}
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	repo := &contentModerationTestSettingRepo{values: map[string]string{SettingKeyContentModerationConfig: string(raw)}}
	s := &ContentModerationService{settingRepo: repo, httpClient: server.Client()}
	result, err := s.TestAPIKeys(context.Background(), TestContentModerationAPIKeysInput{Engine: "cloudflare", Prompt: "test", CloudflareGatewayID: new(string)})
	require.NoError(t, err)
	require.NotNil(t, result.AuditResult)
	require.Equal(t, "cloudflare", result.AuditResult.EngineMeta.Engine)
	require.Equal(t, string(raw), repo.values[SettingKeyContentModerationConfig])
}

func TestContentModerationCloudflareDoesNotFollowRedirects(t *testing.T) {
	var redirected atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/leak" {
			redirected.Add(1)
			return
		}
		http.Redirect(w, r, "/leak", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	cfg := cloudflareTestConfig(server.URL)
	s := &ContentModerationService{httpClient: server.Client()}
	status := 0
	_, err := s.callModerationOnceWithInput(context.Background(), cfg, "secret", "text", &status)
	require.ErrorContains(t, err, "307")
	require.Equal(t, 307, status)
	require.Zero(t, redirected.Load())
}

func TestContentModerationCloudflareSavedTokenStaysAtItsOrigin(t *testing.T) {
	repo := &contentModerationTestSettingRepo{values: map[string]string{SettingKeyContentModerationConfig: `{"cloudflare":{"base_url":"https://api.cloudflare.com/client/v4","model":"clef-flash","cloudflare_account_id":"0123456789abcdef0123456789abcdef","api_keys":["old-token"]}}`}}
	s := &ContentModerationService{settingRepo: repo}
	other := "https://example.invalid/client/v4"
	_, err := s.TestAPIKeys(context.Background(), TestContentModerationAPIKeysInput{Engine: "cloudflare", BaseURL: other})
	require.ErrorContains(t, err, "密钥")
	_, err = s.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{EngineConfigs: map[string]UpdateContentModerationEngineInput{"cloudflare": {BaseURL: &other}}})
	require.ErrorContains(t, err, "密钥")
}
