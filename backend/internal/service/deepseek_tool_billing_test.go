package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekToolBillingUsesProviderUnitsAndFrozenQuote(t *testing.T) {
	tests := []struct {
		tool    DeepSeekTool
		result  string
		units   int
		baseUSD float64
	}{
		{DeepSeekToolSearch, `{"results":[{"url":"https://example.test/a"},{"url":"https://example.test/b"}]}`, 1, 0.005},
		{DeepSeekToolFetch, `{"content":"some page content"}`, 1, 0.005},
		{DeepSeekToolOCR, `{"page_count":3,"usage":{"input_tokens":8765}}`, 3, 0.0045},
		{DeepSeekToolTTS, "", 6, 0.0018},
		{DeepSeekToolASR, `{"text":"sample","duration_ms":3201}`, 4, 0.78 * 4 / 3600},
	}
	g := &Group{ID: 8, Platform: PlatformDeepseek, RateMultiplier: 0.25}
	key := &APIKey{GroupID: &g.ID, Group: g, User: &User{ID: 1}}
	svc := &OpenAIGatewayService{}
	for _, tt := range tests {
		t.Run(string(tt.tool), func(t *testing.T) {
			units := deepSeekToolResultUnits(tt.tool, []byte(tt.result))
			if tt.tool == DeepSeekToolTTS {
				input, err := tt.tool.ParseRequest("application/json", []byte(`{"text":"汉A字🧪"}`))
				require.NoError(t, err)
				units = input.ReserveUnits
			}
			require.Equal(t, tt.units, units)
			ctx := svc.WithDeepSeekToolPricing(context.Background(), key, tt.tool)
			price, ok := svc.EstimateInflightReservation(ctx, key, InflightEstimateRequest{
				Kind: InflightEstimateDeepSeekTool, Model: tt.tool.Model(), Units: units,
			})
			require.True(t, ok)
			quote := ctx.Value(deepSeekToolQuoteKey{}).(deepSeekToolQuote)
			// 模拟开始后分组价变更；本次仍以原报价结算，也不涉及文本高峰和输出 Token。
			result := &OpenAIForwardResult{Model: tt.tool.Model(), deepSeekToolUsage: &deepSeekToolUsage{quote, units}}
			cost, err := svc.calculateOpenAIRecordUsageCost(ctx, result, key, []string{"deepseek-flash"}, 3, 5, 6, 10, UsageTokens{InputTokens: 7000}, "", nil, false, time.Time{})
			require.NoError(t, err)
			require.InDelta(t, tt.baseUSD, cost.TotalCost, 1e-12)
			require.InDelta(t, tt.baseUSD*0.25, cost.ActualCost, 1e-12)
			require.Equal(t, price, cost.ActualCost)
			require.Equal(t, string(BillingModePerRequest), cost.BillingMode)
		})
	}
}

func TestDeepSeekToolExactFreeOverrideAndDuplicateProtection(t *testing.T) {
	zero, wrong := 0.0, 100.0
	group := &Group{ID: 8, Platform: PlatformDeepseek, RateMultiplier: 0.25, ModelPricing: []ChannelModelPricing{
		{Models: []string{"deepseek-*"}, BillingMode: BillingModePerRequest, PerRequestPrice: &wrong},
		{Models: []string{"DeepSeek-Tools-Fetch"}, BillingMode: BillingModePerRequest, PerRequestPrice: &zero},
	}}
	key := &APIKey{GroupID: &group.ID, Group: group, User: &User{ID: 1}}
	svc := &OpenAIGatewayService{}
	for tool, want := range map[DeepSeekTool]float64{DeepSeekToolSearch: 0.00125, DeepSeekToolFetch: 0} {
		ctx := svc.WithDeepSeekToolPricing(context.Background(), key, tool)
		cost, priced := svc.EstimateInflightReservation(ctx, key, InflightEstimateRequest{Kind: InflightEstimateDeepSeekTool, Model: tool.Model(), Units: 1})
		require.True(t, priced)
		require.Equal(t, want, cost)
	}
	ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, "same-client-id")
	for _, id := range []string{"event-a", "event-b"} {
		event := deepSeekToolBillingIDPrefix + id
		require.Equal(t, event, resolveUsageBillingRequestID(ctx, event))
	}
}

func TestDeepSeekToolInvalidClientAndProviderData(t *testing.T) {
	_, err := DeepSeekToolTTS.ParseRequest("application/json", []byte(`{"text":"a","Text":"b"}`))
	require.Error(t, err)
	_, err = DeepSeekToolTTS.ParseRequest("application/json", []byte(strings.Repeat("x", 65537)))
	var tooLarge *http.MaxBytesError
	require.True(t, errors.As(err, &tooLarge))
	_, err = DeepSeekToolFetch.ParseRequest("application/json", []byte(`{"url":"https://user@example.test/a"}`))
	require.Error(t, err)
	require.Zero(t, deepSeekToolResultUnits(DeepSeekToolSearch, []byte(`{"results":[]}`)))
	require.Zero(t, deepSeekToolResultUnits(DeepSeekToolFetch, []byte(`{"content":"  "}`)))
	require.Zero(t, deepSeekToolResultUnits(DeepSeekToolOCR, []byte(`{"page_count":1.5}`)))
	require.Zero(t, deepSeekToolResultUnits(DeepSeekToolASR, []byte(`{"text":"sample","duration_ms":121000}`)))
}
