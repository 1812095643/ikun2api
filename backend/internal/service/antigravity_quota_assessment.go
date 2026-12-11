package service

import (
	"context"
	"net/http"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

// AntigravityQuotaAssessment 仅包含运营页面需要的观测值。供应商原文、凭据及验证链接不进入响应。
type AntigravityQuotaAssessment struct {
	UpdatedAt           *time.Time                         `json:"updated_at,omitempty"`
	Quota               map[string]*AntigravityModelQuota  `json:"quota"`
	Details             map[string]*AntigravityModelDetail `json:"details"`
	Groups              []*AntigravityQuotaGroup           `json:"groups,omitempty"`
	LocalRateLimitUntil *time.Time                         `json:"local_rate_limit_until,omitempty"`
	ModelRateLimitUntil map[string]time.Time               `json:"model_rate_limit_until,omitempty"`
	ErrorCode           string                             `json:"error_code,omitempty"`
	NeedsReauth         bool                               `json:"needs_reauth,omitempty"`
}

func (s *AccountUsageService) AssessAntigravityQuota(ctx context.Context, id int64) (*AntigravityQuotaAssessment, error) {
	a, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := scopedAccountAccess(ctx, s.accountRepo, a, "accounts.usage.read", true); err != nil {
		return nil, err
	}
	if a == nil || a.Platform != PlatformAntigravity || a.Type != AccountTypeOAuth {
		return nil, infraerrors.BadRequest("NOT_ANTIGRAVITY_OAUTH", "请选择 Antigravity OAuth 账号")
	}
	if s.antigravityQuotaFetcher == nil || !s.antigravityQuotaFetcher.CanFetch(a) {
		return nil, infraerrors.New(http.StatusServiceUnavailable, "QUOTA_UNAVAILABLE", "该账号暂无可用的配额数据")
	}
	// 仅走读取和限时缓存，不调用 GetUsage 更改账号错误状态的恢复流程。
	info, err := s.getAntigravityUsage(ctx, a, false)
	if err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "QUOTA_UNAVAILABLE", "暂时无法查询上游配额")
	}
	out := &AntigravityQuotaAssessment{
		UpdatedAt: info.UpdatedAt, Quota: info.AntigravityQuota, Details: info.AntigravityQuotaDetails,
		Groups: info.AntigravityQuotaGroups, ErrorCode: info.ErrorCode, NeedsReauth: info.NeedsReauth,
	}
	now := time.Now()
	if a.RateLimitResetAt != nil && a.RateLimitResetAt.After(now) {
		out.LocalRateLimitUntil = a.RateLimitResetAt
	}
	for id := range out.Quota {
		for _, key := range a.modelRateLimitKeysForRequest(ctx, id) {
			end := a.modelRateLimitResetAt(key)
			if end != nil && end.After(now) && end.After(out.ModelRateLimitUntil[id]) {
				if out.ModelRateLimitUntil == nil {
					out.ModelRateLimitUntil = make(map[string]time.Time)
				}
				out.ModelRateLimitUntil[id] = *end
			}
		}
	}
	return out, nil
}
