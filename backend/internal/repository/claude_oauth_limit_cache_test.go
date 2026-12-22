package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestClaudeOAuthSharedLimitCache(t *testing.T) {
	ctx := context.Background()
	db := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: db.Addr()})
	defer rdb.Close()
	a, b := &tempUnschedCache{rdb: rdb}, &tempUnschedCache{rdb: rdb}
	now := time.Now()
	hit := func(cache *tempUnschedCache, id int64, request string, after time.Duration, expected int) {
		t.Helper()
		db.SetTime(now.Add(after))
		count, err := cache.RecordClaudeOAuth429(ctx, id, request, 5*time.Minute)
		require.NoError(t, err)
		require.Equal(t, expected, count)
	}
	hit(a, 1, "a", 0, 1)
	hit(b, 1, "a", time.Minute, 0)
	hit(b, 2, "a", time.Minute, 1)
	hit(b, 1, "b", 4*time.Minute, 2)
	hit(a, 1, "c", 5*time.Minute, 2)
	hit(a, 1, "d", 10*time.Minute, 1)
	require.NoError(t, a.PauseClaudeFable51(ctx, 30*time.Minute))
	ttl, err := b.ClaudeFable51PauseTTL(ctx)
	require.NoError(t, err)
	require.Equal(t, 30*time.Minute, ttl)
	db.FastForward(30 * time.Minute)
	ttl, err = b.ClaudeFable51PauseTTL(ctx)
	require.NoError(t, err)
	require.LessOrEqual(t, ttl, time.Duration(0))
}
