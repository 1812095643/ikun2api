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
	FirstRebatePercent  float64 `json:"first_rebate_percent"`
	RepeatRebatePercent float64 `json:"repeat_rebate_percent"`
	PayPercent          int     `json:"pay_percent"`
	MaxDiscountUSD      float64 `json:"max_discount_usd"`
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
	PaidBefore       bool
}

// Only the admin endpoint resolves the saved IDs to account labels.
type AffiliateInviterLabel struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
}

type AdminFirstRechargeCampaign struct {
	AffiliateFirstRechargeCampaign
	InviterUsers []AffiliateInviterLabel `json:"inviter_users,omitempty"`
}

func (s *AffiliateService) AdminGetFirstRechargeCampaign(ctx context.Context) (AdminFirstRechargeCampaign, error) {
	cfg, err := s.GetFirstRechargeCampaign(ctx)
	result := AdminFirstRechargeCampaign{AffiliateFirstRechargeCampaign: cfg}
	if err != nil || len(cfg.InviterIDs) == 0 {
		return result, err
	}
	repo := s.firstRechargeRepo()
	if repo == nil {
		return result, fmt.Errorf("first recharge repository unavailable")
	}
	result.InviterUsers, err = repo.FirstRechargeInviterLabels(ctx, cfg.InviterIDs)
	return result, err
}

type AffiliateFirstRechargeStats struct {
	Enabled       bool               `json:"enabled"`
	Registrations int64              `json:"registrations"`
	Paid          int64              `json:"paid"`
	NetPaid       map[string]float64 `json:"net_paid"`
	DiscountUSD   float64            `json:"discount_usd"`
	RebateUSD     float64            `json:"rebate_usd"`
}

// RechargeHistory is read from the existing binding and payment history, including
// accounts which predate the campaign. Payout history is deliberately not consulted.
type RechargeHistory struct {
	AffiliateOverrides
	InviterID int64
	Paid      bool
	PendingID int64
}

type affiliateFirstRechargeRepository interface {
	FirstRechargeInviterLabels(ctx context.Context, ids []int64) ([]AffiliateInviterLabel, error)
	RechargeHistory(ctx context.Context, userID int64) (RechargeHistory, error)
	PrepareFirstRecharge(ctx context.Context, userID int64, grant AffiliateFirstRechargeGrant) (bool, error)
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
	if s == nil || s.settingService == nil || s.settingService.settingRepo == nil {
		return parseFirstRechargeCampaign("")
	}
	raw, err := s.settingService.settingRepo.GetValue(ctx, settingAffiliateFirstRecharge)
	if err != nil && !errors.Is(err, ErrSettingNotFound) {
		return AffiliateFirstRechargeCampaign{}, err
	}
	return parseFirstRechargeCampaign(raw)
}

func parseFirstRechargeCampaign(raw string) (AffiliateFirstRechargeCampaign, error) {
	cfg := AffiliateFirstRechargeCampaign{
		AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{PayPercent: 90, FirstRebatePercent: 10},
		AllInviters:                 true,
		InviterIDs:                  []int64{},
	}
	if strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields == nil {
		return cfg, fmt.Errorf("invalid stored recharge policy")
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, fmt.Errorf("decode first recharge campaign: %w", err)
	}
	first, hasFirst := fields["first_rebate_percent"]
	repeat, hasRepeat := fields["repeat_rebate_percent"]
	if hasFirst != hasRepeat || string(first) == "null" || string(repeat) == "null" {
		return cfg, fmt.Errorf("incomplete recharge rates")
	}
	if string(fields["all_inviters"]) == "null" || (len(cfg.InviterIDs) > 0 && fields["all_inviters"] == nil) {
		return cfg, fmt.Errorf("invalid stored inviter scope")
	}
	if cfg.InviterIDs == nil {
		cfg.InviterIDs = []int64{}
	}
	// Old campaign flags never opt an agent into repeat rebates.
	cfg.RebateAfterFirst = cfg.RepeatRebatePercent > 0
	if !validFirstRechargeCampaign(cfg) {
		return cfg, fmt.Errorf("invalid stored first recharge campaign")
	}
	return cfg, nil
}

func (cfg AffiliateFirstRechargeCampaign) Valid() bool {
	return validFirstRechargeCampaign(cfg)
}

func validFirstRechargeCampaign(cfg AffiliateFirstRechargeCampaign) bool {
	if cfg.PayPercent <= 0 || cfg.PayPercent >= 100 || !rechargeBonusValueValid(cfg.FirstRebatePercent, 100) || !rechargeBonusValueValid(cfg.RepeatRebatePercent, 100) ||
		!rechargeBonusValueValid(cfg.MaxDiscountUSD, 100000) {
		return false
	}
	if len(cfg.InviterIDs) > 100 {
		return false
	}
	for _, id := range cfg.InviterIDs {
		if id <= 0 {
			return false
		}
	}
	return !cfg.Enabled || cfg.AllInviters || len(cfg.InviterIDs) > 0
}

// Scope controls the invitee's discount only. Both commission rates apply to every referral.
func (cfg AffiliateFirstRechargeCampaign) includesInviter(id int64) bool {
	return cfg.Enabled && id > 0 && (cfg.AllInviters || slices.Contains(cfg.InviterIDs, id))
}

// A full-price registration still counts toward first-payment conversion.
// Re-evaluate at checkout, then persist this price until the reservation closes.
func (cfg AffiliateFirstRechargeCampaign) offerForInviter(id int64) AffiliateFirstRechargeOffer {
	offer := cfg.AffiliateFirstRechargeOffer
	if !cfg.includesInviter(id) {
		offer.PayPercent, offer.MaxDiscountUSD = 100, 0
	}
	return offer
}

func (s *AffiliateService) UpdateFirstRechargeCampaign(ctx context.Context, cfg AffiliateFirstRechargeCampaign) error {
	if !validFirstRechargeCampaign(cfg) {
		return infraerrors.BadRequest("FIRST_RECHARGE_SETTINGS_INVALID", "请核对首充实付比例、首充和续充返利比例及适用范围。")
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
			return infraerrors.BadRequest("FIRST_RECHARGE_CHANNEL_REQUIRED", "请先启用易支付或支持退款的微信支付、支付宝、Stripe 渠道。")
		}
	}
	cfg.RebateAfterFirst = cfg.RepeatRebatePercent > 0
	cfg.InviterIDs = append([]int64{}, cfg.InviterIDs...)
	slices.Sort(cfg.InviterIDs)
	cfg.InviterIDs = slices.Compact(cfg.InviterIDs)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.saveAffiliateSettings(ctx, map[string]string{settingAffiliateFirstRecharge: string(raw)})
}

func (s *AffiliateService) firstRechargeCampaignForInviter(ctx context.Context, inviterID int64) (*AffiliateFirstRechargeCampaign, error) {
	cfg, err := s.GetFirstRechargeCampaign(ctx)
	if err != nil {
		return nil, err
	}
	repo := s.firstRechargeRepo()
	if repo == nil || !cfg.Enabled {
		return nil, nil
	}
	allowed, err := repo.CanPromoteFirstRecharge(ctx, inviterID)
	if err != nil || !allowed {
		return nil, err
	}
	cfg.AffiliateFirstRechargeOffer = cfg.offerForInviter(inviterID)
	if cfg.PayPercent < 100 {
		available, err := s.hasFirstRechargeChannel(ctx)
		if err != nil {
			return nil, err
		}
		if !available {
			cfg.PayPercent, cfg.MaxDiscountUSD = 100, 0
		}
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

// The public invitation preview and the invitee checkout expose the
// discount only. Private commission terms belong to the inviter.
type FirstRechargeDiscount struct {
	PayPercent     int     `json:"pay_percent"`
	MaxDiscountUSD float64 `json:"max_discount_usd"`
}

func (o AffiliateFirstRechargeOffer) discount() FirstRechargeDiscount {
	return FirstRechargeDiscount{PayPercent: o.PayPercent, MaxDiscountUSD: o.MaxDiscountUSD}
}

func (s *AffiliateService) PreviewFirstRechargeCode(ctx context.Context, rawCode string) (*FirstRechargeDiscount, error) {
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
	if err != nil || cfg == nil || cfg.PayPercent == 100 {
		return nil, err
	}
	discount := cfg.discount()
	return &discount, nil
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
