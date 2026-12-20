package repository

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRedeemCodeDeleteKeepsRedeemedCodes(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewRedeemCodeRepository(dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db))))

	mock.ExpectExec(`DELETE FROM "redeem_codes" WHERE "redeem_codes"\."id" = \$1 AND "redeem_codes"\."status" <> \$2`).
		WithArgs(int64(42), service.StatusUsed).
		WillReturnResult(sqlmock.NewResult(0, 0))

	require.ErrorIs(t, repo.Delete(context.Background(), 42), service.ErrRedeemCodeNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}
