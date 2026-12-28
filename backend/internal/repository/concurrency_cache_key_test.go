package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyConcurrencyAtomicAdmission(t *testing.T) {
	r := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: r.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := NewConcurrencyCache(client, 15, 900)
	svc := service.NewConcurrencyService(cache)
	ctx := context.Background()
	type result struct {
		release func()
		blocked string
		err     error
	}
	out := make(chan result, 24)
	var group sync.WaitGroup
	for range cap(out) {
		group.Go(func() {
			release, blocked, err := svc.TryAcquireLimitedRequest(ctx, 42, 4, 7, 3)
			out <- result{release, blocked, err}
		})
	}
	group.Wait()
	close(out)
	var held []func()
	for got := range out {
		require.NoError(t, got.err)
		if got.release == nil {
			require.Equal(t, "api_key", got.blocked)
			continue
		}
		held = append(held, got.release)
		defer got.release()
	}
	require.Len(t, held, 3)
	// A full key must not hold capacity for its waiters. A sibling key can
	// still use the last user slot; another user-blocked key counts as idle.
	other, blocked, err := svc.TryAcquireLimitedRequest(ctx, 42, 4, 8, 1)
	require.NoError(t, err)
	require.Empty(t, blocked)
	require.NotNil(t, other)
	defer other()
	_, blocked, err = svc.TryAcquireLimitedRequest(ctx, 42, 4, 9, 1)
	require.NoError(t, err)
	require.Equal(t, "user", blocked)
	counts, err := svc.GetAPIKeyConcurrencyBatch(ctx, []int64{7, 8, 9})
	require.NoError(t, err)
	require.Equal(t, map[int64]int{7: 3, 8: 1, 9: 0}, counts)
	ok, err := cache.AcquireUserSlot(ctx, 42, 4, "unlimited-key")
	require.NoError(t, err)
	require.False(t, ok)
	for _, release := range held {
		release()
	}
	other()
	n, err := cache.GetUserConcurrency(ctx, 42)
	require.NoError(t, err)
	require.Zero(t, n)
	counts, err = svc.GetAPIKeyConcurrencyBatch(ctx, []int64{7, 8})
	require.NoError(t, err)
	require.Equal(t, map[int64]int{7: 0, 8: 0}, counts)
}

func TestAPIKeyConcurrencyIncludesExistingStreamsAndLive(t *testing.T) {
	r := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: r.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := NewConcurrencyCache(client, 15, 900).(*concurrencyCache)
	ctx := context.Background()
	require.NoError(t, cache.TrackAPIKeySlot(ctx, 7, "pre-limit"))
	ok, err := cache.AcquireLiveLease(ctx, 19, 4, 42, 4, 7, "call", false)
	require.NoError(t, err)
	require.True(t, ok)
	blocked, err := cache.AcquireLimitedRequest(ctx, 42, 0, 7, 2, "next")
	require.NoError(t, err)
	require.Equal(t, "api_key", blocked)
	require.NoError(t, cache.ReleaseAPIKeySlot(ctx, 7, "pre-limit"))
	blocked, err = cache.AcquireLimitedRequest(ctx, 42, 0, 7, 2, "next")
	require.NoError(t, err)
	require.Empty(t, blocked)
	n, err := cache.GetUserConcurrency(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.NoError(t, cache.ReleaseLiveLease(ctx, 19, 42, 7, "call"))
	r.FastForward(40 * time.Second)
	ok, err = cache.RefreshLimitedRequest(ctx, 0, 7, "next")
	require.NoError(t, err)
	require.True(t, ok)
	r.FastForward(40 * time.Second)
	blocked, err = cache.AcquireLimitedRequest(ctx, 42, 1, 7, 1, "replacement")
	require.NoError(t, err)
	require.Equal(t, "api_key", blocked)
	r.FastForward(21 * time.Second)
	blocked, err = cache.AcquireLimitedRequest(ctx, 42, 1, 7, 1, "replacement")
	require.NoError(t, err)
	require.Empty(t, blocked)
	ok, err = cache.RefreshLimitedRequest(ctx, 0, 7, "next")
	require.NoError(t, err)
	require.False(t, ok)
}
