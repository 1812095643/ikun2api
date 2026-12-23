package repository

import (
	"context"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateSettingsGuardRejectsStaleFormAndRollsBack(t *testing.T) {
	ctx := context.Background()
	repo := &settingRepository{client: newSecuritySecretTestClient(t)}
	affiliate := service.NewAffiliateService(nil, service.NewSettingService(repo, &config.Config{}), nil, nil)
	p, err := affiliate.PolicySnapshot(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, p.Revision)
	p.RebateRate = 5
	p.PromotionTemplate = "旧文案"
	require.NoError(t, affiliate.UpdatePolicy(service.WithAffiliateRevision(ctx, p.Revision), p.AffiliatePolicy))
	snapshot, err := affiliate.PolicySnapshot(ctx)
	require.NoError(t, err)
	require.Equal(t, 5.0, snapshot.RebateRate)
	require.NoError(t, repo.Set(ctx, service.SettingKeyAffiliatePromoTemplate, "另一位管理员的新文案"))
	snapshot.FreezeHours = 1
	require.Error(t, affiliate.UpdatePolicy(service.WithAffiliateRevision(ctx, snapshot.Revision), snapshot.AffiliatePolicy))
	read, err := affiliate.GetPolicy(ctx)
	require.NoError(t, err)
	require.Equal(t, "另一位管理员的新文案", read.PromotionTemplate)
	require.Equal(t, p.FreezeHours, read.FreezeHours)
	require.Error(t, affiliate.UpdatePolicy(service.WithAffiliateRevision(ctx, ""), p.AffiliatePolicy))

	campaign, err := affiliate.RechargeSnapshot(ctx)
	require.NoError(t, err)
	campaign.RepeatRebatePercent = 8
	guarded := service.WithAffiliateRevision(ctx, campaign.Revision)
	require.NoError(t, affiliate.UpdateFirstRechargeCampaign(guarded, campaign.AffiliateFirstRechargeCampaign))
	require.Error(t, affiliate.UpdateFirstRechargeCampaign(guarded, campaign.AffiliateFirstRechargeCampaign))
	current, err := affiliate.RechargeSnapshot(ctx)
	require.NoError(t, err)
	require.True(t, current.RebateAfterFirst)

	// 第二个键被并发修改或从无到有时，第一个键也不得写入。
	require.NoError(t, repo.SetMultiple(ctx, map[string]string{"a": "initial", "b": "modified"}))
	for _, original := range []map[string]string{{"a": "initial", "b": "before"}, {"a": "initial"}} {
		written, err := repo.SetMultipleIfUnchanged(ctx, original, map[string]string{"a": "after", "b": "after"})
		require.NoError(t, err)
		require.False(t, written)
		v, err := repo.GetValue(ctx, "a")
		require.NoError(t, err)
		require.Equal(t, "initial", v)
	}
}
