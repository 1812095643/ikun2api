//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

// newPlazaService 构造 ListGroups 测试用的 ModelPlazaService（不接计费服务：展示定价原样透传）。
func newPlazaService(channels []Channel, groups []Group, pricing *PricingService) *ModelPlazaService {
	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]Channel, error) { return channels, nil },
	}
	return NewModelPlazaService(nil, repo, &stubGroupRepoForAvailable{activeGroups: groups}, pricing, nil, nil)
}

func plazaPricedChannel(id int64, name string, groupIDs []int64, platform string, models ...string) Channel {
	return Channel{
		ID:       id,
		Name:     name,
		Status:   StatusActive,
		GroupIDs: groupIDs,
		ModelPricing: []ChannelModelPricing{{
			Platform:    platform,
			Models:      models,
			BillingMode: BillingModeToken,
			InputPrice:  testPtrFloat64(3e-6),
			OutputPrice: testPtrFloat64(1.5e-5),
		}},
	}
}

func TestListPlazaGroups_GroupCentricAggregation(t *testing.T) {
	// 两个渠道挂同一分组:模型并入同一 PlazaGroup;无模型的分组不返回。
	channels := []Channel{
		plazaPricedChannel(1, "chA", []int64{10}, "anthropic", "claude-sonnet"),
		plazaPricedChannel(2, "chB", []int64{10}, "anthropic", "claude-opus"),
	}
	groups := []Group{
		{ID: 10, Name: "g-main", Description: "desc", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "g-empty", Platform: "anthropic", RateMultiplier: 0.5},
	}
	svc := newPlazaService(channels, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1, "无模型的分组不应返回")
	require.Equal(t, int64(10), out[0].ID)
	require.Equal(t, "desc", out[0].Description)
	require.Len(t, out[0].Models, 2)
	// 组内模型按名称排序
	require.Equal(t, "claude-opus", out[0].Models[0].Name)
	require.Equal(t, "claude-sonnet", out[0].Models[1].Name)
}

func TestWorkspacePlazaGroups_IncludesLegacyGroupsAndKeepsConfiguredPricing(t *testing.T) {
	groups := []Group{
		{ID: 10, Name: "configured", Platform: PlatformAnthropic, RateMultiplier: 1},
		{ID: 20, Name: "legacy", Description: "account catalog", Platform: PlatformOpenAI, RateMultiplier: 0.5, IsExclusive: true},
	}
	svc := newPlazaService([]Channel{plazaPricedChannel(1, "channel", []int64{10}, PlatformAnthropic, "claude-sonnet")}, groups, nil)
	result, err := svc.ListWorkspaceGroups(context.Background(), func(_ context.Context, group *Group) []string {
		require.Equal(t, int64(20), group.ID, "已有渠道目录不应被账号默认目录覆盖")
		return []string{"model-z", "model-a", "model-a", ""}
	})
	require.NoError(t, err)
	require.Len(t, result, 2)
	require.Equal(t, int64(20), result[0].ID)
	require.True(t, result[0].IsExclusive, "必须保留专属分组标记供权限过滤")
	require.Equal(t, 0.5, result[0].RateMultiplier)
	require.Equal(t, []string{"model-a", "model-z"}, []string{result[0].Models[0].Name, result[0].Models[1].Name})
	require.Equal(t, "claude-sonnet", result[1].Models[0].Name)
	require.InDelta(t, 3e-6, *result[1].Models[0].Pricing.InputPrice, 1e-12)
	public, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, public, 1, "公开广场仍保持原有目录语义")
}

func TestWorkspacePlazaGroups_ChannelModelsRespectEachGroupAllowlist(t *testing.T) {
	groups := []Group{
		{ID: 10, Platform: PlatformAnthropic, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"claude-sonnet-*"}}},
		{ID: 20, Platform: PlatformComposite, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"claude-opus"}}},
		{ID: 30, Platform: PlatformAnthropic, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"unlisted"}}},
	}
	channel := plazaPricedChannel(1, "shared", []int64{10, 20, 30}, PlatformAnthropic, "claude-sonnet-4", "claude-opus")
	svc := newPlazaService([]Channel{channel}, groups, nil)
	result, err := svc.ListWorkspaceGroups(context.Background(), func(context.Context, *Group) []string {
		t.Fatal("渠道目录被白名单过滤后不应补回其他模型")
		return nil
	})
	require.NoError(t, err)
	got := make(map[int64]string)
	for _, group := range result {
		require.Len(t, group.Models, 1)
		got[group.ID] = group.Models[0].Name
	}
	require.Equal(t, map[int64]string{10: "claude-sonnet-4", 20: "claude-opus"}, got)
}

func TestListPlazaGroups_Fable51HasNoImplicitReasoningMultiplier(t *testing.T) {
	ch := plazaPricedChannel(1, "ch", []int64{10}, "anthropic", "claude-fable-5-1")
	svc := newPlazaService([]Channel{ch}, []Group{{ID: 10, Platform: "anthropic"}}, nil)
	groups, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Models, 1)
	require.Empty(t, groups[0].Models[0].Pricing.ReasoningEffortMultipliers)
}

func TestListPlazaGroups_DedupFirstWinsWithPricingUpgrade(t *testing.T) {
	// 同名模型:先见者胜;仅当已存条目无定价而新条目有定价时升级替换。
	unpriced := Channel{
		ID: 1, Name: "alpha", Status: StatusActive, GroupIDs: []int64{10},
		// mapping-only → SupportedModels 产出无定价条目
		ModelMapping: map[string]map[string]string{
			"anthropic": {"claude-sonnet": "claude-sonnet"},
		},
	}
	priced := plazaPricedChannel(2, "beta", []int64{10}, "anthropic", "claude-sonnet")
	groups := []Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}

	// alpha(无价)按名称序先于 beta(有价):先见者无价,应被有价条目升级。
	svc := newPlazaService([]Channel{priced, unpriced}, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 1)
	require.NotNil(t, out[0].Models[0].Pricing, "无价条目应被有价条目升级")
	require.NotNil(t, out[0].Models[0].Pricing.InputPrice)
}

func TestListPlazaGroups_PlatformIsolation(t *testing.T) {
	// 渠道同时有 anthropic/openai 定价,anthropic 分组只应看到 anthropic 模型。
	ch := Channel{
		ID: 1, Name: "multi", Status: StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []ChannelModelPricing{
			{Platform: "anthropic", Models: []string{"claude-sonnet"}, InputPrice: testPtrFloat64(3e-6)},
			{Platform: "openai", Models: []string{"gpt-5"}, InputPrice: testPtrFloat64(2e-6)},
		},
	}
	groups := []Group{
		{ID: 10, Name: "g-claude", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "g-gpt", Platform: "openai", RateMultiplier: 1},
	}
	svc := newPlazaService([]Channel{ch}, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 2)
	byName := map[string][]PlazaModel{}
	for _, g := range out {
		byName[g.Name] = g.Models
	}
	require.Len(t, byName["g-claude"], 1)
	require.Equal(t, "claude-sonnet", byName["g-claude"][0].Name)
	require.Len(t, byName["g-gpt"], 1)
	require.Equal(t, "gpt-5", byName["g-gpt"][0].Name)
}

func TestListPlazaGroups_CompositeIncludesConfiguredConcretePlatforms(t *testing.T) {
	anthropicPrice := 3e-6
	openAIPrice := 2e-6
	ch := Channel{
		ID: 1, Name: "multi", Status: StatusActive, GroupIDs: []int64{10},
		ModelPricing: []ChannelModelPricing{
			{Platform: PlatformAnthropic, Models: []string{"shared-model"}, InputPrice: &anthropicPrice},
			{Platform: PlatformOpenAI, Models: []string{"shared-model"}, InputPrice: &openAIPrice},
			{Platform: "", Models: []string{"empty-platform"}},
			{Platform: PlatformComposite, Models: []string{"nested-composite"}},
			{Platform: "unknown-platform", Models: []string{"unknown-platform"}},
		},
	}
	groups := []Group{{ID: 10, Name: "composite", Platform: PlatformComposite, RateMultiplier: 1}}

	out, err := newPlazaService([]Channel{ch}, groups, nil).ListGroups(context.Background())

	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 2, "only concrete platforms are included and same-named models remain distinct")
	require.Equal(t, PlatformAnthropic, out[0].Models[0].Platform)
	require.Equal(t, PlatformOpenAI, out[0].Models[1].Platform)
	require.InDelta(t, anthropicPrice, *out[0].Models[0].Pricing.InputPrice, 1e-12)
	require.InDelta(t, openAIPrice, *out[0].Models[1].Pricing.InputPrice, 1e-12)
}

func TestListPlazaGroups_CompositeAndOrdinaryGroupsDoNotLeakPlatforms(t *testing.T) {
	ch := Channel{
		ID: 1, Name: "multi", Status: StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []ChannelModelPricing{
			{Platform: PlatformAnthropic, Models: []string{"claude-sonnet"}, InputPrice: testPtrFloat64(3e-6)},
			{Platform: PlatformOpenAI, Models: []string{"gpt-5"}, InputPrice: testPtrFloat64(2e-6)},
		},
	}
	groups := []Group{
		{ID: 10, Name: "anthropic-only", Platform: PlatformAnthropic, RateMultiplier: 1},
		{ID: 20, Name: "composite", Platform: PlatformComposite, RateMultiplier: 1},
	}

	out, err := newPlazaService([]Channel{ch}, groups, nil).ListGroups(context.Background())

	require.NoError(t, err)
	require.Len(t, out, 2)
	byName := map[string]PlazaGroup{}
	for _, group := range out {
		byName[group.Name] = group
	}
	require.Len(t, byName["anthropic-only"].Models, 1)
	require.Equal(t, []PlazaModel{{
		Name: "claude-sonnet", Platform: PlatformAnthropic, Pricing: byName["anthropic-only"].Models[0].Pricing,
	}}, byName["anthropic-only"].Models)
	require.Len(t, byName["composite"].Models, 2)
	require.Equal(t, []string{"claude-sonnet", "gpt-5"}, []string{
		byName["composite"].Models[0].Name,
		byName["composite"].Models[1].Name,
	})
	require.Equal(t, []string{PlatformAnthropic, PlatformOpenAI}, []string{
		byName["composite"].Models[0].Platform,
		byName["composite"].Models[1].Platform,
	})
}

func TestListPlazaGroups_InactiveChannelSkipped(t *testing.T) {
	inactive := plazaPricedChannel(1, "off", []int64{10}, "anthropic", "claude-sonnet")
	inactive.Status = "inactive"
	groups := []Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}
	svc := newPlazaService([]Channel{inactive}, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestListPlazaGroups_SortedByRateMultiplierAsc(t *testing.T) {
	channels := []Channel{
		plazaPricedChannel(1, "ch", []int64{10, 20, 30}, "anthropic", "claude-sonnet"),
	}
	groups := []Group{
		{ID: 10, Name: "b-standard", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "a-standard", Platform: "anthropic", RateMultiplier: 1},
		{ID: 30, Name: "cheap", Platform: "anthropic", RateMultiplier: 0.5},
	}
	svc := newPlazaService(channels, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 3)
	require.Equal(t, "cheap", out[0].Name, "倍率低者在前")
	require.Equal(t, "a-standard", out[1].Name, "同倍率按名称")
	require.Equal(t, "b-standard", out[2].Name)
}

func TestListPlazaGroups_OfficialPricingFill(t *testing.T) {
	pricingSvc := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
		"claude-sonnet": {
			Mode:                                "chat",
			InputCostPerToken:                   3e-6,
			OutputCostPerToken:                  1.5e-5,
			CacheCreationInputTokenCost:         3.75e-6,
			CacheCreationInputTokenCostAbove1hr: 6e-6,
			CacheReadInputTokenCost:             3e-7,
		},
		"token-absent": {Mode: "image_generation", TokenPricingAbsent: true, OutputCostPerImage: 0.04},
	})
	channels := []Channel{
		plazaPricedChannel(1, "ch", []int64{10}, "anthropic", "claude-sonnet", "unknown-model", "token-absent"),
	}
	groups := []Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}
	svc := newPlazaService(channels, groups, pricingSvc)
	// 官方价与计费同源：需要计费服务与解析器（官方参考不查渠道，解析器无需渠道服务）。
	svc.billingService = NewBillingService(&config.Config{}, pricingSvc)
	svc.resolver = NewModelPricingResolver(nil, svc.billingService)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 3)

	byName := map[string]PlazaModel{}
	for _, m := range out[0].Models {
		byName[m.Name] = m
	}
	// 命中:填充完整官方价(含 1h 缓存写入)
	official := byName["claude-sonnet"].OfficialPricing
	require.NotNil(t, official)
	require.InDelta(t, 3e-6, *official.InputPrice, 1e-12)
	require.InDelta(t, 6e-6, *official.CacheWrite1hPrice, 1e-12)
	require.InDelta(t, 3e-7, *official.CacheReadPrice, 1e-12)
	// 未命中:nil(GetModelPricing 的 claude 系列模糊匹配对非 claude 名不生效)
	require.Nil(t, byName["unknown-model"].OfficialPricing)
	// TokenPricingAbsent 条目不作为官方 token 价展示
	require.Nil(t, byName["token-absent"].OfficialPricing)
}

func TestListPlazaGroups_GroupImagePriceOverridesChannelPricing(t *testing.T) {
	// 图片计费模型:档位价按实收口径合成(分组图片价 > 渠道档位价 > 渠道默认按次价),
	// 分组独立倍率字段透传;未配图片价的分组保持渠道定价原样。
	perReq := 0.2
	tier4K := 0.3
	imgPrice := 0.02
	channels := []Channel{{
		ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []ChannelModelPricing{{
			Platform:        "openai",
			Models:          []string{"gpt-image-2"},
			BillingMode:     BillingModeImage,
			PerRequestPrice: &perReq,
			Intervals:       []PricingInterval{{TierLabel: "4K", PerRequestPrice: &tier4K}},
		}},
	}}
	groups := []Group{
		{ID: 10, Name: "g-media", Platform: "openai", RateMultiplier: 1,
			ImagePrice1K: &imgPrice, ImageRateIndependent: true, ImageRateMultiplier: 1,
			VideoRateIndependent: true, VideoRateMultiplier: 0.7},
		{ID: 20, Name: "g-plain", Platform: "openai", RateMultiplier: 0.1},
	}
	svc := newPlazaService(channels, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 2)
	byName := map[string]PlazaGroup{}
	for _, g := range out {
		byName[g.Name] = g
	}

	media := byName["g-media"]
	require.True(t, media.ImageRateIndependent)
	require.True(t, media.VideoRateIndependent)
	require.InDelta(t, 0.7, media.VideoRateMultiplier, 1e-9)
	require.InDelta(t, 1.0, media.ImageRateMultiplier, 1e-9)
	require.Len(t, media.Models, 1)
	p := media.Models[0].Pricing
	require.NotNil(t, p)
	require.Len(t, p.Intervals, 3)
	tierPrices := map[string]float64{}
	for _, iv := range p.Intervals {
		require.NotNil(t, iv.PerRequestPrice)
		tierPrices[iv.TierLabel] = *iv.PerRequestPrice
	}
	require.InDelta(t, 0.02, tierPrices["1K"], 1e-9, "1K 用分组图片价")
	require.InDelta(t, 0.2, tierPrices["2K"], 1e-9, "2K 分组未配,回落渠道默认按次价")
	require.InDelta(t, 0.3, tierPrices["4K"], 1e-9, "4K 分组未配,回落渠道档位价")

	plain := byName["g-plain"]
	require.False(t, plain.ImageRateIndependent)
	require.False(t, plain.VideoRateIndependent)
	require.Len(t, plain.Models, 1)
	pp := plain.Models[0].Pricing
	require.NotNil(t, pp)
	require.Len(t, pp.Intervals, 1, "未配分组图片价:渠道定价原样")
	require.InDelta(t, 0.2, *pp.PerRequestPrice, 1e-9)

	// 合成为克隆,渠道原始定价不被修改
	require.Len(t, channels[0].ModelPricing[0].Intervals, 1)
}

func TestListPlazaGroups_GroupModelImagePricingWinsOverGroupImageTiers(t *testing.T) {
	groupImage1K, groupImage2K, groupImage4K := 0.05, 0.055, 0.06
	model1K, model2K, model4K := 0.05, 0.075, 0.1
	channels := []Channel{{
		ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10},
		ModelPricing: []ChannelModelPricing{{
			Platform:        "openai",
			Models:          []string{"yeahzi-image"},
			BillingMode:     BillingModeImage,
			PerRequestPrice: testPtrFloat64(0.2),
		}},
	}}
	groups := []Group{{
		ID: 10, Name: "g", Platform: "openai", RateMultiplier: 1,
		ImagePrice1K: &groupImage1K, ImagePrice2K: &groupImage2K, ImagePrice4K: &groupImage4K,
		ModelPricing: []ChannelModelPricing{{
			Platform:        "openai",
			Models:          []string{"yeahzi-image"},
			BillingMode:     BillingModeImage,
			PerRequestPrice: testPtrFloat64(0.1),
			Intervals: []PricingInterval{
				{TierLabel: "1K", PerRequestPrice: &model1K},
				{TierLabel: "2K", PerRequestPrice: &model2K},
				{TierLabel: "4K", PerRequestPrice: &model4K},
			},
		}},
	}}

	out, err := newPlazaService(channels, groups, nil).ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 1)
	p := out[0].Models[0].Pricing
	require.Equal(t, BillingModeImage, p.BillingMode)
	require.Len(t, p.Intervals, 3)
	tierPrices := map[string]float64{}
	for _, iv := range p.Intervals {
		require.NotNil(t, iv.PerRequestPrice)
		tierPrices[iv.TierLabel] = *iv.PerRequestPrice
	}
	require.InDelta(t, 0.05, tierPrices["1K"], 1e-9)
	require.InDelta(t, 0.075, tierPrices["2K"], 1e-9)
	require.InDelta(t, 0.1, tierPrices["4K"], 1e-9)
}

func TestListPlazaGroups_GroupModelFlatImagePriceWinsOverGroupImageTiers(t *testing.T) {
	groupPrice := 0.2
	channels := []Channel{{
		ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10},
		ModelPricing: []ChannelModelPricing{{
			Platform: "openai", Models: []string{"gemini-3.1-flash-lite-image"},
			BillingMode: BillingModeImage, PerRequestPrice: testPtrFloat64(0.2),
		}},
	}}
	groups := []Group{{
		ID: 10, Name: "g", Platform: "openai", RateMultiplier: 1,
		ImagePrice1K: &groupPrice,
		ModelPricing: []ChannelModelPricing{{
			Platform: "openai", Models: []string{"gemini-3.1-flash-lite-image"},
			BillingMode: BillingModeImage, PerRequestPrice: testPtrFloat64(0.1),
		}},
	}}

	out, err := newPlazaService(channels, groups, nil).ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	p := out[0].Models[0].Pricing
	require.Equal(t, BillingModeImage, p.BillingMode)
	require.NotNil(t, p.PerRequestPrice)
	require.InDelta(t, 0.1, *p.PerRequestPrice, 1e-9)
	require.Empty(t, p.Intervals, "模型级固定价不应被分组图片档位覆盖")
}

func TestListPlazaGroups_GroupImagePriceIgnoredForNonImageModes(t *testing.T) {
	// token 模式定价不受分组图片价影响。
	imgPrice := 0.02
	channels := []Channel{plazaPricedChannel(1, "ch", []int64{10}, "openai", "gpt-5")}
	groups := []Group{{ID: 10, Name: "g", Platform: "openai", RateMultiplier: 1, ImagePrice1K: &imgPrice}}
	svc := newPlazaService(channels, groups, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	p := out[0].Models[0].Pricing
	require.NotNil(t, p)
	require.Empty(t, p.Intervals)
	require.NotNil(t, p.InputPrice)
	require.Nil(t, p.PerRequestPrice)
}

func TestPlazaImageCountPricingMatchesGatewayBilling(t *testing.T) {
	for _, tc := range []struct {
		name, platform, model string
		channelMode           BillingMode
		groupTokenPricing     bool
		partialPrices         bool
	}{
		{name: "OpenAI渠道token价", platform: PlatformOpenAI, model: "gpt-image-2", channelMode: BillingModeToken},
		{name: "复合分组token价", platform: PlatformComposite, model: "gpt-image-1.5", channelMode: BillingModeToken, groupTokenPricing: true},
		{name: "缺失分辨率回落默认且保留免费档", platform: PlatformOpenAI, model: "gpt-image-2", channelMode: BillingModeToken, partialPrices: true},
		{name: "渠道图片价回落", platform: PlatformOpenAI, model: "gpt-image-2", channelMode: BillingModeImage, partialPrices: true},
		{name: "目录声明的生图模型", platform: PlatformOpenAI, model: "custom-drawing-model", channelMode: BillingModeToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			channel := plazaPricedChannel(1, "image", []int64{10}, PlatformOpenAI, tc.model)
			channel.ModelPricing[0].BillingMode = tc.channelMode
			channel.ModelPricing[0].PerRequestPrice = testPtrFloat64(0.2)
			group := Group{
				ID: 10, Name: "image", Platform: tc.platform, RateMultiplier: 0.8,
				ImageCountBilling: true, ImageRateIndependent: true, ImageRateMultiplier: 0.25,
				ImagePrice1K: testPtrFloat64(0.4), ImagePrice2K: testPtrFloat64(0.5), ImagePrice4K: testPtrFloat64(0.8),
			}
			if tc.groupTokenPricing {
				group.ModelPricing = []ChannelModelPricing{channel.ModelPricing[0]}
			}
			if tc.partialPrices {
				group.ImagePrice1K = testPtrFloat64(0)
				group.ImagePrice2K = nil
			}
			catalog := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
				tc.model: {Mode: "image_generation", InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, OutputCostPerImage: 0.12},
			})
			svc := newPlazaServiceWithBilling([]Channel{channel}, []Group{group}, map[int64]string{10: tc.platform}, catalog)
			out, err := svc.ListGroups(context.Background())
			require.NoError(t, err)
			require.Len(t, out, 1)
			pricing := out[0].Models[0].Pricing
			require.Equal(t, BillingModeImage, pricing.BillingMode)
			require.Nil(t, pricing.InputPrice, "按张价格不能再混入每token单价")
			require.Nil(t, pricing.PerRequestPrice, "卡片最低价只能取生效的分辨率档位")
			require.Len(t, pricing.Intervals, 3)
			gateway := &GatewayService{billingService: svc.billingService, resolver: svc.resolver}
			apiKey := &APIKey{GroupID: &group.ID, Group: &group}
			for _, tier := range pricing.Intervals {
				cost := gateway.calculateRecordUsageCost(context.Background(), &ForwardResult{
					Model: tc.model, ImageCount: 1, ImageSize: tier.TierLabel, ImageEndpoint: true,
				}, apiKey, tc.model, group.RateMultiplier, resolveImageRateMultiplier(apiKey, group.RateMultiplier), time.Time{})
				require.InDelta(t, cost.TotalCost, *tier.PerRequestPrice, 1e-12, tier.TierLabel)
				require.InDelta(t, cost.ActualCost, *tier.PerRequestPrice*out[0].ImageRateMultiplier, 1e-12, tier.TierLabel)
			}
			if tc.partialPrices {
				require.Equal(t, 0.0, *pricing.Intervals[0].PerRequestPrice)
				expected := 0.18
				if tc.channelMode == BillingModeImage {
					expected = 0.2
				}
				require.InDelta(t, expected, *pricing.Intervals[1].PerRequestPrice, 1e-12)
			}
			require.Equal(t, tc.channelMode, channel.ModelPricing[0].BillingMode, "不能修改共享渠道配置")
		})
	}
}

func TestPlazaImageCountSwitchPreservesConfiguredTokenModels(t *testing.T) {
	for _, tc := range []struct {
		model   string
		enabled bool
	}{
		{model: "gpt-image-2", enabled: false},
		{model: "gpt-5", enabled: true},
	} {
		t.Run(tc.model, func(t *testing.T) {
			group := Group{ID: 10, Platform: PlatformOpenAI, ImageCountBilling: tc.enabled, ImagePrice1K: testPtrFloat64(0.5)}
			svc := newPlazaServiceWithBilling([]Channel{plazaPricedChannel(1, "ch", []int64{10}, PlatformOpenAI, tc.model)},
				[]Group{group}, map[int64]string{10: PlatformOpenAI}, nil)
			out, err := svc.ListGroups(context.Background())
			require.NoError(t, err)
			pricing := out[0].Models[0].Pricing
			require.Equal(t, BillingModeToken, pricing.BillingMode)
			require.NotNil(t, pricing.InputPrice)
			require.Nil(t, pricing.PerRequestPrice)
		})
	}
}

func TestWorkspacePlazaImagePricingWithoutChannel(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		group := Group{ID: 10, Platform: PlatformOpenAI, ImageCountBilling: enabled, ImagePrice1K: testPtrFloat64(0.3)}
		svc := newPlazaServiceWithBilling(nil, []Group{group}, nil, nil)
		out, err := svc.ListWorkspaceGroups(context.Background(), func(context.Context, *Group) []string { return []string{"gpt-image-2"} })
		require.NoError(t, err)
		require.Equal(t, BillingModeImage, out[0].Models[0].Pricing.BillingMode)
		require.Len(t, out[0].Models[0].Pricing.Intervals, 3)
		require.InDelta(t, 0.3, *out[0].Models[0].Pricing.Intervals[0].PerRequestPrice, 1e-12)
	}
}

func TestListPlazaGroups_Image8KTierShownOnlyWhenExplicitlyPriced(t *testing.T) {
	p1K, p2K, p4K, p8K := 0.03, 0.05, 0.11, 0.34
	ch8K := 0.35

	t.Run("hides 8K when neither group nor channel configures 8K", func(t *testing.T) {
		channels := []Channel{{
			ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10},
			ModelPricing: []ChannelModelPricing{{
				Platform:        PlatformGemini,
				Models:          []string{"gemini-3-pro-image"},
				BillingMode:     BillingModeImage,
				PerRequestPrice: testPtrFloat64(0.134),
			}},
		}}
		groups := []Group{{
			ID: 10, Name: "g", Platform: PlatformGemini, RateMultiplier: 1,
			ImagePrice1K: &p1K, ImagePrice2K: &p2K, ImagePrice4K: &p4K,
		}}

		out, err := newPlazaService(channels, groups, nil).ListGroups(context.Background())
		require.NoError(t, err)
		require.Len(t, out, 1)
		p := out[0].Models[0].Pricing
		require.Len(t, p.Intervals, 3)
		labels := []string{p.Intervals[0].TierLabel, p.Intervals[1].TierLabel, p.Intervals[2].TierLabel}
		require.Equal(t, []string{"1K", "2K", "4K"}, labels)
	})

	t.Run("shows 8K when group configures ImagePrice8K", func(t *testing.T) {
		channels := []Channel{{
			ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10},
			ModelPricing: []ChannelModelPricing{{
				Platform:        PlatformGemini,
				Models:          []string{"gemini-nano-banana-3"},
				BillingMode:     BillingModeImage,
				PerRequestPrice: testPtrFloat64(0.05),
			}},
		}}
		groups := []Group{{
			ID: 10, Name: "g", Platform: PlatformGemini, RateMultiplier: 1,
			ImagePrice1K: &p1K, ImagePrice2K: &p2K, ImagePrice4K: &p4K, ImagePrice8K: &p8K,
		}}

		out, err := newPlazaService(channels, groups, nil).ListGroups(context.Background())
		require.NoError(t, err)
		p := out[0].Models[0].Pricing
		require.Len(t, p.Intervals, 4)
		require.Equal(t, "8K", p.Intervals[3].TierLabel)
		require.InDelta(t, 0.34, *p.Intervals[3].PerRequestPrice, 1e-9)
	})

	t.Run("shows channel 8K when channel interval configures 8K and group overrides it when set", func(t *testing.T) {
		channels := []Channel{{
			ID: 1, Name: "img-ch", Status: StatusActive, GroupIDs: []int64{10, 11},
			ModelPricing: []ChannelModelPricing{{
				Platform:        PlatformGemini,
				Models:          []string{"gemini-nano-banana-3"},
				BillingMode:     BillingModeImage,
				PerRequestPrice: testPtrFloat64(0.05),
				Intervals: []PricingInterval{
					{TierLabel: "8K", PerRequestPrice: &ch8K},
				},
			}},
		}}
		groups := []Group{
			{ID: 10, Name: "g-channel-8k", Platform: PlatformGemini, RateMultiplier: 1, ImagePrice1K: &p1K},
			{ID: 11, Name: "g-group-8k", Platform: PlatformGemini, RateMultiplier: 1, ImagePrice1K: &p1K, ImagePrice8K: &p8K},
		}

		out, err := newPlazaService(channels, groups, nil).ListGroups(context.Background())
		require.NoError(t, err)
		require.Len(t, out, 2)
		byName := map[string]*ChannelModelPricing{}
		for _, g := range out {
			byName[g.Name] = g.Models[0].Pricing
		}
		require.Len(t, byName["g-channel-8k"].Intervals, 4)
		require.Equal(t, "8K", byName["g-channel-8k"].Intervals[3].TierLabel)
		require.InDelta(t, 0.35, *byName["g-channel-8k"].Intervals[3].PerRequestPrice, 1e-9)

		require.Len(t, byName["g-group-8k"].Intervals, 4)
		require.Equal(t, "8K", byName["g-group-8k"].Intervals[3].TierLabel)
		require.InDelta(t, 0.34, *byName["g-group-8k"].Intervals[3].PerRequestPrice, 1e-9)
	})
}

func TestListPlazaGroups_RepoErrorsPropagate(t *testing.T) {
	sentinel := errors.New("boom")
	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]Channel, error) { return nil, sentinel },
	}
	svc := NewModelPlazaService(nil, repo, &stubGroupRepoForAvailable{}, nil, nil, nil)
	out, err := svc.ListGroups(context.Background())
	require.Nil(t, out)
	require.ErrorIs(t, err, sentinel)

	svc2 := NewModelPlazaService(
		nil,
		&mockChannelRepository{listAllFn: func(ctx context.Context) ([]Channel, error) { return nil, nil }},
		&stubGroupRepoForAvailable{listActiveErr: sentinel},
		nil, nil, nil,
	)
	out2, err2 := svc2.ListGroups(context.Background())
	require.Nil(t, out2)
	require.ErrorIs(t, err2, sentinel)
}

// newPlazaServiceWithBilling 构造接入计费服务与解析器的广场服务：解析器的渠道服务与广场共用同一份渠道数据。
func newPlazaServiceWithBilling(channels []Channel, groups []Group, groupPlatforms map[int64]string, catalog *PricingService) *ModelPlazaService {
	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]Channel, error) { return channels, nil },
		getGroupPlatformsFn: func(ctx context.Context, _ []int64) (map[int64]string, error) {
			return groupPlatforms, nil
		},
	}
	cs := NewChannelService(repo, nil, nil, nil, nil)
	bs := NewBillingService(&config.Config{}, catalog)
	return NewModelPlazaService(nil, repo, &stubGroupRepoForAvailable{activeGroups: groups}, catalog, bs, NewModelPricingResolver(cs, bs))
}

func plazaModelsByName(models []PlazaModel) map[string]PlazaModel {
	out := make(map[string]PlazaModel, len(models))
	for _, m := range models {
		out[m.Name] = m
	}
	return out
}

func TestListGroups_TokenLadderFollowsGroupToggle(t *testing.T) {
	// 同一渠道挂开启/关闭阶梯的两个分组：实付档位随分组开关，官方阶梯不受影响。
	channels := []Channel{{
		ID: 1, Name: "ch", Status: StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{"gpt-5.4"}, BillingMode: BillingModeToken}},
	}}
	groups := []Group{
		{ID: 10, Name: "on", Platform: PlatformOpenAI, RateMultiplier: 1, LongContextPricingEnabled: true},
		{ID: 20, Name: "off", Platform: PlatformOpenAI, RateMultiplier: 2, LongContextPricingEnabled: false},
	}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformOpenAI, 20: PlatformOpenAI},
		newStubPricingServiceFromJSON(t, openAILadderCatalogJSON))
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 2)

	on, off := out[0], out[1]
	require.True(t, on.LongContextPricingEnabled)
	require.False(t, off.LongContextPricingEnabled)

	onModel := on.Models[0]
	require.Equal(t, ContextPricingBasisWholeRequest, onModel.LongContextBasis)
	require.Len(t, onModel.Pricing.Intervals, 2)
	require.Equal(t, "≤272K", onModel.Pricing.Intervals[0].TierLabel)
	require.Equal(t, ">272K", onModel.Pricing.Intervals[1].TierLabel)
	require.InDelta(t, 2.5e-6, *onModel.Pricing.InputPrice, 1e-15)
	require.InDelta(t, 5e-6, *onModel.Pricing.Intervals[1].InputPrice, 1e-15)
	require.InDelta(t, 22.5e-6, *onModel.Pricing.Intervals[1].OutputPrice, 1e-15)
	require.InDelta(t, 5e-6, *onModel.Pricing.Intervals[1].CacheWritePrice, 1e-15)
	require.InDelta(t, 0.5e-6, *onModel.Pricing.Intervals[1].CacheReadPrice, 1e-15)

	offModel := off.Models[0]
	require.Empty(t, offModel.LongContextBasis)
	require.Empty(t, offModel.Pricing.Intervals)
	require.InDelta(t, 2.5e-6, *offModel.Pricing.InputPrice, 1e-15)

	for _, m := range []PlazaModel{onModel, offModel} {
		require.NotNil(t, m.OfficialPricing)
		require.Len(t, m.OfficialPricing.Intervals, 2, "官方阶梯不受分组开关影响")
		require.InDelta(t, 5e-6, *m.OfficialPricing.Intervals[1].InputPrice, 1e-15)
		require.InDelta(t, 2.5e-6, *m.OfficialPricing.InputPrice, 1e-15)
	}
}

func TestListGroups_GeminiCatalogLadderShownWholeRequest(t *testing.T) {
	channels := []Channel{{
		ID: 1, Name: "ch", Status: StatusActive, GroupIDs: []int64{10},
		ModelMapping: map[string]map[string]string{PlatformGemini: {"gemini-2.5-pro": "gemini-2.5-pro"}},
	}}
	groups := []Group{{ID: 10, Name: "g", Platform: PlatformGemini, RateMultiplier: 1, LongContextPricingEnabled: true}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformGemini},
		newStubPricingServiceFromJSON(t, geminiLadderCatalogJSON))
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, out, 1)
	m := out[0].Models[0]
	require.Equal(t, ContextPricingBasisWholeRequest, m.LongContextBasis)
	require.Len(t, m.Pricing.Intervals, 2)
	require.Equal(t, "≤200K", m.Pricing.Intervals[0].TierLabel)
	require.Equal(t, ">200K", m.Pricing.Intervals[1].TierLabel)
	require.InDelta(t, 2.5e-6, *m.Pricing.Intervals[1].InputPrice, 1e-15)
	require.InDelta(t, 15e-6, *m.Pricing.Intervals[1].OutputPrice, 1e-15)
	// 官方参考价与实付同源：都来自目录数据的阶梯字段
	require.NotNil(t, m.OfficialPricing)
	require.Len(t, m.OfficialPricing.Intervals, 2)
}

func TestListGroups_GroupTokenCardOverridesChannelPricing(t *testing.T) {
	channels := []Channel{plazaPricedChannel(1, "ch", []int64{10}, PlatformAnthropic, "claude-sonnet-4")}
	groups := []Group{{
		ID: 10, Name: "g", Platform: PlatformAnthropic, RateMultiplier: 1, LongContextPricingEnabled: true,
		ModelPricing: []ChannelModelPricing{{Models: []string{"claude-sonnet-*"}, BillingMode: BillingModeToken, InputPrice: testPtrFloat64(1e-6)}},
	}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformAnthropic}, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	m := out[0].Models[0]
	require.InDelta(t, 1e-6, *m.Pricing.InputPrice, 1e-15, "分组价卡优先于渠道平价")
	require.InDelta(t, 15e-6, *m.Pricing.OutputPrice, 1e-15, "卡未配置的项回落目录价")
	require.Empty(t, m.Pricing.Intervals)
}

func TestListGroups_ImageModelKeepsTierSynthesisWithBilling(t *testing.T) {
	channels := []Channel{{
		ID: 1, Name: "ch", Status: StatusActive, GroupIDs: []int64{10},
		ModelPricing: []ChannelModelPricing{{
			Platform: PlatformOpenAI, Models: []string{"gpt-image-2"}, BillingMode: BillingModeImage,
			PerRequestPrice: testPtrFloat64(0.04),
		}},
	}}
	groups := []Group{{
		ID: 10, Name: "g", Platform: PlatformOpenAI, RateMultiplier: 1, LongContextPricingEnabled: true,
		ImagePrice1K: testPtrFloat64(0.02),
	}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformOpenAI}, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	m := out[0].Models[0]
	require.Equal(t, BillingModeImage, m.Pricing.BillingMode)
	require.Empty(t, m.LongContextBasis)
	require.Len(t, m.Pricing.Intervals, 3)
	require.InDelta(t, 0.02, *m.Pricing.Intervals[0].PerRequestPrice, 1e-12)
	require.InDelta(t, 0.04, *m.Pricing.Intervals[1].PerRequestPrice, 1e-12)
}

func TestListGroups_CatalogMissingStillShowsChannelFlatPricing(t *testing.T) {
	// 目录查不到的模型：计费按渠道平价（未配置项 $0），广场单档展示渠道平价，官方价为空。
	channels := []Channel{plazaPricedChannel(1, "ch", []int64{10}, PlatformAnthropic, "unknown-model-xyz")}
	groups := []Group{{ID: 10, Name: "g", Platform: PlatformAnthropic, RateMultiplier: 1, LongContextPricingEnabled: true}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformAnthropic}, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	m := out[0].Models[0]
	require.NotNil(t, m.Pricing)
	require.InDelta(t, 3e-6, *m.Pricing.InputPrice, 1e-15)
	require.Empty(t, m.Pricing.Intervals)
	require.Nil(t, m.Pricing.CacheWritePrice, "目录无价且渠道未配置 → 无价")
	require.Nil(t, m.OfficialPricing)
}

func TestListGroups_TimePricingPassthrough(t *testing.T) {
	channels := []Channel{{
		ID: 1, Name: "ch", Status: StatusActive, GroupIDs: []int64{10},
		ModelPricing: []ChannelModelPricing{{
			Platform: PlatformDeepseek, Models: []string{"deepseek-chat"}, BillingMode: BillingModeToken,
			InputPrice: testPtrFloat64(0.28e-6), OutputPrice: testPtrFloat64(0.42e-6),
			TimePricing: &ChannelTimePricing{Timezone: "Asia/Shanghai", Periods: []ChannelTimePricingPeriod{
				{StartTime: "00:30", EndTime: "08:30", Multiplier: 0.5},
			}},
		}},
	}}
	groups := []Group{{ID: 10, Name: "cn", Platform: PlatformDeepseek, RateMultiplier: 1, LongContextPricingEnabled: true}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{10: PlatformDeepseek}, nil)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	m := out[0].Models[0]
	require.NotNil(t, m.TimePricing)
	require.Equal(t, "Asia/Shanghai", m.TimePricing.Timezone)
	require.Len(t, m.TimePricing.Periods, 1)
	require.InDelta(t, 0.5, m.TimePricing.Periods[0].Multiplier, 1e-12)
	// 展示单价为标准时段价
	require.InDelta(t, 0.28e-6, *m.Pricing.InputPrice, 1e-15)
}

func TestPlazaOriginalPricingIgnoresChannelAndGroupOverrides(t *testing.T) {
	// Synthetic catalog values make the display/charge separation explicit.
	catalog := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
		"gpt-5.4": {Mode: "chat", InputCostPerToken: 4e-6, OutputCostPerToken: 20e-6,
			CacheReadInputTokenCost: 0.4e-6, CacheCreationInputTokenCost: 5e-6, CacheCreationInputTokenCostAbove1hr: 8e-6},
		"claude-sonnet-4": {Mode: "chat", InputCostPerToken: 4e-6, OutputCostPerToken: 20e-6,
			CacheReadInputTokenCost: 0.4e-6, CacheCreationInputTokenCost: 5e-6, CacheCreationInputTokenCostAbove1hr: 8e-6},
	})
	for _, tc := range []struct{ model, platform string }{
		{"gpt-5.4", PlatformOpenAI},
		{"claude-sonnet-4", PlatformAnthropic},
	} {
		t.Run(tc.model, func(t *testing.T) {
			channel := plazaPricedChannel(1, "channel", []int64{10}, tc.platform, tc.model)
			channel.ModelPricing[0].InputPrice = testPtrFloat64(5e-6)
			channel.ModelPricing[0].OutputPrice = testPtrFloat64(20e-6)
			channel.ModelPricing[0].CacheReadPrice = testPtrFloat64(1e-6)
			channel.ModelPricing[0].CacheWritePrice = testPtrFloat64(6e-6)
			channel.ModelPricing[0].CacheWrite1hPrice = testPtrFloat64(12e-6)
			group := Group{ID: 10, Platform: tc.platform, RateMultiplier: 0.1,
				ModelPricing: []ChannelModelPricing{{Models: []string{tc.model}, BillingMode: BillingModeToken,
					InputPrice: testPtrFloat64(7e-6), OutputPrice: testPtrFloat64(21e-6)}}}
			svc := newPlazaServiceWithBilling([]Channel{channel}, []Group{group}, map[int64]string{10: tc.platform}, catalog)
			result, err := svc.ListGroups(context.Background())
			require.NoError(t, err)
			require.Len(t, result, 1)
			model := result[0].Models[0]
			require.NotNil(t, model.OfficialPricing)
			require.InDelta(t, 4e-6, *model.OfficialPricing.InputPrice, 1e-15)
			require.InDelta(t, 20e-6, *model.OfficialPricing.OutputPrice, 1e-15)
			require.InDelta(t, 0.4e-6, *model.OfficialPricing.CacheReadPrice, 1e-15)
			require.InDelta(t, 5e-6, *model.OfficialPricing.CacheWritePrice, 1e-15)
			require.InDelta(t, 8e-6, *model.OfficialPricing.CacheWrite1hPrice, 1e-15)
			require.InDelta(t, 7e-6, *model.Pricing.InputPrice, 1e-15, "实付明细仍遵循分组价卡")
			require.InDelta(t, 21e-6, *model.Pricing.OutputPrice, 1e-15)
			require.InDelta(t, 5e-6, *channel.ModelPricing[0].InputPrice, 1e-15, "渠道缓存不可被展示改写")
		})
	}
}

func TestPlazaUnknownFamiliesDoNotAdvertiseGuessedOriginalPricing(t *testing.T) {
	for _, tc := range []struct{ model, platform string }{
		{"claude-unlisted-private-model", PlatformAnthropic},
		{"gpt-99-unlisted", PlatformOpenAI},
	} {
		t.Run(tc.model, func(t *testing.T) {
			channel := plazaPricedChannel(1, "channel", []int64{10}, tc.platform, tc.model)
			svc := newPlazaServiceWithBilling([]Channel{channel}, []Group{{ID: 10, Platform: tc.platform}}, map[int64]string{10: tc.platform}, nil)
			result, err := svc.ListGroups(context.Background())
			require.NoError(t, err)
			model := result[0].Models[0]
			require.Nil(t, model.OfficialPricing, "按系列猜出的计费兜底不是已知原价")
			require.InDelta(t, 3e-6, *model.Pricing.InputPrice, 1e-15)
		})
	}
}

func TestWorkspacePlazaOriginalPricingUsesIdentifiedCatalogAliases(t *testing.T) {
	catalog := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
		"gpt-5.4": {Mode: "chat", InputCostPerToken: 4e-6, OutputCostPerToken: 20e-6},
	})
	group := Group{ID: 10, Platform: PlatformOpenAI, RateMultiplier: 0.1,
		ModelPricing: []ChannelModelPricing{{Models: []string{"models/gpt-5.4"}, BillingMode: BillingModeToken,
			InputPrice: testPtrFloat64(5e-6), OutputPrice: testPtrFloat64(20e-6)}}}
	svc := newPlazaServiceWithBilling(nil, []Group{group}, nil, catalog)
	result, err := svc.ListWorkspaceGroups(context.Background(), func(context.Context, *Group) []string {
		return []string{"models/gpt-5.4"}
	})
	require.NoError(t, err)
	require.Len(t, result, 1)
	model := result[0].Models[0]
	require.InDelta(t, 4e-6, *model.OfficialPricing.InputPrice, 1e-15)
	require.InDelta(t, 5e-6, *model.Pricing.InputPrice, 1e-15)
}

func TestListPlazaGroups_VideoPricesMatchBillingPerSecond(t *testing.T) {
	for _, tc := range []struct {
		name  string
		group Group
	}{
		{"flat group overrides", Group{VideoPrice480P: testPtrFloat64(0.1), VideoPrice720P: testPtrFloat64(0.2)}},
		{"model overrides and free resolution", Group{
			VideoPrice480P: testPtrFloat64(0.8), VideoPrice720P: testPtrFloat64(0.9),
			VideoModelPrices: map[string]map[string]float64{"muse-video": {"480p": 0.04, "720p": 0}},
		}},
		{"group model card wins", Group{
			VideoPrice480P: testPtrFloat64(9), VideoPrice720P: testPtrFloat64(9),
			ModelPricing: []ChannelModelPricing{{
				Models: []string{"muse-video"}, BillingMode: BillingModeVideo, PerRequestPrice: testPtrFloat64(0.1),
			}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := tc.group
			group.ID = 27
			group.Platform = PlatformGrok
			group.RateMultiplier = 7
			group.VideoRateIndependent = true
			group.VideoRateMultiplier = 0.5
			channels := []Channel{{
				ID: 1, Name: "video", Status: StatusActive, GroupIDs: []int64{group.ID},
				ModelPricing: []ChannelModelPricing{{
					Platform: PlatformGrok, Models: []string{"muse-video"}, BillingMode: BillingModeVideo,
					PerRequestPrice: testPtrFloat64(0.3),
					Intervals:       []PricingInterval{{TierLabel: "1080p", PerRequestPrice: testPtrFloat64(0.6)}},
				}},
			}}
			original := channels[0].ModelPricing[0].Clone()
			svc := newPlazaServiceWithBilling(channels, []Group{group}, map[int64]string{group.ID: PlatformGrok}, nil)
			result, err := svc.ListGroups(context.Background())
			require.NoError(t, err)
			require.Len(t, result, 1)
			pricing := result[0].Models[0].Pricing
			require.NotNil(t, pricing)
			require.Equal(t, BillingModeVideo, pricing.BillingMode)
			require.Equal(t, original, channels[0].ModelPricing[0], "display must not mutate channel prices")
			require.Equal(t, 0.5, result[0].VideoRateMultiplier)

			gateway := &OpenAIGatewayService{billingService: svc.billingService, resolver: svc.resolver}
			key := &APIKey{GroupID: &group.ID, Group: &group}
			for _, resolution := range []string{"480p", "720p", "1080p"} {
				shown := pricing.PerRequestPrice
				for _, tier := range pricing.Intervals {
					if tier.TierLabel == resolution {
						shown = tier.PerRequestPrice
					}
				}
				require.NotNil(t, shown)
				cost := gateway.calculateOpenAIVideoCost(context.Background(), "muse-video", key, &OpenAIForwardResult{
					VideoCount: 1, VideoDurationSeconds: 8, VideoResolution: resolution,
				}, 0.5)
				require.InDelta(t, *shown*8*0.5, cost.ActualCost, 1e-12, resolution)
			}
		})
	}
}

func TestListPlazaGroups_VideoGroupPricesDoNotChangePerRequestModels(t *testing.T) {
	channels := []Channel{{
		ID: 1, Name: "search", Status: StatusActive, GroupIDs: []int64{27},
		ModelPricing: []ChannelModelPricing{{
			Platform: PlatformGrok, Models: []string{"search-tool"},
			BillingMode: BillingModePerRequest, PerRequestPrice: testPtrFloat64(0.01),
		}},
	}}
	groups := []Group{{ID: 27, Platform: PlatformGrok, VideoPrice480P: testPtrFloat64(0.1)}}
	svc := newPlazaServiceWithBilling(channels, groups, map[int64]string{27: PlatformGrok}, nil)
	result, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	pricing := result[0].Models[0].Pricing
	require.Equal(t, BillingModePerRequest, pricing.BillingMode)
	require.InDelta(t, 0.01, *pricing.PerRequestPrice, 1e-12)
	require.Empty(t, pricing.Intervals)
}

// 广场展示的质量价应与同一模型、分辨率走实际计费时相同。
func TestPlazaOpenAIImageQualityPricesMatchBilling(t *testing.T) {
	const modelName = "gpt-image-2.6-sunburst"
	channel := plazaPricedChannel(1, "image", []int64{10}, PlatformOpenAI, modelName)
	channel.ModelPricing[0].BillingMode = BillingModeImage
	channel.ModelPricing[0].PerRequestPrice = testPtrFloat64(0.15)
	channel.ModelPricing[0].ReasoningEffortMultipliers = map[string]float64{"low": 0.75, "medium": 1, "high": 2, "max": 2}
	for _, tc := range []struct {
		name            string
		groupPrice      bool
		resolutionPrice *float64
		wantRows        int
	}{
		{name: "仅质量档", wantRows: 5},
		{name: "显式固定价优先于渠道", resolutionPrice: testPtrFloat64(0), wantRows: 11},
		{name: "分组模型价优先", groupPrice: true, resolutionPrice: testPtrFloat64(0.2), wantRows: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := Group{ID: 10, Platform: PlatformOpenAI, RateMultiplier: 4, ImageCountBilling: true,
				ImageRateIndependent: true, ImageRateMultiplier: 0.25, ImagePrice1K: tc.resolutionPrice}
			if tc.groupPrice {
				override := channel.ModelPricing[0].Clone()
				override.PerRequestPrice = testPtrFloat64(0.20)
				group.ModelPricing = []ChannelModelPricing{override}
			}
			svc := newPlazaServiceWithBilling([]Channel{channel}, []Group{group}, map[int64]string{10: PlatformOpenAI}, nil)
			ctx := context.Background()
			out, err := svc.ListGroups(ctx)
			require.NoError(t, err)
			prices := out[0].Models[0].ImagePriceTiers
			require.Len(t, prices, tc.wantRows)
			if tc.wantRows == 5 {
				require.Empty(t, prices[0].Resolution)
				require.Equal(t, "low", prices[0].Quality)
				require.Equal(t, "default", prices[len(prices)-1].Quality)
			} else {
				require.Equal(t, PlazaImagePriceTier{Resolution: "1K", UnitPrice: 0}, prices[0])
			}
			gateway := &OpenAIGatewayService{billingService: svc.billingService, resolver: svc.resolver}
			apiKey := &APIKey{GroupID: &group.ID, Group: &group}
			for _, row := range prices {
				result := &OpenAIForwardResult{ImageEndpoint: true, ImageCount: 1, ImageSize: row.Resolution, imageBillingQuality: row.Quality}
				cost := gateway.calculateOpenAIImageCost(ctx, modelName, apiKey, result, group.ImageRateMultiplier)
				require.InDelta(t, row.UnitPrice*group.ImageRateMultiplier, cost.ActualCost, 1e-12, row)
			}
			group.ImageCountBilling = false
			withoutGate := newPlazaServiceWithBilling([]Channel{channel}, []Group{group}, map[int64]string{10: PlatformOpenAI}, nil)
			out, err = withoutGate.ListGroups(ctx)
			require.NoError(t, err)
			require.Empty(t, out[0].Models[0].ImagePriceTiers)
		})
	}
}

// 官 Key 的按 Token 图片费用按图片和文本分别报价，图片缓存读取沿用计费目录。
func TestPlazaOpenAIImageTokenPrices(t *testing.T) {
	const name = "gpt-image-2.6-flare"
	channel := plazaPricedChannel(1, "token-image", []int64{10}, PlatformOpenAI, name)
	channel.ModelPricing[0].BillingMode = BillingModeToken
	channel.ModelPricing[0].InputPrice = testPtrFloat64(5e-6)
	channel.ModelPricing[0].OutputPrice = testPtrFloat64(0)
	channel.ModelPricing[0].CacheReadPrice = testPtrFloat64(1.25e-6)
	channel.ModelPricing[0].ImageInputPrice = testPtrFloat64(8e-6)
	channel.ModelPricing[0].ImageOutputPrice = testPtrFloat64(30e-6)
	group := Group{ID: 10, Platform: PlatformOpenAI, RateMultiplier: 5}
	catalog := newStubPricingServiceFromMap(map[string]*LiteLLMModelPricing{
		name: {Mode: "image_generation", InputCostPerToken: 5e-6, InputCostPerImageToken: 8e-6, OutputCostPerImageToken: 30e-6,
			CacheReadInputTokenCost: 1.25e-6, CacheReadInputImageTokenCost: 2e-6},
	})
	svc := newPlazaServiceWithBilling([]Channel{channel}, []Group{group}, map[int64]string{10: PlatformOpenAI}, catalog)
	out, err := svc.ListGroups(context.Background())
	require.NoError(t, err)
	model := out[0].Models[0]
	require.Equal(t, BillingModeToken, model.Pricing.BillingMode)
	require.Empty(t, model.ImagePriceTiers)
	require.NotNil(t, model.ImageTokenPricing)
	require.InDelta(t, 8e-6, *model.ImageTokenPricing.InputPrice, 1e-12)
	require.InDelta(t, 30e-6, *model.ImageTokenPricing.OutputPrice, 1e-12)
	require.InDelta(t, 2e-6, *model.ImageTokenPricing.CacheReadPrice, 1e-12)
	require.Equal(t, model.ImageTokenPricing, model.OfficialPricing.ImageTokenPricing)
}
