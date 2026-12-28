package handler

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	middleware2 "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

type wsTurnKeyRepo struct {
	service.APIKeyRepository
	key *service.APIKey
}

func (r *wsTurnKeyRepo) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if key != r.key.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	copy := *r.key
	return &copy, nil
}

type pendingKeyCache struct {
	helperConcurrencyCacheStub
	blocked                     string
	availableAt                 time.Time
	admitted, released, renewed int
}

func (s *pendingKeyCache) AcquireLimitedRequest(_ context.Context, _ int64, _ int, _ int64, _ int, _ string) (string, error) {
	if time.Now().Before(s.availableAt) {
		return s.blocked, nil
	}
	s.admitted++
	return "", nil
}

func (s *pendingKeyCache) RefreshLimitedRequest(context.Context, int64, int64, string) (bool, error) {
	s.renewed++
	return true, nil
}

func (s *pendingKeyCache) ReleaseLimitedRequest(context.Context, int64, int64, string) error {
	s.released++
	return nil
}

func TestAPIKeyConcurrencyPending(t *testing.T) {
	for _, ws := range []bool{false, true} {
		for _, available := range []time.Duration{29 * time.Second, 31 * time.Second} {
			name := map[bool]string{true: "websocket", false: "stream"}[ws] + "/" + available.String()
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					start := time.Now()
					cache := &pendingKeyCache{blocked: "api_key", availableAt: start.Add(available)}
					h := NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatComment, time.Second)
					key := &service.APIKey{ID: 77, ConcurrencyLimit: 1}
					c, rec := newHelperTestContext(http.MethodPost, "/v1/responses")
					c.Set(string(middleware2.ContextKeyAPIKey), key)
					var release func()
					var err error
					var acquired, streaming bool
					if ws {
						release, acquired, err = h.TryAcquireUserSlotForAPIKey(c.Request.Context(), 202, 3, key)
						require.NoError(t, err)
					} else {
						release, err = h.AcquireUserSlotWithWait(c, 202, 3, true, &streaming)
						acquired = err == nil
						require.False(t, streaming)
						require.False(t, c.Writer.Written())
					}
					require.Zero(t, cache.waitIncrementCalls)
					if available > 30*time.Second {
						require.False(t, acquired)
						require.Nil(t, release)
						require.Equal(t, 30*time.Second, time.Since(start))
						require.Zero(t, cache.admitted)
						if !ws {
							(&OpenAIGatewayHandler{}).handleConcurrencyError(c, err, "user", streaming)
							require.Equal(t, http.StatusTooManyRequests, rec.Code)
							require.Contains(t, rec.Body.String(), "api_key")
						}
						return
					}
					require.NoError(t, err)
					require.True(t, acquired)
					require.GreaterOrEqual(t, time.Since(start), available)
					require.Less(t, time.Since(start), 30*time.Second)
					require.Equal(t, 1, cache.admitted)
					require.Zero(t, cache.apiKeyTrackCalls)
					ctx, cancel := context.WithCancel(c.Request.Context())
					done := wrapReleaseOnDone(ctx, release)
					time.Sleep(65 * time.Second)
					synctest.Wait()
					require.Equal(t, 3, cache.renewed)
					cancel()
					synctest.Wait()
					require.Equal(t, 1, cache.released)
					done()
					require.Equal(t, 1, cache.released)
				})
			})
		}
	}
}

func TestAPIKeyConcurrencyClientCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := &pendingKeyCache{blocked: "api_key", availableAt: time.Now().Add(time.Minute)}
		h := NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, 0)
		ctx, cancel := context.WithCancel(context.Background())
		start := time.Now()
		time.AfterFunc(time.Second, cancel)
		release, err := h.waitForLimitedRequest(ctx, 202, 3, &service.APIKey{ID: 77, ConcurrencyLimit: 1}, 30*time.Second)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, release)
		require.Equal(t, time.Second, time.Since(start))
		require.Zero(t, cache.admitted)
	})
}

func TestAPIKeyConcurrencyUserQueueAndMissingCache(t *testing.T) {
	key := &service.APIKey{ID: 77, ConcurrencyLimit: 1}
	ctx := context.Background()
	cache := &pendingKeyCache{blocked: "user", availableAt: time.Now().Add(time.Minute)}
	h := NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, 0)
	_, err := h.waitForLimitedRequest(ctx, 202, 3, key, time.Second)
	var full *WaitQueueFullError
	require.ErrorAs(t, err, &full)
	require.Equal(t, "user", full.SlotType)
	h = NewConcurrencyHelper(service.NewConcurrencyService(&helperConcurrencyCacheStub{}), SSEPingFormatNone, 0)
	release, err := h.waitForLimitedRequest(ctx, 202, 3, key, time.Second)
	require.Error(t, err)
	require.False(t, errors.Is(err, context.DeadlineExceeded))
	require.Nil(t, release)
	status, _, _, _ := concurrencyErrorResponse(err, "api_key")
	require.Equal(t, http.StatusServiceUnavailable, status)
}
