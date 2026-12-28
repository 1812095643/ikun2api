//go:build integration

package repository

import (
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/migrations"
)

func (s *APIKeyRepoSuite) TestConcurrencyLimitMigrationAndInvalidation() {
	migration, err := migrations.FS.ReadFile("326_api_key_concurrency_limit.sql")
	s.Require().NoError(err)
	for range 2 {
		_, err = s.client.ExecContext(s.ctx, string(migration))
		s.Require().NoError(err, "migration must be idempotent")
	}

	user := s.mustCreateUser("key-limit-migration@test.com")
	const credential = "sk-key-limit-migration"
	_, err = s.client.ExecContext(s.ctx,
		"INSERT INTO api_keys (user_id, key, name, status) VALUES ($1, $2, 'limit migration', 'active')",
		user.ID, credential)
	s.Require().NoError(err)
	key, err := s.repo.GetByKey(s.ctx, credential)
	s.Require().NoError(err)
	s.Require().Zero(key.ConcurrencyLimit, "legacy inserts without a limit must stay unlimited")

	countInvalidations := func() int {
		rows, queryErr := s.client.QueryContext(s.ctx,
			"SELECT COUNT(*) FROM auth_cache_invalidation_outbox WHERE cache_key = encode(sha256(convert_to($1, 'UTF8')), 'hex')", credential)
		s.Require().NoError(queryErr)
		defer rows.Close()
		s.Require().True(rows.Next())
		var count int
		s.Require().NoError(rows.Scan(&count))
		s.Require().NoError(rows.Err())
		return count
	}
	before := countInvalidations()
	key.ConcurrencyLimit = 7
	s.Require().NoError(s.repo.Update(s.ctx, key, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	s.Require().Equal(before+1, countInvalidations(), "limit changes must invalidate other instances")
	s.Require().NoError(s.repo.Update(s.ctx, key, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	s.Require().Equal(before+1, countInvalidations(), "unchanged limits must not enqueue redundant invalidations")
	key.ConcurrencyLimit = 0
	s.Require().NoError(s.repo.Update(s.ctx, key, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	s.Require().Equal(before+2, countInvalidations(), "removing a limit must invalidate caches too")

	for _, invalid := range []int64{-1, 2147483648} {
		_, err = s.client.ExecContext(s.ctx, "SAVEPOINT key_limit_validation")
		s.Require().NoError(err)
		_, err = s.client.ExecContext(s.ctx, "UPDATE api_keys SET concurrency_limit = $1 WHERE id = $2", invalid, key.ID)
		s.Require().Error(err, "raw SQL must enforce the supported integer range")
		_, err = s.client.ExecContext(s.ctx, "ROLLBACK TO SAVEPOINT key_limit_validation")
		s.Require().NoError(err)
		_, err = s.client.ExecContext(s.ctx, "RELEASE SAVEPOINT key_limit_validation")
		s.Require().NoError(err)
	}
}
