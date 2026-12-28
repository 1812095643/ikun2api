package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestOpenAISessionReservation(t *testing.T) {
	server := miniredis.RunT(t)
	now := time.Unix(1790000000, 0)
	server.SetTime(now)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := NewSessionLimitCache(client, 10)
	ctx := context.Background()
	reserve := func(account int64, id string) func(bool) bool {
		done, err := cache.ReserveOpenAISession(ctx, account, id, 1, 10*time.Minute)
		require.NoError(t, err)
		require.NotNil(t, done)
		return func(success bool) bool { owner, err := done(ctx, success); require.NoError(t, err); return owner }
	}
	count := func(account int64) int {
		n, err := cache.GetActiveSessionCount(ctx, account)
		require.NoError(t, err)
		return n
	}
	first := reserve(1, "one")
	peer := reserve(1, "one")
	require.Zero(t, count(1), "pending attempts should not appear as successful sessions")
	require.False(t, first(false))
	blocked, err := cache.ReserveOpenAISession(ctx, 1, "other", 1, 10*time.Minute)
	require.NoError(t, err)
	require.Nil(t, blocked, "peer still holds the slot")
	require.False(t, peer(false))
	require.True(t, reserve(1, "other")(true), "both failures immediately free the slot")
	server.SetTime(now.Add(9 * time.Minute))
	require.False(t, reserve(1, "other")(false))
	require.Equal(t, 1, count(1))
	server.SetTime(now.Add(10 * time.Minute))
	require.Zero(t, count(1), "failed retry must not renew prior success")
	require.True(t, reserve(1, "one")(true))
	require.False(t, reserve(2, "one")(false))
	require.Equal(t, 1, count(1))
	require.Zero(t, count(2))
	older := reserve(1, "one")
	newer := reserve(2, "one")
	require.True(t, newer(true))
	require.False(t, older(true), "late completion must not steal the session back")
	require.Zero(t, count(1))
	require.Equal(t, 1, count(2))
	require.False(t, newer(false), "duplicate settlement is harmless")
	require.True(t, reserve(1, "another")(true))
	require.Equal(t, 1, count(1))
	require.Equal(t, 1, count(2))
	server.SetTime(now.Add(21 * time.Minute))
	require.Zero(t, count(1))
	require.Zero(t, count(2))
}
