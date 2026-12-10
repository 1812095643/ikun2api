package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIImageDefaultsJSONForwarding(t *testing.T) {
	for _, tc := range []struct {
		name, fields, size, quality string
	}{
		{"missing", "", "1024x1024", "medium"},
		{"empty", `,"size":" ","quality":""`, "1024x1024", "medium"},
		{"null", `,"size":null,"quality":null`, "1024x1024", "medium"},
		{"explicit size", `,"size":"2160x3840"`, "2160x3840", "medium"},
		{"explicit quality", `,"quality":"high"`, "1024x1024", "high"},
		{"explicit auto", `,"size":"auto","quality":"auto"`, "auto", "auto"},
		{"invalid explicit values remain upstream responsibility", `,"size":42,"quality":true`, "42", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"gpt-image-2","prompt":"draw a 4K poster","metadata":{"sequence":9007199254740993}` + tc.fields + `}`)
			upstream := &httpUpstreamRecorder{resp: openAIImagesJSONResponse()}
			svc := newOpenAIImagesTestService(upstream)
			c, _ := newOpenAIImagesTestContext(t, body)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			require.Equal(t, tc.size, parsed.Size)
			require.Equal(t, tc.quality, parsed.Quality)
			_, err = svc.ForwardImages(context.Background(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, tc.size, gjson.GetBytes(upstream.lastBody, "size").String())
			require.Equal(t, tc.quality, gjson.GetBytes(upstream.lastBody, "quality").String())
			require.Equal(t, "9007199254740993", gjson.GetBytes(upstream.lastBody, "metadata.sequence").Raw)
			require.Equal(t, gjson.GetBytes(body, "prompt").String(), gjson.GetBytes(upstream.lastBody, "prompt").String())
		})
	}
}

func TestOpenAIImageDefaultsJSONEditForwarding(t *testing.T) {
	const payload = `{
		"model": "gpt-image-2.5-sunburst",
		"prompt": "把图1上衣替换成图2的上衣，同时图1的模特替换成图3的模特",
		"images": [
			{"image_url": "https://images.example/first.jpg"},
			{"image_url": "https://images.example/second.jpg"},
			{"image_url": "https://images.example/third.png"}
		],
		"input_fidelity": "high",
		"background": "auto",
		"output_format": "png",
		"response_format": "url",
		"n": 1,
		"moderation": "auto",
		"user": "user-123"`
	for _, tc := range []struct {
		name, fields, wantFields, quality string
	}{
		{"explicit", `,"size":"auto","quality":"xhigh"`, `,"size":"auto","quality":"xhigh"`, "xhigh"},
		{"missing", "", `,"size":"1024x1024","quality":"medium"`, "medium"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(payload + tc.fields + "}")
			account := newOpenAIImagesAPIKeyAccount()
			account.Credentials["base_url"] = "https://images-upstream.example/v1"
			account.Credentials["model_mapping"] = map[string]any{"gpt-image-2.5-sunburst": "gpt-image-2.5-sunburst-zj"}
			upstream := &httpUpstreamRecorder{resp: openAIImagesJSONResponse()}
			svc := newOpenAIImagesTestService(upstream)
			c, _ := newOpenAIImagesTestContext(t, body)
			c.Request.URL.Path = openAIImagesEditsEndpoint
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := svc.ForwardImages(c.Request.Context(), c, account, body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, "https://images-upstream.example/v1/images/edits", upstream.lastReq.URL.String())
			require.Equal(t, "application/json", upstream.lastReq.Header.Get("Content-Type"))
			wantBody := strings.Replace(payload, "gpt-image-2.5-sunburst", "gpt-image-2.5-sunburst-zj", 1) + tc.wantFields + "}"
			require.JSONEq(t, wantBody, string(upstream.lastBody))
			require.Equal(t, tc.quality, result.imageBillingQuality)
		})
	}
}

func TestOpenAIImageDefaultsMultipartForwarding(t *testing.T) {
	for _, tc := range []struct {
		name, size, quality, wantSize, wantQuality string
	}{
		{"missing", "", "", "1024x1024", "medium"},
		{"blank", " ", " ", "1024x1024", "medium"},
		{"explicit", "3840x2160", "high", "3840x2160", "high"},
		{"production edit", "1536x1024", "high", "1536x1024", "high"},
		{"auto", "auto", "auto", "auto", "auto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			require.NoError(t, writer.WriteField("model", "gpt-image-2.6-flare"))
			require.NoError(t, writer.WriteField("prompt", "edit this image"))
			if tc.size != "" {
				require.NoError(t, writer.WriteField("size", tc.size))
			}
			if tc.quality != "" {
				require.NoError(t, writer.WriteField("quality", tc.quality))
			}
			image := []byte("\x89PNG\r\n\x1a\n\x00\xffimage-content")
			part, err := writer.CreateFormFile("image[]", "original.png")
			require.NoError(t, err)
			_, err = part.Write(image)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			upstream := &httpUpstreamRecorder{resp: openAIImagesJSONResponse()}
			svc := newOpenAIImagesTestService(upstream)
			c, _ := newOpenAIImagesTestContext(t, body.Bytes())
			c.Request.URL.Path = openAIImagesEditsEndpoint
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())
			parsed, err := svc.ParseOpenAIImagesRequest(c, body.Bytes())
			require.NoError(t, err)
			account := newOpenAIImagesAPIKeyAccount()
			account.Credentials["model_mapping"] = map[string]any{"gpt-image-2.6-flare": "gpt-image-2.6-flare-zj"}
			_, err = svc.ForwardImages(context.Background(), c, account, body.Bytes(), parsed, "")
			require.NoError(t, err)
			_, params, err := mime.ParseMediaType(upstream.lastReq.Header.Get("Content-Type"))
			require.NoError(t, err)
			reader := multipart.NewReader(bytes.NewReader(upstream.lastBody), params["boundary"])
			fields := map[string][]string{}
			for {
				part, err := reader.NextPart()
				if err == io.EOF {
					break
				}
				require.NoError(t, err)
				data, err := io.ReadAll(part)
				require.NoError(t, err)
				if part.FileName() != "" {
					require.Equal(t, "image[]", part.FormName())
					require.Equal(t, "original.png", part.FileName())
					require.Equal(t, image, data)
				} else {
					fields[part.FormName()] = append(fields[part.FormName()], string(data))
				}
			}
			require.Equal(t, []string{tc.wantSize}, fields["size"])
			require.Equal(t, []string{tc.wantQuality}, fields["quality"])
			require.Equal(t, []string{"gpt-image-2.6-flare-zj"}, fields["model"])
			require.Equal(t, []string{"edit this image"}, fields["prompt"])
		})
	}
}

func TestOpenAIImageDefaultsOAuthPayloads(t *testing.T) {
	for _, model := range []string{"gpt-image-1", "gpt-image-2", "gpt-image-2.6-flare"} {
		t.Run(model, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw"}`, model))
			c, _ := newOpenAIImagesTestContext(t, body)
			parsed, err := newOpenAIImagesTestService(nil).ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			require.Equal(t, ImageBillingSize1K, parsed.SizeTier)
			require.False(t, parsed.ExplicitSize)
			payload, _, err := buildOpenAIImagesOAuthPayload(parsed, model)
			require.NoError(t, err)
			prefix := ""
			if !usesCodexDirectImages(model) {
				prefix = "tools.0."
			}
			require.Equal(t, "1024x1024", gjson.GetBytes(payload, prefix+"size").String())
			require.Equal(t, "medium", gjson.GetBytes(payload, prefix+"quality").String())
		})
	}
}

func TestOpenAIImageDefaultsResponsesCompatibility(t *testing.T) {
	for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth, AccountTypeSetupToken} {
		for _, tc := range []struct {
			name, tool, top, size, quality string
		}{
			{"missing", `{"type":"image_generation"}`, "", "1024x1024", "medium"},
			{"explicit", `{"type":"image_generation","size":"2160x3840","quality":"high"}`, "", "2160x3840", "high"},
			{"auto", `{"type":"image_generation","size":"auto","quality":"auto"}`, "", "auto", "auto"},
			{"top level", `{"type":"image_generation","model":"gpt-image-2"}`, `,"size":"2048x2048","quality":"low"`, "2048x2048", "low"},
			{"tool takes precedence", `{"type":"image_generation","size":"1024x1536","quality":"high"}`, `,"size":"2048x2048","quality":"low"`, "1024x1536", "high"},
			{"null", `{"type":"image_generation","size":null,"quality":" "}`, "", "1024x1024", "medium"},
		} {
			t.Run(accountType+"/"+tc.name, func(t *testing.T) {
				body := []byte(`{"model":"gpt-5.4","input":"draw","metadata":{"sequence":9007199254740993},"tools":[` + tc.tool + `]` + tc.top + `}`)
				account := &Account{Platform: PlatformOpenAI, Type: accountType}
				next, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, account, false)
				require.NoError(t, err)
				require.Equal(t, tc.size, gjson.GetBytes(next, "tools.0.size").String())
				require.Equal(t, tc.quality, gjson.GetBytes(next, "tools.0.quality").String())
				if accountType == AccountTypeAPIKey {
					require.Equal(t, "9007199254740993", gjson.GetBytes(next, "metadata.sequence").Raw)
				}
				require.Equal(t, tc.size, OpenAIResponsesImageRequestSize(body))
				again, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(next, account, false)
				require.NoError(t, err)
				require.JSONEq(t, string(next), string(again))
			})
		}
	}
	for _, body := range []string{
		`{"model":"gpt-5.4","input":"hi","tools":[{"type":"function","name":"draw","parameters":{}}]}`,
		`{"model":"gpt-5.4","input":"hi","tools":[{"type":"namespace","name":"image_gen","tools":[]}]}`,
		`{"model":"gpt-5.4","input":"draw","tools":[{"type":"image_generation","model":"gemini-3-pro-image"}]}`,
	} {
		t.Run("non GPT tool/"+body, func(t *testing.T) {
			next, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody([]byte(body), &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, false)
			require.NoError(t, err)
			require.False(t, gjson.GetBytes(next, "tools.0.size").Exists())
			require.False(t, gjson.GetBytes(next, "tools.0.quality").Exists())
		})
	}
}

func TestOpenAIImageDefaultsResponsesForwarding(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprint(passthrough), func(t *testing.T) {
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"resp_defaults","output":[{"id":"ig_defaults","type":"image_generation_call","result":"image"}],"usage":{"input_tokens":1,"output_tokens":2}}`)),
			}}
			svc := newOpenAIImageGenerationControlTestService(upstream)
			c, _ := newOpenAIImageGenerationControlTestContext(true, "curl/8.0")
			account := newOpenAIImageGenerationControlTestAccount()
			account.Extra = map[string]any{"openai_passthrough": passthrough, "use_responses_api": true}
			body := []byte(`{"model":"gpt-5.4","input":"draw a 4K poster","stream":false,"tools":[{"type":"image_generation"}]}`)
			result, err := svc.Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "1024x1024", gjson.GetBytes(upstream.lastBody, "tools.0.size").String())
			require.Equal(t, "medium", gjson.GetBytes(upstream.lastBody, "tools.0.quality").String())
			require.Equal(t, ImageBillingSize1K, result.ImageSize)
			require.Equal(t, "1024x1024", result.ImageInputSize)
		})
	}
}

func TestOpenAIImageDefaultsImageOnlyResponses(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			body := map[string]any{"model": "gpt-image-2", "prompt": "draw"}
			wantSize, wantQuality := "1024x1024", "medium"
			if explicit {
				wantSize, wantQuality = "3840x2160", "high"
				body["size"], body["quality"] = wantSize, wantQuality
			}
			require.True(t, normalizeOpenAIResponsesImageOnlyModel(body))
			tool := body["tools"].([]any)[0].(map[string]any)
			require.Equal(t, wantSize, tool["size"])
			require.Equal(t, wantQuality, tool["quality"])
		})
	}
}

func TestOpenAIImageDefaultsCompatibleModelsUnchanged(t *testing.T) {
	for _, model := range []string{"gemini-3-pro-image", "grok-imagine-image"} {
		t.Run(model, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw"}`, model))
			c, _ := newOpenAIImagesTestContext(t, body)
			parsed, err := newOpenAIImagesTestService(nil).ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			require.Empty(t, parsed.Size)
			require.Empty(t, parsed.Quality)
			next, _, err := rewriteOpenAIImagesModel(body, "application/json", model)
			require.NoError(t, err)
			require.False(t, strings.Contains(string(next), `"size"`))
			require.False(t, strings.Contains(string(next), `"quality"`))
		})
	}
}
