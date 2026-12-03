package service

import (
	"context"
	"slices"
)

var openAIImagePriceQualities = [...]string{"low", "medium", "high", "xhigh", "max"}

func hasOpenAIImageQualityPrice(key *APIKey, resolved *ResolvedPricing, quality string) bool {
	return imageCountBillingEnabled(key) && resolved != nil && resolved.Mode == BillingModeImage &&
		resolved.channelPricing != nil && slices.Contains(openAIImagePriceQualities[:], quality) &&
		resolved.channelPricing.ReasoningEffortMultipliers[quality] > 0
}

// PlazaImagePriceTier 是按张计费的分档单价，已应用档位倍率，尚未应用分组或用户倍率。
type PlazaImagePriceTier struct {
	Resolution string  `json:"resolution,omitempty"`
	Quality    string  `json:"quality,omitempty"`
	UnitPrice  float64 `json:"unit_price"`
}

func (s *ModelPlazaService) plazaOpenAIImageQualityPrices(ctx context.Context, model *PlazaModel, group *Group) []PlazaImagePriceTier {
	if group == nil || !group.ImageCountBilling || model.Platform != PlatformOpenAI || s.billingService == nil || s.resolver == nil {
		return nil
	}
	ctx = WithResolvedTargetPlatform(ctx, model.Platform)
	key := &APIKey{GroupID: &group.ID, Group: group}
	resolved := s.resolver.Resolve(ctx, PricingInput{Model: model.Name, GroupID: key.GroupID, Group: group})
	var qualities []string
	for _, quality := range openAIImagePriceQualities {
		if hasOpenAIImageQualityPrice(key, resolved, quality) {
			qualities = append(qualities, quality)
		}
	}
	if len(qualities) == 0 {
		return nil
	}
	qualities = append(qualities, "default")
	tiers := []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K}
	bySize := make([][]PlazaImagePriceTier, len(tiers))
	hasQualityPrice := false
	for i, size := range tiers {
		// 只有分组模型价优先于分组的分辨率固定价；渠道质量档只补未配置固定价的分辨率。
		if fixed := group.GetImagePrice(size); fixed != nil && resolved.Source != PricingSourceGroup {
			bySize[i] = []PlazaImagePriceTier{{UnitPrice: *fixed}}
			continue
		}
		for _, quality := range qualities {
			cost, err := s.billingService.CalculateCostUnified(CostInput{
				Ctx: ctx, Model: model.Name, GroupID: key.GroupID, Group: group, Resolver: s.resolver,
				Resolved: resolved, RequestCount: 1, SizeTier: size, RateMultiplier: 1, ReasoningEffort: quality,
			})
			if err != nil {
				return nil
			}
			bySize[i] = append(bySize[i], PlazaImagePriceTier{Quality: quality, UnitPrice: cost.ActualCost})
		}
		hasQualityPrice = true
	}
	if !hasQualityPrice {
		return nil
	}
	if slices.Equal(bySize[0], bySize[1]) && slices.Equal(bySize[0], bySize[2]) {
		return bySize[0]
	}
	var out []PlazaImagePriceTier
	for i, prices := range bySize {
		for _, price := range prices {
			price.Resolution = tiers[i]
			out = append(out, price)
		}
	}
	return out
}

// PlazaImageTokenPricing 单列图片的 Token 单价，不与文本 Token 混算。
type PlazaImageTokenPricing struct {
	InputPrice     *float64 `json:"input_price,omitempty"`
	OutputPrice    *float64 `json:"output_price,omitempty"`
	CacheReadPrice *float64 `json:"cache_read_price,omitempty"`
}

func plazaImageTokenPricing(p *ModelPricing) *PlazaImageTokenPricing {
	if p == nil {
		return nil
	}
	out := &PlazaImageTokenPricing{
		InputPrice:     nonZeroPtr(p.ImageInputPricePerToken),
		OutputPrice:    nonZeroPtr(p.ImageOutputPricePerToken),
		CacheReadPrice: nonZeroPtr(p.ImageCacheReadPricePerToken),
	}
	if p.ImageOutputPriceExplicit && out.OutputPrice == nil {
		out.OutputPrice = &p.ImageOutputPricePerToken
	}
	if out.InputPrice == nil && out.OutputPrice == nil && out.CacheReadPrice == nil {
		return nil
	}
	return out
}
