//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIImagesQualityPricingOnNativeRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, model, quality, complexity        string
		base, low, high, perImage               float64
		countBilling, groupPrice, multipartEdit bool
	}{
		{"image2 low", "gpt-image-2", "low", "", 0.12090, 0.08450, 0.24141, 0.08450, true, false, false},
		{"image2 high", "gpt-image-2", "high", "", 0.12090, 0.08450, 0.24141, 0.24141, true, false, false},
		{"image25 xhigh", "gpt-image-2.5-flare", "xhigh", "", 0.14859, 0.11141, 0.27859, 0.27859, true, false, false},
		{"image26 edit max", "gpt-image-2.6-sunburst", "max", "low", 0.14859, 0.11141, 0.27859, 0.27859, true, true, true},
		{"image26 edit medium", "gpt-image-2.6-flare", "medium", "high", 0.14859, 0.11141, 0.27859, 0.14859, true, false, true},
		{"auto uses base", "gpt-image-2.6-sunburst", "auto", "high", 0.14859, 0.11141, 0.27859, 0.14859, true, false, false},
		{"missing quality uses base", "gpt-image-2.6-flare", "", "high", 0.14859, 0.11141, 0.27859, 0.14859, true, false, false},
		{"count setting off preserves existing price", "gpt-image-2.6-sunburst", "high", "", 0.14859, 0.11141, 0.27859, 0.14859, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const count = 2
			gid := int64(53)
			group := &Group{ID: gid, Platform: PlatformOpenAI, RateMultiplier: 1, Hydrated: true,
				AllowImageGeneration: true, ImageCountBilling: tc.countBilling}
			key := &APIKey{ID: 3, GroupID: &gid, Group: group}

			resolver := newOpenAIImageChannelPricingResolverForTest(t, gid, tc.model, tc.base)
			cache := resolver.channelService.cache.Load().(*channelCache)
			price := cache.pricingByGroupModel[channelModelKey{groupID: gid, model: tc.model}]
			price.ReasoningEffortMultipliers = map[string]float64{
				"low": tc.low / tc.base, "medium": 1, "high": tc.high / tc.base, "xhigh": tc.high / tc.base, "max": tc.high / tc.base,
			}
			if tc.groupPrice {
				clone := price.Clone()
				clone.Models = []string{tc.model}
				group.ModelPricing = []ChannelModelPricing{clone}
				price.ReasoningEffortMultipliers = nil
			}
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			userRepo := &openAIRecordUsageUserRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = resolver
			svc.httpUpstream = &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"quality-price"}},
				Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aGVsbG8="},{"b64_json":"aGk="}],"usage":{"input_tokens":20,"output_tokens":100,"output_tokens_details":{"image_tokens":100}}}`)),
			}}
			body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"Draw a square","quality":%q,"complexity":%q}`, tc.model, tc.quality, tc.complexity))
			contentType, endpoint := "application/json", "/v1/images/generations"
			if tc.multipartEdit {
				var form bytes.Buffer
				w := multipart.NewWriter(&form)
				require.NoError(t, w.WriteField("model", tc.model))
				require.NoError(t, w.WriteField("prompt", "Draw a square"))
				require.NoError(t, w.WriteField("quality", tc.quality))
				require.NoError(t, w.WriteField("complexity", tc.complexity))
				file, err := w.CreateFormFile("image", "source.png")
				require.NoError(t, err)
				_, err = file.Write([]byte("image fixture"))
				require.NoError(t, err)
				require.NoError(t, w.Close())
				body, contentType, endpoint = form.Bytes(), w.FormDataContentType(), "/v1/images/edits"
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", contentType)
			c.Set("api_key", key)

			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			account := &Account{ID: 7, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-key", "base_url": "https://image-upstream.example/v1"}}
			result, err := svc.ForwardImages(context.Background(), c, account, body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, count, result.ImageCount)
			require.NoError(t, svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result,
				APIKey: key, User: &User{ID: 1}, Account: account, PricingAt: time.Now()}))
			require.NotNil(t, usageRepo.lastLog)
			require.Equal(t, string(BillingModeImage), *usageRepo.lastLog.BillingMode)
			require.InDelta(t, tc.perImage*count, usageRepo.lastLog.ActualCost, 1e-10)
			require.InDelta(t, tc.perImage*count, userRepo.lastAmount, 1e-10)
		})
	}
}
