package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const (
	settingAffiliateFirstRecharge     = "affiliate_first_recharge"
	affiliateFirstRechargeFreezeHours = 7 * 24
)

type AffiliateFirstRechargeOffer struct {
	PayPercent     int     `json:"pay_percent"`
	MaxDiscountUSD float64 `json:"max_discount_usd"`
}

type AffiliateFirstRechargeCampaign struct {
	AffiliateFirstRechargeOffer
	Enabled          bool    `json:"enabled"`
	AllInviters      bool    `json:"all_inviters"`
	InviterIDs       []int64 `json:"inviter_ids"`
	RebateAfterFirst bool    `json:"rebate_after_first"`
}

type AffiliateFirstRechargeGrant struct {
	AffiliateFirstRechargeOffer
	InviterID        int64
	RebateAfterFirst bool
	OrderID          int64
	RedeemedAt       *time.Time
}

type AffiliateFirstRechargeStats struct {
	Enabled       bool               `json:"enabled"`
	Registrations int64              `json:"registrations"`
	Paid          int64              `json:"paid"`
	NetPaid       map[string]float64 `json:"net_paid"`
	DiscountUSD   float64            `json:"discount_usd"`
	RebateUSD     float64            `json:"rebate_usd"`
}

type affiliateFirstRechargeRepository interface {
	BindInviterWithFirstRecharge(ctx context.Context, userID int64, grant AffiliateFirstRechargeGrant) (bool, error)
	CanPromoteFirstRecharge(ctx context.Context, inviterID int64) (bool, error)
	GetFirstRecharge(ctx context.Context, userID int64) (*AffiliateFirstRechargeGrant, error)
	ReserveFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error)
	ReleaseFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error)
	ConsumeFirstRecharge(ctx context.Context, userID, orderID int64) (bool, error)
	ReverseFirstRechargeRebate(ctx context.Context, orderID int64, amount float64) error
	ListFirstRechargeInviteeStates(ctx context.Context, inviterID int64) (map[int64]string, error)
	GetFirstRechargeStats(ctx context.Context, filter AffiliateRecordFilter) (AffiliateFirstRechargeStats, error)
}

func (s *AffiliateService) firstRechargeRepo() affiliateFirstRechargeRepository {
	if s == nil {
		return nil
	}
	repo, _ := s.repo.(affiliateFirstRechargeRepository)
	return repo
}

func (s *AffiliateService) GetFirstRechargeCampaign(ctx context.Context) (AffiliateFirstRechargeCampaign, error) {
	cfg := AffiliateFirstRechargeCampaign{
		AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{PayPercent: 90, MaxDiscountUSD: 10},
		RebateAfterFirst:            true,
		InviterIDs:                  []int64{},
	}
	if s == nil || s.settingService == nil || s.settingService.settingRepo == nil {
		return cfg, nil
	}
	raw, err := s.settingService.settingRepo.GetValue(ctx, settingAffiliateFirstRecharge)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && strings.TrimSpace(raw) == "") {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, fmt.Errorf("decode first recharge campaign: %w", err)
	}
	if !validFirstRechargeCampaign(cfg) {
		return cfg, fmt.Errorf("invalid stored first recharge campaign")
	}
	return cfg, nil
}

func validFirstRechargeCampaign(cfg AffiliateFirstRechargeCampaign) bool {
	if cfg.PayPercent <= 0 || cfg.PayPercent >= 100 || cfg.MaxDiscountUSD <= 0 ||
		!rechargeBonusValueValid(cfg.MaxDiscountUSD, 100000) || len(cfg.InviterIDs) > 100 {
		return false
	}
	for _, id := range cfg.InviterIDs {
		if id <= 0 {
			return false
		}
	}
	return !cfg.Enabled || cfg.AllInviters || len(cfg.InviterIDs) > 0
}

func (s *AffiliateService) UpdateFirstRechargeCampaign(ctx context.Context, cfg AffiliateFirstRechargeCampaign) error {
	if !validFirstRechargeCampaign(cfg) {
		return infraerrors.BadRequest("FIRST_RECHARGE_SETTINGS_INVALID", "请填写 1–99% 的实付比例、有效的优惠上限，并选择适用的推广人。")
	}
	if cfg.Enabled && !s.IsEnabled(ctx) {
		return infraerrors.BadRequest("FIRST_RECHARGE_AFFILIATE_DISABLED", "请先在站点设置中启用邀请返利。")
	}
	if cfg.Enabled {
		repo := s.firstRechargeRepo()
		if repo == nil {
			return fmt.Errorf("first recharge repository unavailable")
		}
		available, err := s.hasFirstRechargeChannel(ctx)
		if err != nil {
			return err
		}
		if !available {
			return infraerrors.BadRequest("FIRST_RECHARGE_CHANNEL_REQUIRED", "请先启用可退款的官方微信支付、支付宝或 Stripe 渠道，再开启首充活动。")
		}
	}
	slices.Sort(cfg.InviterIDs)
	cfg.InviterIDs = slices.Compact(cfg.InviterIDs)
	if cfg.InviterIDs == nil {
		cfg.InviterIDs = []int64{}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.settingService.settingRepo.Set(ctx, settingAffiliateFirstRecharge, string(raw))
}

func (s *AffiliateService) firstRechargeCampaignForInviter(ctx context.Context, inviterID int64) (*AffiliateFirstRechargeCampaign, error) {
	repo := s.firstRechargeRepo()
	if repo == nil {
		return nil, nil
	}
	cfg, err := s.GetFirstRechargeCampaign(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || (!cfg.AllInviters && !slices.Contains(cfg.InviterIDs, inviterID)) {
		return nil, nil
	}
	allowed, err := repo.CanPromoteFirstRecharge(ctx, inviterID)
	if err != nil || !allowed {
		return nil, err
	}
	available, err := s.hasFirstRechargeChannel(ctx)
	if err != nil || !available {
		return nil, err
	}
	return &cfg, nil
}

func (s *AffiliateService) hasFirstRechargeChannel(ctx context.Context) (bool, error) {
	if s.firstRechargePaymentConfig == nil {
		return false, nil
	}
	cfg, err := s.firstRechargePaymentConfig.GetPaymentConfig(ctx)
	if err != nil || !cfg.Enabled || cfg.BalanceDisabled {
		return false, err
	}
	limits, err := s.firstRechargePaymentConfig.GetAvailableMethodLimits(ctx)
	if err != nil {
		return false, err
	}
	for _, method := range limits.Methods {
		if method.FirstRechargeSupported {
			return true, nil
		}
	}
	return false, nil
}

func (s *AffiliateService) PreviewFirstRechargeCode(ctx context.Context, rawCode string) (*AffiliateFirstRechargeOffer, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if !isValidAffiliateCodeFormat(code) || !s.IsEnabled(ctx) || s.firstRechargeRepo() == nil {
		return nil, nil
	}
	inviter, err := s.repo.GetAffiliateByCode(ctx, code)
	if errors.Is(err, ErrAffiliateProfileNotFound) || (err == nil && inviter == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg, err := s.firstRechargeCampaignForInviter(ctx, inviter.UserID)
	if err != nil || cfg == nil {
		return nil, err
	}
	return &cfg.AffiliateFirstRechargeOffer, nil
}

func (s *AffiliateService) GetFirstRechargeStats(ctx context.Context, filter AffiliateRecordFilter) (AffiliateFirstRechargeStats, error) {
	if repo := s.firstRechargeRepo(); repo != nil {
		stats, err := repo.GetFirstRechargeStats(ctx, filter)
		if err != nil {
			return stats, err
		}
		cfg, err := s.GetFirstRechargeCampaign(ctx)
		stats.Enabled = cfg.Enabled
		return stats, err
	}
	return AffiliateFirstRechargeStats{}, nil
}
