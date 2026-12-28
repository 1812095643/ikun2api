package repository

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestOpenAIOAuthSessionWindowAndConcurrency(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	sessions := NewSessionLimitCache(client, 5)
	slots := NewConcurrencyCache(client, 15, 900)
	const idle = 10 * time.Minute
	now := time.Unix(1700000000, 0)
	server.SetTime(now)
	count := func(want int) {
		got, err := sessions.GetActiveSessionCountBatch(ctx, []int64{42}, map[int64]time.Duration{42: idle})
		require.NoError(t, err)
		require.Contains(t, got, int64(42))
		require.Equal(t, want, got[42])
	}
	allowed, err := sessions.CanRegisterSession(ctx, 42, "waiting", 5, idle)
	require.NoError(t, err)
	require.True(t, allowed)
	count(0)
	for i := range 5 {
		id := strconv.Itoa(i)
		ok, err := slots.AcquireAccountSlot(ctx, 42, 5, id)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = sessions.RegisterSession(ctx, 42, id, 5, idle)
		require.NoError(t, err)
		require.True(t, ok)
	}
	ok, err := slots.AcquireAccountSlot(ctx, 42, 5, "sixth")
	require.NoError(t, err)
	require.False(t, ok)
	for i := range 5 {
		require.NoError(t, slots.ReleaseAccountSlot(ctx, 42, strconv.Itoa(i)))
	}
	server.SetTime(now.Add(idle - time.Second))
	count(5)
	ok, err = sessions.RegisterSession(ctx, 42, "sixth", 5, idle)
	require.NoError(t, err)
	require.False(t, ok, "all requests ended but all five sessions are still active")
	ok, err = sessions.RegisterSession(ctx, 42, "0", 5, idle)
	require.NoError(t, err)
	require.True(t, ok, "an existing session can continue at capacity")
	ok, err = sessions.CanRegisterSession(ctx, 42, "1", 5, idle)
	require.NoError(t, err)
	require.True(t, ok)
	server.SetTime(now.Add(idle))
	count(1) // Checking 1 did not refresh it; only 0 was refreshed.
	ok, err = sessions.RegisterSession(ctx, 42, "sixth", 5, idle)
	require.NoError(t, err)
	require.True(t, ok)
	count(2)
}
