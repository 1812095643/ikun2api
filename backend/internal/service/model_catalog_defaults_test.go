//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestModelCatalogRegionalDefaults(t *testing.T) {
	cfg := &config.Config{}
	cfg.Pricing.FallbackFile = "./resources/model-pricing/model_prices_and_context_window.json"
	ps := NewPricingService(cfg, nil)
	var err error
	ps.pricingData, _, err = ps.buildPricingData([]byte(`{"deepseek-v4-pro":{"input_cost_per_token":0.00000066,"output_cost_per_token":0.00000198},"glm-5.4":{"input_cost_per_token":0.0000014,"output_cost_per_token":0.0000044}}`))
	require.NoError(t, err)
	b := NewBillingService(cfg, ps)
	resolver := NewModelPricingResolver(nil, b)
	plaza := &ModelPlazaService{pricingService: ps, billingService: b, resolver: resolver}
	ctx := context.Background()
	peak := time.Date(2026, 12, 23, 9, 0, 0, 0, catalogBeijing)
	off := peak.Add(-time.Second)
	for _, tt := range []struct {
		model                     string
		input, output             int
		inRate, outRate, readRate float64
		at                        time.Time
	}{
		{"deepseek-v4-pro", 400000, 10, 4.5, 13.5, .15, off},
		{"deepseek-v4-pro", 400000, 10, 9, 27, .30, peak},
		{"deepseek-v4-pro", 200, 1, 4.5, 13.5, .15, time.Date(2027, 2, 8, 10, 0, 0, 0, catalogBeijing)},
		{"deepseek-flash", 100, 10, 2, 8, .04, peak.Add(5 * time.Hour)},
		{"qwen3.7-flash", 32000, 1, .2, .8, .04, peak},
		{"qwen3.7-flash", 32001, 1, .6, 2.4, .12, peak},
		{"qwen3.7-flash", 256000, 1, .6, 2.4, .12, off},
		{"qwen3.7-flash", 256001, 1, 1.2, 4.8, .24, peak},
		{"glm-5.4", 300000, 10, 8, 28, 2, peak},
		{"glm-5.1", 31999, 1, 6, 24, 1.3, peak},
		{"glm-5.1", 32000, 1, 8, 28, 2, peak},
		{"glm-4.7", 31999, 199, 2, 8, .4, peak},
		{"glm-4.7", 31999, 200, 3, 14, .6, peak},
		{"glm-4.7", 32000, 200, 4, 16, .8, peak},
		{"MiniMax-M3", 524288, 5, 2.1, 8.4, .42, peak},
		{"MiniMax-M3", 524289, 5, 4.2, 16.8, .84, peak},
		{"MiniMax-M4", 900000, 7, 5, 20, .3, peak},
		{"kimi-k3.1-pro", 900000, 5, 13, 68, 1.3, peak},
		{"gpt-6.3-astra", 272001, 1, 16, 60, .8, peak},
		{"claude-opus-5-6", 300000, 3, 4, 20, .2, peak},
	} {
		t.Run(tt.model, func(t *testing.T) {
			in := CostInput{Ctx: ctx, Resolver: resolver, Model: tt.model, PricingAt: tt.at, RateMultiplier: 1,
				Tokens: UsageTokens{InputTokens: tt.input - 1, CacheReadTokens: 1, OutputTokens: tt.output}}
			cost, err := b.CalculateCostUnified(in)
			require.NoError(t, err)
			require.InDelta(t, tt.inRate*float64(tt.input-1)/1e6, cost.InputCost, 1e-10)
			require.InDelta(t, tt.outRate*float64(tt.output)/1e6, cost.OutputCost, 1e-12)
			require.InDelta(t, tt.readRate/1e6, cost.CacheReadCost, 1e-12)
			require.NotEmpty(t, plaza.plazaModelMetadata(tt.model).DescriptionZH)
		})
	}
	priority, err := b.CalculateCostWithServiceTier("MiniMax-M3", UsageTokens{InputTokens: 600000, OutputTokens: 100, CacheReadTokens: 100}, 1, "priority")
	require.NoError(t, err)
	require.InDelta(t, (600000*6.3+100*25.2+100*1.26)/1e6, priority.TotalCost, 1e-10)
	schedule, err := b.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: "deepseek-v4-pro"})
	require.NoError(t, err)
	require.Len(t, schedule.Tiers, 1)
	require.Equal(t, 4.5e-6, *schedule.Tiers[0].Input)
	require.True(t, schedule.TimePricing.ExcludeChinaHolidays)
	require.Len(t, schedule.TimePricing.Periods, 2)
	require.Equal(t, 2.0, schedule.TimePricing.Periods[0].Multiplier)
	schedule, err = b.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: "qwen3.7-flash"})
	require.NoError(t, err)
	require.Len(t, schedule.Tiers, 3)
	require.InDelta(t, 1.2e-6, *schedule.Tiers[2].Input, 1e-12)
	require.Nil(t, schedule.TimePricing)
	group := &Group{ModelPricing: []ChannelModelPricing{{Models: []string{"deepseek-v4-pro"}, InputPrice: new(3e-6), OutputPrice: new(8e-6)}}}
	schedule, err = b.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: "deepseek-v4-pro", Group: group})
	require.NoError(t, err)
	require.Nil(t, schedule.TimePricing)
	require.Equal(t, 3e-6, *schedule.Tiers[0].Input)
	// 文件和页面价卡的写入时长、峰谷档独立于一次请求，切换模型不能复用上个模型的倍率。
	for _, tt := range []struct {
		name             string
		write5m, write1h float64
	}{
		{"kimi-k3.1-pro", 13, 26}, {"kimi-k3.1-pro-highspeed", 26, 52}, {"kimi-k3.2-flash", 2, 4}, {"qwen4-max", 12.5, 20},
	} {
		cost, err := b.CalculateCostUnified(CostInput{Ctx: ctx, Resolver: resolver, Model: tt.name, PricingAt: peak, RateMultiplier: 1,
			Tokens: UsageTokens{CacheCreationTokens: 300, CacheCreation5mTokens: 200, CacheCreation1hTokens: 100}})
		require.NoError(t, err)
		require.InDelta(t, (200*tt.write5m+100*tt.write1h)/1e6, cost.TotalCost, 1e-12, tt.name)
	}
	disabled := &Group{LongContextPricingEnabled: false}
	flat, err := b.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: "qwen3.7-flash", Group: disabled})
	require.NoError(t, err)
	require.Len(t, flat.Tiers, 1)
	require.Equal(t, .2e-6, *flat.Tiers[0].Input)
	for _, key := range []string{"deepseek-v4-pro", "glm-4.7", "qwen3.7-flash", "glm-5.1"} {
		card := plaza.catalogPrice(key)
		raw, err := json.Marshal(card.Prices)
		require.NoError(t, err)
		var saved CatalogPrices
		require.NoError(t, json.Unmarshal(raw, &saved))
		require.NoError(t, saved.validate(card.Provider, card.Mode))
		require.Equal(t, card.Prices, saved)
	}
}
