//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestGetOutstandingReceivableScopesByUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(`SELECT COALESCE\(SUM\(CASE WHEN kind IN \('credit','manual_credit'\) THEN amount ELSE -amount END\),0\)::text FROM admin_receivable_entries WHERE user_id=\$1`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"outstanding"}).AddRow("12.75000000"))

	repo := &userRepository{sql: db}
	outstanding, err := repo.GetOutstandingReceivable(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, "12.75000000", outstanding)
	require.NoError(t, mock.ExpectationsWereMet())
}
