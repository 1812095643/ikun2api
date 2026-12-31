package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const openAIAccountTestImagePNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jEn8AAAAASUVORK5CYII="

func TestAccountTestService_OpenAIImageOAuthHandlesOutputItemDoneFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"text/event-stream"},
			},
			Body: io.NopCloser(strings.NewReader(
				"data: {\"type\":\"response.output_item.done\",\"item\":{\"id\":\"ig_123\",\"type\":\"image_generation_call\",\"result\":\"aGVsbG8=\",\"revised_prompt\":\"draw a cat\",\"output_format\":\"png\"}}\n\n" +
					"data: {\"type\":\"response.completed\",\"response\":{\"created_at\":1710000006,\"tool_usage\":{\"image_gen\":{\"images\":1}},\"output\":[]}}\n\n" +
					"data: [DONE]\n\n",
			)),
		},
	}
	svc := &AccountTestService{httpUpstream: upstream}
	account := &Account{
		ID:       53,
		Name:     "openai-oauth",
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token": "token-123",
		},
	}

	err := svc.testOpenAIImageOAuth(c, context.Background(), account, "gpt-image-1", "draw a cat")
	require.NoError(t, err)
	require.NotNil(t, upstream.lastReq)
	require.Equal(t, HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileFromContext(upstream.lastReq.Context()))
	require.Contains(t, rec.Body.String(), "Calling Codex /responses image tool")
	require.Contains(t, rec.Body.String(), "data:image/png;base64,aGVsbG8=")
	require.Contains(t, rec.Body.String(), "\"success\":true")
}

func TestAccountTestService_OpenAIImageAPIKeyUsesConfiguredV1BaseURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"application/json"},
			},
			Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"` + openAIAccountTestImagePNG + `","revised_prompt":"draw a cat"}]}`)),
		},
	}
	svc := &AccountTestService{
		httpUpstream: upstream,
		cfg:          &config.Config{},
	}
	account := &Account{
		ID:       54,
		Name:     "openai-apikey",
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "test-api-key",
			"base_url": "https://image-upstream.example/v1",
			"model_mapping": map[string]any{
				"gpt-image-2.5-flare": "gpt-image-2.5-flare-zj",
			},
		},
		Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"4K"}},
	}

	err := svc.testOpenAIAccountConnection(c, account, "gpt-image-2.5-flare", "draw a cat", AccountTestModeDefault)
	require.NoError(t, err)
	require.NotNil(t, upstream.lastReq)
	require.Equal(t, HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileFromContext(upstream.lastReq.Context()))
	require.Equal(t, "https://image-upstream.example/v1/images/generations", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer test-api-key", upstream.lastReq.Header.Get("Authorization"))
	require.JSONEq(t, `{"model":"gpt-image-2.5-flare-zj","prompt":"draw a cat","n":1,"size":"3840x2160","quality":"medium"}`, string(upstream.lastBody))
	require.Contains(t, rec.Body.String(), "data:image/png;base64,"+openAIAccountTestImagePNG)
	require.Contains(t, rec.Body.String(), "\"success\":true")
}

func TestAccountTestService_OpenAIImageAPIKeyOmitsUnsupportedResponseFormat(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, model := range []string{
		"gpt-image-1",
		"gpt-image-1-mini",
		"gpt-image-1.5",
		"gpt-image-2",
		"gpt-image-2-2026-04-21",
		"gpt-image-2.5-flare",
	} {
		t.Run(model, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

			upstream := &httpUpstreamRecorder{
				resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"` + openAIAccountTestImagePNG + `"}]}`)),
				},
			}
			svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
			account := &Account{
				ID: 54, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-api-key"},
			}

			err := svc.testOpenAIAccountConnection(c, account, model, "draw a cat", AccountTestModeDefault)

			require.NoError(t, err)
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "https://api.openai.com/v1/images/generations", upstream.lastReq.URL.String())
			var payload map[string]any
			require.NoError(t, json.Unmarshal(upstream.lastBody, &payload))
			require.Equal(t, model, payload["model"])
			require.Equal(t, "draw a cat", payload["prompt"])
			require.Equal(t, float64(1), payload["n"])
			require.Equal(t, "1024x1024", payload["size"])
			require.Equal(t, "medium", payload["quality"])
			// GPT Image models always return base64 images and reject this legacy parameter.
			require.NotContains(t, payload, "response_format")
			require.Contains(t, rec.Body.String(), "data:image/png;base64,"+openAIAccountTestImagePNG)
			require.Contains(t, rec.Body.String(), `"success":true`)
		})
	}
}

func TestAccountTestService_OpenAIImageAPIKeyRequiresPreviewableOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const signedURL = "https://images.example.test/generated%2Fcat.png?signature=example%2Bvalue&expires=20261221"
	const dataURL = "data:image/png;base64," + openAIAccountTestImagePNG
	for _, tt := range []struct {
		name string
		data []map[string]string
		want string
	}{
		{name: "signed URL only", data: []map[string]string{{"url": signedURL}}, want: signedURL},
		{name: "inline URL", data: []map[string]string{{"url": dataURL}}, want: dataURL},
		{name: "prefer original image bytes", data: []map[string]string{{"b64_json": openAIAccountTestImagePNG, "url": signedURL}}, want: dataURL},
		{name: "invalid inline falls back to URL", data: []map[string]string{{"b64_json": "aGVsbG8=", "url": signedURL}}, want: signedURL},
		{name: "empty output", data: []map[string]string{{"revised_prompt": "a cat"}}},
		{name: "unsupported links", data: []map[string]string{{"url": "data:text/html;base64,QUJD"}, {"url": "https://127.0.0.1/image.png"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"data": tt.data})
			require.NoError(t, err)
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(string(body))),
			}}
			svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)
			account := &Account{
				ID: 54, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-api-key", "base_url": "https://api.example.test/v1"},
			}
			err = svc.testOpenAIImageAPIKey(c, c.Request.Context(), account, "gpt-image-2.6-flare", "draw a cat")
			var events []TestEvent
			for _, line := range strings.Split(rec.Body.String(), "\n") {
				if payload, ok := strings.CutPrefix(line, "data: "); ok {
					var event TestEvent
					require.NoError(t, json.Unmarshal([]byte(payload), &event))
					events = append(events, event)
				}
			}
			if tt.want == "" {
				require.Error(t, err)
				require.Len(t, events, 2)
				require.Equal(t, "error", events[1].Type)
				require.Equal(t, "image_no_output", events[1].Code)
				return
			}
			require.NoError(t, err)
			require.Len(t, events, 3)
			require.Equal(t, "image", events[1].Type)
			require.Equal(t, tt.want, events[1].ImageURL)
			require.Equal(t, "test_complete", events[2].Type)
			require.True(t, events[2].Success)
		})
	}
}

func TestAccountTestService_OpenAIImagePassthroughIgnoresStaleMappingTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name  string
		extra map[string]any
	}{
		{
			name:  "unfiltered passthrough",
			extra: map[string]any{"openai_passthrough": true},
		},
		{
			name:  "filtered passthrough allowlist",
			extra: map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

			upstream := &httpUpstreamRecorder{
				resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"` + openAIAccountTestImagePNG + `"}]}`)),
				},
			}
			svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
			account := &Account{
				ID:       55,
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
				Credentials: map[string]any{
					"api_key":  "test-api-key",
					"base_url": "https://image-upstream.example/v1",
					"model_mapping": map[string]any{
						"gpt-image-2.6-sunburst": "stale-non-image-target",
					},
				},
				Extra: tc.extra,
			}

			err := svc.testOpenAIAccountConnection(c, account, "gpt-image-2.6-sunburst", "draw a cat", AccountTestModeDefault)
			require.NoError(t, err)
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "https://image-upstream.example/v1/images/generations", upstream.lastReq.URL.String())

			var payload map[string]any
			require.NoError(t, json.Unmarshal(upstream.lastBody, &payload))
			require.Equal(t, "gpt-image-2.6-sunburst", payload["model"])
			require.Contains(t, rec.Body.String(), `"success":true`)
		})
	}
}

func TestAccountTestService_OpenAIImageNonPassthroughResolvesTrimmedAliasTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"` + openAIAccountTestImagePNG + `"}]}`)),
		},
	}
	svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
	account := &Account{
		ID:       56,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "test-api-key",
			"base_url": "https://image-upstream.example/v1",
			"model_mapping": map[string]any{
				"paint": "  gpt-image-2.5-flare  ",
			},
		},
	}

	err := svc.testOpenAIAccountConnection(c, account, "paint", "draw a cat", AccountTestModeDefault)
	require.NoError(t, err)
	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://image-upstream.example/v1/images/generations", upstream.lastReq.URL.String())

	var payload map[string]any
	require.NoError(t, json.Unmarshal(upstream.lastBody, &payload))
	require.Equal(t, "gpt-image-2.5-flare", payload["model"])
	require.Contains(t, rec.Body.String(), `"success":true`)
}
