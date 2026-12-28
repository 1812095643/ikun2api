// Package subscriptiontest supplies isolated database fixtures for API tests.
package subscriptiontest

import (
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/stretchr/testify/require"
)

func Client(t *testing.T) (*dbent.Client, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { assertErr := m.ExpectationsWereMet(); _ = client.Close(); require.NoError(t, assertErr) })
	return client, m
}

// ActiveRows returns a plan with a daily limit of $10 and a weekly window anchored at start.
func ActiveRows(userID int64, start time.Time, used float64) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "user_id", "plan_id", "order_id", "name", "starts_at", "expires_at", "status", "total_credit_usd", "daily_limit_usd", "weekly_limit_usd", "monthly_limit_usd", "total_used_usd", "daily_used_usd", "weekly_used_usd", "monthly_used_usd", "daily_window_start", "weekly_window_start", "monthly_window_start", "notes", "version", "created_at"}).
		AddRow(55, userID, nil, nil, "Weekly plan", start, start.AddDate(0, 1, 0), "active", 100, 10, 60, nil, used, used, used, used, start, start, start, "", 1, start)
}

func ExpectHolds(m sqlmock.Sqlmock, held float64) {
	m.ExpectQuery("FROM universal_subscription_holds").WithArgs(55, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"total", "day", "week", "month"}).AddRow(held, held, held, held))
}
