package service

import (
	"context"
	"math"
	"strconv"
	"unicode/utf8"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

type AffiliatePolicy struct {
	RebateRate        float64 `json:"rebate_rate"`
	FreezeHours       int     `json:"freeze_hours"`
	DurationDays      int     `json:"duration_days"`
	PerInviteeCap     float64 `json:"per_invitee_cap"`
	AdminRecharge     bool    `json:"admin_recharge"`
	PromotionTemplate string  `json:"promotion_template"`
}

func (s *AffiliateService) GetPolicy(ctx context.Context) (AffiliatePolicy, error) {
	cfg, err := s.settingService.GetAllSettings(ctx)
	if err != nil {
		return AffiliatePolicy{}, err
	}
	return policyFromSettings(cfg), nil
}

func policyFromSettings(cfg *SystemSettings) AffiliatePolicy {
	return AffiliatePolicy{
		RebateRate: cfg.AffiliateRebateRate, FreezeHours: cfg.AffiliateRebateFreezeHours,
		DurationDays: cfg.AffiliateRebateDurationDays, PerInviteeCap: cfg.AffiliateRebatePerInviteeCap,
		AdminRecharge: cfg.AdminRechargeRebateEnabled, PromotionTemplate: cfg.AffiliatePromoTemplate,
	}
}

func (cfg AffiliatePolicy) Validate() error {
	if math.IsNaN(cfg.RebateRate) || cfg.RebateRate < AffiliateRebateRateMin || cfg.RebateRate > AffiliateRebateRateMax ||
		cfg.FreezeHours < 0 || cfg.FreezeHours > AffiliateRebateFreezeHoursMax ||
		cfg.DurationDays < 0 || cfg.DurationDays > AffiliateRebateDurationDaysMax ||
		math.IsNaN(cfg.PerInviteeCap) || math.IsInf(cfg.PerInviteeCap, 0) || cfg.PerInviteeCap < 0 ||
		utf8.RuneCountInString(cfg.PromotionTemplate) > 2000 {
		return infraerrors.BadRequest("AFFILIATE_POLICY_INVALID", "请检查返利比例、期限、封顶金额和推广文案长度。")
	}
	return nil
}

func (s *AffiliateService) UpdatePolicy(ctx context.Context, cfg AffiliatePolicy) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	// 沿用原设置键，迁移界面时不重置既有规则。
	if err := s.saveAffiliateSettings(ctx, map[string]string{
		SettingKeyAffiliateRebateRate:           strconv.FormatFloat(cfg.RebateRate, 'f', 8, 64),
		SettingKeyAffiliateRebateFreezeHours:    strconv.Itoa(cfg.FreezeHours),
		SettingKeyAffiliateRebateDurationDays:   strconv.Itoa(cfg.DurationDays),
		SettingKeyAffiliateRebatePerInviteeCap:  strconv.FormatFloat(cfg.PerInviteeCap, 'f', 8, 64),
		SettingKeyAffiliateAdminRechargeEnabled: strconv.FormatBool(cfg.AdminRecharge),
		SettingKeyAffiliatePromoTemplate:        cfg.PromotionTemplate,
	}); err != nil {
		return err
	}
	if s.settingService.onUpdate != nil {
		s.settingService.onUpdate()
	}
	return nil
}
