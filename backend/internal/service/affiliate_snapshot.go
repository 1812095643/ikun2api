package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

type AffiliatePolicySnapshot struct {
	AffiliatePolicy
	Revision string `json:"revision"`
}

type AffiliateRechargeSnapshot struct {
	AffiliateFirstRechargeCampaign
	Revision string `json:"revision"`
}

// 快照仅取该表单的原始配置，版本和展示值来自同一次读取，不查询邀请人邮箱。
func (s *AffiliateService) PolicySnapshot(ctx context.Context) (AffiliatePolicySnapshot, error) {
	raw, err := s.settingService.settingRepo.GetMultiple(ctx, []string{
		SettingKeyAffiliateRebateRate, SettingKeyAffiliateRebateFreezeHours, SettingKeyAffiliateRebateDurationDays,
		SettingKeyAffiliateRebatePerInviteeCap, SettingKeyAffiliateAdminRechargeEnabled, SettingKeyAffiliatePromoTemplate,
	})
	if err != nil {
		return AffiliatePolicySnapshot{}, err
	}
	return AffiliatePolicySnapshot{policyFromSettings(s.settingService.parseSettings(raw)), affiliateRevision(raw)}, nil
}

func (s *AffiliateService) RechargeSnapshot(ctx context.Context) (AffiliateRechargeSnapshot, error) {
	raw, err := s.settingService.settingRepo.GetMultiple(ctx, []string{settingAffiliateFirstRecharge})
	if err != nil {
		return AffiliateRechargeSnapshot{}, err
	}
	cfg, err := parseFirstRechargeCampaign(raw[settingAffiliateFirstRecharge])
	return AffiliateRechargeSnapshot{cfg, affiliateRevision(raw)}, err
}

func affiliateRevision(raw map[string]string) string {
	data, _ := json.Marshal(raw)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

type affiliateRevisionKey struct{}

func WithAffiliateRevision(ctx context.Context, revision string) context.Context {
	return context.WithValue(ctx, affiliateRevisionKey{}, revision)
}

type conditionalSettingsWriter interface {
	SetMultipleIfUnchanged(context.Context, map[string]string, map[string]string) (bool, error)
}

func (s *AffiliateService) saveAffiliateSettings(ctx context.Context, values map[string]string) error {
	repo := s.settingService.settingRepo
	version, guarded := ctx.Value(affiliateRevisionKey{}).(string)
	if !guarded {
		if v, ok := values[settingAffiliateFirstRecharge]; ok {
			return repo.Set(ctx, settingAffiliateFirstRecharge, v)
		}
		return repo.SetMultiple(ctx, values)
	}
	conflict := infraerrors.Conflict("AFFILIATE_POLICY_CHANGED", "设置已变更，请重新核对返利规则。")
	writer, ok := repo.(conditionalSettingsWriter)
	if !ok || version == "" {
		return conflict
	}
	current, err := repo.GetMultiple(ctx, slices.Sorted(maps.Keys(values)))
	if err != nil {
		return err
	}
	if affiliateRevision(current) != version {
		return conflict
	}
	updated, err := writer.SetMultipleIfUnchanged(ctx, current, values)
	if err != nil {
		return err
	}
	if !updated {
		return conflict
	}
	return nil
}
