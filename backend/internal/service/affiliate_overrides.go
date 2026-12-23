package service

import (
	"context"
	"slices"
	"strings"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

// NULL follows the corresponding system rate. An explicit 0 is an override.
type AffiliateOverrides struct {
	First  *float64 `json:"aff_first_rebate_percent,omitempty"`
	Repeat *float64 `json:"aff_repeat_rebate_percent,omitempty"`
}

func (r AffiliateOverrides) apply(base AffiliateFirstRechargeOffer) AffiliateFirstRechargeOffer {
	if r.First != nil {
		base.FirstRebatePercent = *r.First
	}
	if r.Repeat != nil {
		base.RepeatRebatePercent = *r.Repeat
	}
	return base
}

type expectedRatesKey struct{}

// 仅在协调器执行已批准的单用户变更时设置，外部表单不能指定旧值或绕过并发检查。
func WithExpectedAffiliateRates(ctx context.Context, rates AffiliateOverrides) context.Context {
	return context.WithValue(ctx, expectedRatesKey{}, rates)
}

type AffiliateSettingsChange struct {
	Expected *AffiliateOverrides `json:"-"`
	AffiliateOverrides
	ClearFirst  bool    `json:"clear_first"`
	ClearRepeat bool    `json:"clear_repeat"`
	Code        *string `json:"-"`
	ResetCode   bool    `json:"-"`
}

// A single write, including in batch mode. Unspecified fields are left alone.
func (s *AffiliateService) AdminChangeAffiliateSettings(ctx context.Context, ids []int64, change AffiliateSettingsChange) error {
	if s == nil || s.repo == nil {
		return infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "affiliate service unavailable")
	}
	if err := validateExclusiveRate(change.First); err != nil {
		return err
	}
	if err := validateExclusiveRate(change.Repeat); err != nil {
		return err
	}
	if change.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*change.Code))
		if !isValidAffiliateCodeFormat(code) {
			return ErrAffiliateCodeInvalid
		}
		change.Code = &code
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 || ids[0] <= 0 || (change.ClearFirst && change.First != nil) || (change.ClearRepeat && change.Repeat != nil) ||
		((change.Code != nil || change.ResetCode) && len(ids) != 1) || (change.Code != nil && change.ResetCode) ||
		(change.Code == nil && !change.ResetCode && change.First == nil && change.Repeat == nil && !change.ClearFirst && !change.ClearRepeat) {
		return infraerrors.BadRequest("INVALID_AFFILIATE_UPDATE", "请指定要更新的首充或续充比例，清除专属比例时请勿同时填写数值。")
	}
	if expected, ok := ctx.Value(expectedRatesKey{}).(AffiliateOverrides); ok {
		if len(ids) != 1 || change.Code != nil || change.ResetCode {
			return infraerrors.BadRequest("INVALID_AFFILIATE_UPDATE", "专属返利仅支持单个邀请人。")
		}
		change.Expected = &expected
	}
	return s.repo.ChangeAffiliateSettings(ctx, ids, change)
}
