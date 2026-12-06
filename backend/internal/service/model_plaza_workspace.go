package service

import (
	"context"
	"strings"
)

func plazaGroupMetadata(g *Group) *PlazaGroup {
	return &PlazaGroup{
		AllowMessagesDispatch: g.AllowMessagesDispatch,
		ClaudeCodeOnly:        g.ClaudeCodeOnly,
		AllowClaudeDesktop:    g.AllowClaudeDesktop,
		AllowImageGeneration:  g.AllowImageGeneration,
		ID:                    g.ID, Name: g.Name, Description: g.Description, I18n: g.I18n, Platform: g.Platform,
		SubscriptionType: g.SubscriptionType, RateMultiplier: g.RateMultiplier,
		PreviousRateMultiplier: g.PreviousRateMultiplier, RateMultiplierChangedAt: g.RateMultiplierChangedAt, CreatedAt: g.CreatedAt,
		PeakRateEnabled: g.PeakRateEnabled, PeakStart: g.PeakStart, PeakEnd: g.PeakEnd,
		PeakRateMultiplier: g.PeakRateMultiplier, IsExclusive: g.IsExclusive,
		ImageRateIndependent: g.ImageRateIndependent, ImageRateMultiplier: g.ImageRateMultiplier,
		VideoRateIndependent: g.VideoRateIndependent, VideoRateMultiplier: g.VideoRateMultiplier,
		LongContextPricingEnabled: g.LongContextPricingEnabled,
	}
}

// ListWorkspaceGroups 为尚未配置渠道目录的普通分组补齐现有网关模型列表。
// 已配置渠道的分组继续使用原目录；定价复用实收解析，权限仍由 handler 统一过滤。
func (s *ModelPlazaService) ListWorkspaceGroups(ctx context.Context, listModels func(context.Context, *Group) []string) ([]PlazaGroup, error) {
	return s.listGroups(ctx, listModels)
}

func plazaWorkspaceModels(ctx context.Context, group *Group, listModels func(context.Context, *Group) []string) []PlazaModel {
	var models []PlazaModel
	seen := make(map[string]bool)
	for _, raw := range listModels(ctx, group) {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] || (group.Platform == PlatformDeepseek && isDeepSeekToolBillingLabel(name)) {
			continue
		}
		seen[name] = true
		models = append(models, PlazaModel{Name: name, Platform: group.Platform})
	}
	return models
}
