//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type progressSnapshotRepo struct {
	service.UserSubscriptionRepository
	rows    []service.UserSubscription
	lookups int
	userID  int64
}

type progressGroupRepo struct {
	service.GroupRepository
	group *service.Group
}

func (r progressGroupRepo) GetByID(_ context.Context, id int64) (*service.Group, error) {
	if id != r.group.ID {
		return nil, service.ErrGroupNotFound
	}
	return r.group, nil
}

func (r *progressSnapshotRepo) ListActiveByUserID(_ context.Context, id int64) ([]service.UserSubscription, error) {
	r.userID = id
	return append([]service.UserSubscription(nil), r.rows...), nil
}

func (r *progressSnapshotRepo) GetByID(_ context.Context, id int64) (*service.UserSubscription, error) {
	r.lookups++
	for i := range r.rows {
		if r.rows[i].ID == id {
			return &r.rows[i], nil
		}
	}
	return nil, service.ErrSubscriptionNotFound
}

func TestSubscriptionProgressUsesCurrentWindows(t *testing.T) {
	now := time.Now()
	expired := now.Add(-32 * 24 * time.Hour)
	limit := 10.0
	group := &service.Group{ID: 4, Name: "Test plan", DailyLimitUSD: &limit, WeeklyLimitUSD: &limit, MonthlyLimitUSD: &limit}
	original := service.UserSubscription{
		ID: 1, UserID: 23, GroupID: group.ID, Group: group, Status: service.SubscriptionStatusActive,
		StartsAt: now.Add(-40 * 24 * time.Hour), ExpiresAt: now.Add(35 * 24 * time.Hour),
		DailyWindowStart: &expired, DailyUsageUSD: 10,
		WeeklyWindowStart: &expired, WeeklyUsageUSD: 9,
		MonthlyWindowStart: &expired, MonthlyUsageUSD: 8,
	}
	active := original
	active.ID = 2
	active.WeeklyWindowStart = &now
	active.MonthlyWindowStart = &now
	dayPass := original
	dayPass.ID = 3
	dayPass.StartsAt = timezone.StartOfDay(now).Add(-time.Second)
	dayPass.ExpiresAt = dayPass.StartsAt.AddDate(0, 0, 1)
	dayPass.DailyWindowStart = &dayPass.StartsAt
	dayPass.WeeklyWindowStart = nil
	dayPass.MonthlyWindowStart = nil
	repo := &progressSnapshotRepo{rows: []service.UserSubscription{original, active, dayPass}}
	svc := service.NewSubscriptionService(progressGroupRepo{group: group}, repo, nil, nil, nil)
	t.Cleanup(svc.Stop)

	t.Run("user list reuses the normalized rows", func(t *testing.T) {
		repo.lookups = 0
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions/progress", nil)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 23})
		NewSubscriptionHandler(svc).GetProgress(c)
		require.Equal(t, http.StatusOK, rec.Code)
		var result struct {
			Data []SubscriptionProgressInfo `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		// 旧的分组订阅入口已归档；通过服务层验证窗口归一化，不重新开放旧权益。
		require.Empty(t, result.Data)
		require.Equal(t, "true", rec.Header().Get("Deprecation"))
		require.Contains(t, rec.Header().Get("Link"), "/subscriptions/universal")
		rows, err := svc.ListActiveUserSubscriptions(t.Context(), 23)
		require.NoError(t, err)
		require.Len(t, rows, 3)
		require.EqualValues(t, 23, repo.userID)
		require.Zero(t, rows[0].DailyUsageUSD)
		progress := make([]*service.SubscriptionProgress, len(rows))
		for i := range rows {
			progress[i], err = svc.ProgressForSubscription(t.Context(), &rows[i])
			require.NoError(t, err)
		}
		require.Nil(t, progress[0].Daily)
		require.Nil(t, progress[0].Weekly)
		require.Nil(t, progress[0].Monthly)
		require.Nil(t, progress[1].Daily)
		require.NotNil(t, progress[1].Weekly)
		require.NotNil(t, progress[1].Monthly)
		require.Equal(t, 9.0, progress[1].Weekly.UsedUSD)
		require.Equal(t, 8.0, progress[1].Monthly.UsedUSD)
		require.NotNil(t, progress[2].Daily)
		require.Equal(t, 10.0, progress[2].Daily.UsedUSD)
		require.Zero(t, repo.lookups, "the list already includes each group")
	})

	t.Run("single and batch progress agree without mutating stored usage", func(t *testing.T) {
		row, err := svc.GetSubscriptionProgress(t.Context(), original.ID)
		require.NoError(t, err)
		require.Nil(t, row.Daily)
		require.Nil(t, row.Weekly)
		require.Nil(t, row.Monthly)
		batch, err := svc.GetUserSubscriptionsWithProgress(t.Context(), 23)
		require.NoError(t, err)
		require.Len(t, batch, 3)
		require.Equal(t, *row, batch[0])
		require.Equal(t, original, repo.rows[0])
	})

	t.Run("missing group falls back without reloading the subscription", func(t *testing.T) {
		repo.lookups = 0
		sub := active
		sub.Group = nil
		sub.DailyWindowStart = nil
		sub.DailyUsageUSD = 0
		progress, err := svc.ProgressForSubscription(t.Context(), &sub)
		require.NoError(t, err)
		require.Equal(t, group.Name, progress.GroupName)
		require.Nil(t, progress.Daily)
		require.Zero(t, repo.lookups)
	})
}
