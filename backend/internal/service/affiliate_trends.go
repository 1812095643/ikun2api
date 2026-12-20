package service

import (
	"context"
	"strings"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
)

const defaultAffiliateTrendDays = 30

type AffiliateTrendPoint struct {
	Date          string  `json:"date"`
	Invitations   int64   `json:"invitations"`
	FirstRecharge int64   `json:"first_recharge"`
	NetRebate     float64 `json:"net_rebate"`
	Transfer      float64 `json:"transfer"`
	Withdraw      float64 `json:"withdraw"`
}

type AffiliateTrends struct {
	Bucket       string                `json:"bucket"`
	DefaultRange bool                  `json:"default_range"`
	Points       []AffiliateTrendPoint `json:"points"`
}

type AffiliateTrendQuery struct {
	StartAt, EndAt time.Time
	Timezone       string
	Bucket         string
	UserID         int64
}

type affiliateTrendsRepository interface {
	ListAffiliateTrends(ctx context.Context, query AffiliateTrendQuery) ([]AffiliateTrendPoint, error)
}

func (s *AffiliateService) AdminGetTrends(ctx context.Context, filter AffiliateRecordFilter, userTZ string) (AffiliateTrends, error) {
	repo, ok := s.repo.(affiliateTrendsRepository)
	if !ok {
		return AffiliateTrends{}, infraerrors.ServiceUnavailable("AFFILIATE_TRENDS_UNAVAILABLE", "暂时无法读取返利趋势。")
	}
	query, err := buildAffiliateTrendQuery(filter, userTZ, time.Now())
	if err != nil {
		return AffiliateTrends{}, err
	}
	points, err := repo.ListAffiliateTrends(ctx, query)
	return AffiliateTrends{Bucket: query.Bucket, DefaultRange: filter.StartAt == nil && filter.EndAt == nil, Points: points}, err
}

func buildAffiliateTrendQuery(filter AffiliateRecordFilter, userTZ string, now time.Time) (AffiliateTrendQuery, error) {
	loc := time.UTC
	for _, name := range []string{strings.TrimSpace(userTZ), timezone.Name()} {
		if name == "" || name == "Local" {
			continue
		}
		if candidate, err := time.LoadLocation(name); err == nil {
			loc = candidate
			break
		}
	}
	end := now.In(loc)
	if filter.EndAt != nil {
		end = filter.EndAt.In(loc)
	}
	start := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1-defaultAffiliateTrendDays)
	if filter.StartAt != nil {
		start = filter.StartAt.In(loc)
	}
	if end.Before(start) || end.After(start.AddDate(100, 0, 0)) {
		return AffiliateTrendQuery{}, infraerrors.BadRequest("AFFILIATE_TREND_RANGE", "请缩短趋势统计的日期范围。")
	}
	bucket := "day"
	switch {
	case end.After(start.AddDate(8, 0, 0)):
		bucket = "year"
	case end.After(start.AddDate(1, 0, 0)):
		bucket = "month"
	case end.After(start.AddDate(0, 0, 62)):
		bucket = "week"
	}
	return AffiliateTrendQuery{StartAt: start, EndAt: end, Timezone: loc.String(), Bucket: bucket, UserID: filter.UserID}, nil
}
