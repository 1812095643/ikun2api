package repository

import (
	"context"
	"math"
	"strconv"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyRepositoryConcurrencyLimitRoundTrip(t *testing.T) {
	for _, limit := range []int{0, 7, math.MaxInt32} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			repo, client := newAPIKeyRepoSQLite(t)
			ctx := context.Background()
			user := mustCreateAPIKeyRepoUser(t, ctx, client, "key-limit@test.com")
			key := &service.APIKey{
				UserID: user.ID, Key: "sk-key-limit", Name: "limited", Status: service.StatusActive,
				ConcurrencyLimit: limit,
			}
			require.NoError(t, repo.Create(ctx, key))
			byID, err := repo.GetByID(ctx, key.ID)
			require.NoError(t, err)
			require.Equal(t, limit, byID.ConcurrencyLimit)
			byKey, err := repo.GetByKey(ctx, key.Key)
			require.NoError(t, err)
			require.Equal(t, limit, byKey.ConcurrencyLimit)
			auth, err := repo.GetByKeyForAuth(ctx, key.Key)
			require.NoError(t, err)
			require.Equal(t, limit, auth.ConcurrencyLimit)
			keys, _, err := repo.ListByUserID(ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, service.APIKeyListFilters{})
			require.NoError(t, err)
			require.Len(t, keys, 1)
			require.Equal(t, limit, keys[0].ConcurrencyLimit)
		})
	}
}

func TestAPIKeyRepositoryConcurrencyLimitIndependentUpdates(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "key-limit-update@test.com")
	key := &service.APIKey{
		UserID: user.ID, Key: "sk-key-limit-update", Name: "before", Status: service.StatusActive,
		ConcurrencyLimit: 7, Quota: 100, RateLimit5h: 100,
	}
	require.NoError(t, repo.Create(ctx, key))
	stale, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)

	_, err = repo.IncrementQuotaUsed(ctx, key.ID, 30)
	require.NoError(t, err)
	_, err = client.APIKey.UpdateOneID(key.ID).AddUsage5h(42).AddUsage1d(42).AddUsage7d(42).Save(ctx)
	require.NoError(t, err)
	key.ConcurrencyLimit = 12
	require.NoError(t, repo.Update(ctx, key, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	stale.Name = "renamed"
	require.NoError(t, repo.Update(ctx, stale, service.APIKeyUpdateFields{Name: true}))

	got, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, "renamed", got.Name)
	require.Equal(t, 12, got.ConcurrencyLimit, "stale unrelated updates must not overwrite the limit")
	require.Equal(t, 30.0, got.QuotaUsed)
	require.Equal(t, 42.0, got.Usage5h)
	require.Equal(t, 42.0, got.Usage1d)
	require.Equal(t, 42.0, got.Usage7d)

	stale.ConcurrencyLimit = 0
	require.NoError(t, repo.Update(ctx, stale, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	got, err = repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Zero(t, got.ConcurrencyLimit, "explicit zero removes the limit")
	require.Equal(t, 30.0, got.QuotaUsed)
	require.Equal(t, 42.0, got.Usage5h)
}

func TestAPIKeyRepositoryConcurrencyLimitDefaultAndValidation(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "key-limit-default@test.com")
	entity, err := client.APIKey.Create().SetUserID(user.ID).SetKey("sk-key-default").SetName("default").Save(ctx)
	require.NoError(t, err)
	require.Zero(t, entity.ConcurrencyLimit)

	limits := []int{-1}
	if strconv.IntSize > 32 {
		overflow := int64(math.MaxInt32) + 1
		limits = append(limits, int(overflow))
	}
	for _, limit := range limits {
		key := &service.APIKey{
			UserID: user.ID, Key: "sk-key-invalid", Name: "invalid", Status: service.StatusActive,
			ConcurrencyLimit: limit,
		}
		require.Error(t, repo.Create(ctx, key))
		key.ID = entity.ID
		require.Error(t, repo.Update(ctx, key, service.APIKeyUpdateFields{ConcurrencyLimit: true}))
	}
	got, err := repo.GetByID(ctx, entity.ID)
	require.NoError(t, err)
	require.Zero(t, got.ConcurrencyLimit)
}
