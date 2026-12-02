package service

import (
	"context"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/google/uuid"
)

var (
	ErrTeamWalletBalance = infraerrors.Forbidden("TEAM_INSUFFICIENT_BALANCE", "Insufficient team balance")
	ErrTeamBudget        = infraerrors.TooManyRequests("TEAM_BUDGET_EXCEEDED", "Team or member spending limit exceeded")
	ErrTeamBillingPath   = infraerrors.Forbidden("TEAM_ENDPOINT_UNAVAILABLE", "This endpoint does not support team billing")
)

type TeamBillingRepository interface {
	AuthorizeTeamKey(context.Context, *APIKey) (float64, error)
	ReserveTeamRequest(context.Context, *APIKey, string, float64, string, time.Duration) error
	ReleaseInflightBalance(context.Context, int64, string) error
	RenewInflightBalance(context.Context, int64, string, time.Duration) (bool, error)
}

func (s *APIKeyService) SetTeamBilling(repo TeamBillingRepository)       { s.teamBilling = repo }
func (s *BillingCacheService) SetTeamBilling(repo TeamBillingRepository) { s.teamBilling = repo }

// 每次从数据库校验团队密钥归属，撤权或轮换不用等待认证缓存过期。
func (s *APIKeyService) AuthorizeTeamKey(ctx context.Context, key *APIKey) (float64, error) {
	if s.teamBilling == nil || (s.cfg != nil && s.cfg.RunMode == config.RunModeSimple) {
		return 0, ErrTeamsDisabled
	}
	return s.teamBilling.AuthorizeTeamKey(ctx, key)
}
func (s *BillingCacheService) ReserveTeamRequest(ctx context.Context, key *APIKey, amount float64) (*InflightReservation, error) {
	if s == nil || s.teamBilling == nil {
		return nil, ErrBillingServiceUnavailable
	}
	amount = QuantizeUsageBillingAmount(amount)
	ctx, cancel := context.WithTimeout(ctx, inflightReservationReserveTimeout)
	defer cancel()
	id := uuid.NewString()
	ttl := defaultInflightReservationTTL
	if err := s.teamBilling.ReserveTeamRequest(ctx, key, id, amount, teamUsageBucketDate(timezone.Now()), ttl); err != nil {
		return nil, err
	}
	hold := &InflightReservation{teamBilling: s.teamBilling, teamHoldID: id, userID: key.TeamID, requestID: id, ttl: ttl, amount: amount}
	hold.refs.Store(1)
	hold.startRenewal(s.teamBilling)
	return hold, nil
}

func teamUsageBucketDate(occurredAt time.Time) string {
	if occurredAt.IsZero() {
		occurredAt = timezone.Now()
	}
	return occurredAt.In(timezone.Location()).Format("2006-01-02")
}
