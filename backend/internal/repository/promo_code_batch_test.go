package repository

import (
	"context"
	"regexp"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/MACOS-DO/sub4api/ent"
	_ "github.com/MACOS-DO/sub4api/ent/runtime"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPromoCodeBatchUpdateOnlyWritesSelectedFields(t *testing.T) {
	for _, test := range []struct {
		name     string
		affected int64
	}{
		{name: "全部存在则保存", affected: 2},
		{name: "有优惠码被删除则全部回滚", affected: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			svc := service.NewPromoService(NewPromoCodeRepository(client), nil, nil, client, nil)
			notes := ""

			mock.ExpectBegin()
			mock.ExpectExec(regexp.QuoteMeta(`UPDATE "promo_codes" SET "notes" = $1, "updated_at" = $2 WHERE "promo_codes"."id" IN ($3, $4)`)).
				WithArgs(notes, sqlmock.AnyArg(), int64(12), int64(24)).
				WillReturnResult(sqlmock.NewResult(0, test.affected))
			if test.affected == 2 {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			updated, err := svc.BatchUpdate(context.Background(), []int64{12, 24, 12}, &service.UpdatePromoCodeInput{Notes: &notes})
			if test.affected == 2 {
				require.NoError(t, err)
				require.Equal(t, 2, updated)
			} else {
				require.ErrorIs(t, err, service.ErrPromoCodeNotFound)
				require.Zero(t, updated)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
