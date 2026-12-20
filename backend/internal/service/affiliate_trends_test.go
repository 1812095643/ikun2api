package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildAffiliateTrendQueryChoosesLocalStartAndAdaptiveBuckets(t *testing.T) {
	now := time.Date(2026, 12, 20, 11, 30, 0, 0, time.UTC)
	query, err := buildAffiliateTrendQuery(AffiliateRecordFilter{}, "Asia/Shanghai", now)
	require.NoError(t, err)
	require.Equal(t, "day", query.Bucket)
	require.Equal(t, "Asia/Shanghai", query.Timezone)
	require.Equal(t, "2026-11-21", query.StartAt.Format("2006-01-02"))
	require.Equal(t, "19:30", query.EndAt.Format("15:04"))

	start := now.AddDate(0, 0, -90)
	query, err = buildAffiliateTrendQuery(AffiliateRecordFilter{StartAt: &start, UserID: 42}, "UTC", now)
	require.NoError(t, err)
	require.Equal(t, "week", query.Bucket)
	require.Equal(t, int64(42), query.UserID)

	start = now.AddDate(0, -15, 0)
	query, err = buildAffiliateTrendQuery(AffiliateRecordFilter{StartAt: &start}, "UTC", now)
	require.NoError(t, err)
	require.Equal(t, "month", query.Bucket)

	start = now.AddDate(-9, 0, 0)
	query, err = buildAffiliateTrendQuery(AffiliateRecordFilter{StartAt: &start}, "UTC", now)
	require.NoError(t, err)
	require.Equal(t, "year", query.Bucket)

	end := now.AddDate(0, 0, -1)
	start = now
	_, err = buildAffiliateTrendQuery(AffiliateRecordFilter{StartAt: &start, EndAt: &end}, "UTC", now)
	require.Error(t, err)

	start = now.AddDate(-101, 0, 0)
	_, err = buildAffiliateTrendQuery(AffiliateRecordFilter{StartAt: &start}, "UTC", now)
	require.Error(t, err)
}
