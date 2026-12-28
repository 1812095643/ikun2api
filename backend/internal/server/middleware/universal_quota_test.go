package middleware

import (
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/internal/testutil/subscriptiontest"
)

// Exercise the real quota transaction, including the locked read and pending holds.
func quotaSubscription(t *testing.T, userID int64, expired bool, used, held float64) *service.SubscriptionService {
	t.Helper()
	client, m := subscriptiontest.Client(t)
	start := time.Now()
	after := used
	if expired {
		start = start.Add(-48 * time.Hour)
		after = 0
	}
	m.ExpectBegin()
	m.ExpectQuery("SELECT pg_advisory_xact_lock").WithArgs(fmt.Sprintf("universal-subscription:%d", userID)).WillReturnRows(sqlmock.NewRows([]string{"lock"}))
	m.ExpectQuery("FROM universal_subscriptions .*FOR UPDATE").WithArgs(userID, sqlmock.AnyArg()).WillReturnRows(subscriptiontest.ActiveRows(userID, start, used))
	m.ExpectExec("UPDATE universal_subscriptions SET daily_window_start").WithArgs(55, sqlmock.AnyArg(), start, start, after, used, used).WillReturnResult(sqlmock.NewResult(0, 1))
	subscriptiontest.ExpectHolds(m, held)
	if after+held >= 10 {
		m.ExpectRollback()
	} else {
		m.ExpectCommit()
	}
	svc := service.NewSubscriptionService(nil, nil, nil, client, &config.Config{RunMode: config.RunModeStandard})
	t.Cleanup(svc.Stop)
	return svc
}
