//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelCatalogNewModelAndIndependentRates(t *testing.T) {
	ctx := context.Background()
	const name = "acme-next"
	ps := NewPricingService(nil, nil)
	b := NewBillingService(nil, ps)
	resolver := NewModelPricingResolver(nil, b)
	plaza := &ModelPlazaService{pricingService: ps, billingService: b, resolver: resolver}
	prices := CatalogPrices{Input: new(4e-6), Output: new(20e-6), Read: new(0.2e-6), Write: new(5e-6), Write1h: new(8e-6), Fast: new(2.0)}
	require.NoError(t, prices.validate("acme", "chat"))
	require.False(t, b.HasIdentifiedTokenPricing(name))
	ps.publishSitePrices(map[string]siteCatalogPrice{name: {name, "v1", prices.card("acme", "chat")}}, 1)
	require.True(t, b.HasIdentifiedTokenPricing(name))
	require.False(t, b.HasIdentifiedTokenPricing(name+"-plus"))
	require.Nil(t, plaza.lookupOfficialPricing(ctx, name, map[string]*PlazaOfficialPricing{}))
	in := CostInput{Ctx: ctx, Model: name, Resolver: resolver, RateMultiplier: 1, Tokens: UsageTokens{
		InputTokens: 1000000, OutputTokens: 1000000, CacheReadTokens: 1000000,
		CacheCreationTokens: 2000000, CacheCreation5mTokens: 1000000, CacheCreation1hTokens: 1000000,
	}}
	check := func(expected float64) {
		t.Helper()
		actual, err := b.CalculateCostUnified(in)
		require.NoError(t, err)
		require.InDelta(t, expected, actual.ActualCost, 1e-10)
	}
	check(37.2)
	in.ServiceTier = "fast"
	check(74.4)
	in.ServiceTier = ""
	group := &Group{ModelPricing: []ChannelModelPricing{{Models: []string{name}, InputPrice: new(0.0), OutputPrice: new(7e-6)}}}
	in.Group = group
	check(20.2)
	in.Group = nil
	in.Resolved = resolver.resolveConfiguredPricing(&ChannelModelPricing{InputPrice: new(1e-6), CacheWritePrice: new(3e-6)}, name, PricingSourceChannel)
	check(27.2)
	in.Resolved = nil
	// 模拟新版文件替换目录：手动价格仍生效，官方参考与模型规格仍来自目录。
	ps.pricingData = map[string]*LiteLLMModelPricing{name: {InputCostPerToken: 11e-6, OutputCostPerToken: 22e-6, MaxInputTokens: 1000000, SupportsVision: new(true)}}
	check(37.2)
	item := plaza.catalogPrice(name)
	require.Equal(t, "manual", item.Source)
	require.Equal(t, 11e-6, *item.Base.Input)
	require.Equal(t, 4e-6, *item.Prices.Input)
	official := plaza.lookupOfficialPricing(ctx, name, map[string]*PlazaOfficialPricing{})
	require.Equal(t, 11e-6, *official.InputPrice)
	require.Equal(t, int64(1000000), plaza.plazaModelMetadata(name).ContextWindow)
	require.Contains(t, plaza.plazaModelMetadata(name).Capabilities, "vision")
	ps.publishSitePrices(nil, 2)
	check(33)
}

func TestModelCatalogSpecialRates(t *testing.T) {
	ps := NewPricingService(nil, nil)
	b := NewBillingService(nil, ps)
	resolver := NewModelPricingResolver(nil, b)
	rates := CatalogPrices{Input: new(2e-6), Output: new(4e-6), Read: new(0.0), Write: new(2e-6), Write1h: new(3e-6),
		Threshold: 100, LongInput: new(2.0), LongOutput: new(1.5), PriorityInput: new(6e-6), PriorityOutput: new(12e-6), PriorityWrite: new(6e-6)}
	const name = "claude-opus-5-6"
	for _, key := range []string{name, "deepseek-v4-pro"} {
		ps.sitePrices[key] = siteCatalogPrice{key, "v1", rates.card("custom", "chat")}
		in := CostInput{Ctx: context.Background(), Model: key, Resolver: resolver, RateMultiplier: 1, Tokens: UsageTokens{InputTokens: 101, OutputTokens: 2}}
		bd, err := b.CalculateCostUnified(in)
		require.NoError(t, err)
		require.InDelta(t, (101*4+2*6)*1e-6, bd.ActualCost, 1e-12)
		in.ServiceTier = "priority"
		in.Tokens = UsageTokens{InputTokens: 1, OutputTokens: 1, CacheCreationTokens: 2, CacheCreation5mTokens: 1, CacheCreation1hTokens: 1}
		bd, err = b.CalculateCostUnified(in)
		require.NoError(t, err)
		require.InDelta(t, (6+12+6+9)*1e-6, bd.ActualCost, 1e-12)
	}
	const image = "gemini-nano-banana-3"
	ps.sitePrices[image] = siteCatalogPrice{image, "v1", CatalogPrices{Image: new(0.15)}.card("gemini", "image_generation")}
	require.Equal(t, 0.15, b.getImageUnitPrice(image, "1K", nil))
	require.Equal(t, 0.3, b.getImageUnitPrice(image, "4K", nil))
	require.Equal(t, 0.02, b.getImageUnitPrice(image, "1K", &ImagePriceConfig{Price1K: new(0.02)}))
}

func TestModelCatalogGuards(t *testing.T) {
	for _, bad := range []CatalogPrices{
		{}, {Input: new(1e-6)}, {Input: new(0.0), Output: new(0.0)}, {Input: new(-1.0), Output: new(2e-6)},
		{Input: new(1e-6), Output: new(2e-6), Threshold: 123},
		{Input: new(1e-6), Output: new(2e-6), Fast: new(3.0), PriorityInput: new(5e-6)},
		{Image: new(0.0)},
	} {
		require.Error(t, bad.validate("acme", "chat"))
	}
	svc := &ModelPlazaService{}
	req := CatalogPriceChange{Name: "acme-x", Prices: &CatalogPrices{Input: new(1e-6), Output: new(2e-6)}, Provider: "acme", Mode: "chat"}
	require.ErrorContains(t, svc.SaveCatalogPrice(context.Background(), 1, req), "确认")
	req.Confirmed = true
	require.ErrorContains(t, svc.SaveCatalogPrice(context.Background(), 0, req), "确认")
	req.Name = "*"
	require.ErrorContains(t, svc.SaveCatalogPrice(context.Background(), 1, req), "通配符")
}
