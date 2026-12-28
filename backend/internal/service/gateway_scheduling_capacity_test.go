//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

type gatewayCapacityCache struct {
	mockConcurrencyCache
	acquireErrors map[int64]error
	attempted     []int64
	released      []int64
}

func (c *gatewayCapacityCache) AcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int, requestID string) (bool, error) {
	c.attempted = append(c.attempted, accountID)
	if err := c.acquireErrors[accountID]; err != nil {
		return false, err
	}
	return c.mockConcurrencyCache.AcquireAccountSlot(ctx, accountID, maxConcurrency, requestID)
}

func (c *gatewayCapacityCache) ReleaseAccountSlot(_ context.Context, accountID int64, _ string) error {
	c.released = append(c.released, accountID)
	return nil
}

type gatewayCapacitySessionCache struct {
	SessionLimitCache
	denied     map[int64]bool
	registered []int64
}

func (c *gatewayCapacitySessionCache) RegisterSession(_ context.Context, accountID int64, _ string, _ int, _ time.Duration) (bool, error) {
	c.registered = append(c.registered, accountID)
	return !c.denied[accountID], nil
}

type gatewayCapacityFixture struct {
	svc   *GatewayService
	repo  *mockAccountRepoForPlatform
	cache *mockGatewayCacheForPlatform
	slots *gatewayCapacityCache
	group *Group
}

func newGatewayCapacityFixture(batch bool, routed []int64) *gatewayCapacityFixture {
	group := &Group{
		ID: 71, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true,
		ModelRoutingEnabled: len(routed) > 0,
		ModelRouting:        map[string][]int64{"claude-capacity": routed},
	}
	repo := &mockAccountRepoForPlatform{accountsByID: make(map[int64]*Account)}
	for id := int64(1); id <= 3; id++ {
		repo.accounts = append(repo.accounts, Account{
			ID: id, Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
			Priority: int(id), Status: StatusActive, Schedulable: true, Concurrency: 1,
			AccountGroups: []AccountGroup{{GroupID: group.ID}},
		})
	}
	for i := range repo.accounts {
		repo.accountsByID[repo.accounts[i].ID] = &repo.accounts[i]
	}
	cache := &mockGatewayCacheForPlatform{sessionBindings: map[string]int64{"capacity": 1}}
	slots := &gatewayCapacityCache{mockConcurrencyCache: mockConcurrencyCache{
		acquireResults: map[int64]bool{1: false},
		waitCounts:     map[int64]int{1: 0},
	}}
	cfg := testConfig()
	cfg.Gateway.Scheduling.LoadBatchEnabled = batch
	cfg.Gateway.Scheduling.StickySessionMaxWaiting = 2
	cfg.Gateway.Scheduling.StickySessionWaitTimeout = 7 * time.Second
	cfg.Gateway.Scheduling.FallbackMaxWaiting = 4
	cfg.Gateway.Scheduling.FallbackWaitTimeout = 3 * time.Second
	svc := &GatewayService{
		accountRepo: repo, cache: cache, cfg: cfg,
		groupRepo:          &mockGroupRepoForGateway{groups: map[int64]*Group{group.ID: group}},
		concurrencyService: NewConcurrencyService(slots),
	}
	return &gatewayCapacityFixture{svc: svc, repo: repo, cache: cache, slots: slots, group: group}
}

func TestGatewayCapacityPrefersImmediateSlotAndRebinds(t *testing.T) {
	for _, tc := range []struct {
		name       string
		batch      bool
		routed     []int64
		queueFull  bool
		acquireErr bool
		batchErr   bool
		forced     bool
		want       int64
	}{
		{name: "batch_empty_sticky_queue", batch: true, want: 2},
		{name: "batch_full_sticky_queue", batch: true, queueFull: true, want: 2},
		{name: "batch_routed_sticky", batch: true, routed: []int64{1, 2}, want: 2},
		{name: "batch_routed_acquire_race_uses_general_pool", batch: true, routed: []int64{1}, want: 2},
		{name: "batch_acquire_error", batch: true, acquireErr: true, want: 2},
		{name: "batch_load_query_error", batch: true, batchErr: true, want: 2},
		{name: "legacy_empty_sticky_queue", want: 2},
		{name: "legacy_full_sticky_queue", queueFull: true, want: 2},
		{name: "legacy_routed_sticky", routed: []int64{1, 2}, want: 2},
		{name: "legacy_routed_acquire_race_uses_general_pool", routed: []int64{1}, want: 2},
		{name: "legacy_acquire_error", acquireErr: true, want: 2},
		{name: "batch_forced_platform_routed", batch: true, routed: []int64{1, 2}, forced: true, want: 2},
		{name: "legacy_forced_platform_routed", routed: []int64{1, 2}, forced: true, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGatewayCapacityFixture(tc.batch, tc.routed)
			if tc.queueFull {
				f.slots.waitCounts[1] = f.svc.cfg.Gateway.Scheduling.StickySessionMaxWaiting
			}
			if tc.acquireErr {
				f.slots.acquireErrors = map[int64]error{1: errors.New("account slot unavailable")}
			}
			if tc.batchErr {
				f.slots.loadBatchErr = errors.New("load snapshot unavailable")
			}
			ctx := context.Background()
			if tc.forced {
				ctx = context.WithValue(ctx, ctxkey.ForcePlatform, PlatformAnthropic)
			}
			result, err := f.svc.SelectAccountWithLoadAwareness(ctx, &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
			require.NoError(t, err)
			require.True(t, result.Acquired)
			require.Nil(t, result.WaitPlan)
			require.Equal(t, tc.want, result.Account.ID)
			require.Equal(t, tc.want, f.cache.sessionBindings["capacity"])
			result.ReleaseFunc()

			// Recovery of the old account must not pull the next ordinary turn back.
			f.slots.acquireResults[1] = true
			f.slots.acquireErrors = nil
			// A configured model route still takes precedence over session affinity.
			if len(tc.routed) == 0 || containsInt64(tc.routed, tc.want) {
				next, err := f.svc.SelectAccountWithLoadAwareness(ctx, &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
				require.NoError(t, err)
				require.True(t, next.Acquired)
				require.Equal(t, tc.want, next.Account.ID)
				next.ReleaseFunc()
			}
		})
	}
}

func TestGatewayCapacityAllBusyReturnsBoundedWait(t *testing.T) {
	for _, batch := range []bool{false, true} {
		for _, routed := range []bool{false, true} {
			for _, queueFull := range []bool{false, true} {
				t.Run(fmt.Sprintf("batch_%v_routed_%v_queue_full_%v", batch, routed, queueFull), func(t *testing.T) {
					var route []int64
					if routed {
						route = []int64{1, 2}
					}
					f := newGatewayCapacityFixture(batch, route)
					f.slots.acquireResults = map[int64]bool{1: false, 2: false, 3: false}
					f.slots.loadMap = map[int64]*AccountLoadInfo{
						1: {AccountID: 1, LoadRate: 100},
						2: {AccountID: 2, LoadRate: 100},
						3: {AccountID: 3, LoadRate: 100},
					}
					if queueFull {
						f.slots.waitCounts[1] = f.svc.cfg.Gateway.Scheduling.StickySessionMaxWaiting
					}
					result, err := f.svc.SelectAccountWithLoadAwareness(context.Background(), &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
					require.NoError(t, err)
					require.False(t, result.Acquired)
					require.Nil(t, result.ReleaseFunc)
					require.NotNil(t, result.WaitPlan)
					require.Equal(t, int64(1), result.Account.ID)
					require.Equal(t, result.Account.ID, result.WaitPlan.AccountID)
					require.Equal(t, result.Account.Concurrency, result.WaitPlan.MaxConcurrency)
					cfg := f.svc.cfg.Gateway.Scheduling
					if queueFull {
						require.Equal(t, cfg.FallbackWaitTimeout, result.WaitPlan.Timeout)
						require.Equal(t, cfg.FallbackMaxWaiting, result.WaitPlan.MaxWaiting)
					} else {
						require.Equal(t, cfg.StickySessionWaitTimeout, result.WaitPlan.Timeout)
						require.Equal(t, cfg.StickySessionMaxWaiting, result.WaitPlan.MaxWaiting)
					}
					require.Equal(t, result.Account.ID, f.cache.sessionBindings["capacity"])
				})
			}
		}
	}
}

func TestGatewayCapacityRoutedAcquireRaceAllBusy(t *testing.T) {
	for _, queueFull := range []bool{false, true} {
		t.Run(fmt.Sprintf("queue_full_%v", queueFull), func(t *testing.T) {
			f := newGatewayCapacityFixture(true, []int64{1, 2})
			// Batch load is optimistically zero, but every real acquire loses.
			f.slots.acquireResults = map[int64]bool{1: false, 2: false, 3: false}
			cfg := f.svc.cfg.Gateway.Scheduling
			if queueFull {
				f.slots.waitCounts[1] = cfg.StickySessionMaxWaiting
			}
			result, err := f.svc.SelectAccountWithLoadAwareness(context.Background(), &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
			require.NoError(t, err)
			require.False(t, result.Acquired)
			require.NotNil(t, result.WaitPlan)
			require.Contains(t, f.slots.attempted, int64(3), "the general pool must be tried before returning a routed wait")
			require.Equal(t, int64(1), result.Account.ID)
			if queueFull {
				require.Equal(t, cfg.FallbackWaitTimeout, result.WaitPlan.Timeout)
				require.Equal(t, cfg.FallbackMaxWaiting, result.WaitPlan.MaxWaiting)
			} else {
				require.Equal(t, cfg.StickySessionWaitTimeout, result.WaitPlan.Timeout)
				require.Equal(t, cfg.StickySessionMaxWaiting, result.WaitPlan.MaxWaiting)
			}
		})
	}
}

func TestGatewayCapacityWaitHonorsSessionLimit(t *testing.T) {
	for _, batch := range []bool{false, true} {
		t.Run(fmt.Sprintf("batch_%v", batch), func(t *testing.T) {
			f := newGatewayCapacityFixture(batch, []int64{1, 2, 3})
			for i := range f.repo.accounts {
				f.repo.accounts[i].Type = AccountTypeOAuth
				f.repo.accounts[i].Extra = map[string]any{"max_sessions": 1}
			}
			quota := &gatewayCapacitySessionCache{denied: map[int64]bool{1: true, 2: true}}
			f.svc.sessionLimitCache = quota
			f.slots.acquireResults = map[int64]bool{1: false, 2: false, 3: false}
			result, err := f.svc.SelectAccountWithLoadAwareness(context.Background(), &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
			require.NoError(t, err)
			require.False(t, result.Acquired)
			require.NotNil(t, result.WaitPlan)
			require.Equal(t, int64(3), result.Account.ID)
			require.Equal(t, int64(3), f.cache.sessionBindings["capacity"])
			require.Contains(t, quota.registered, int64(3))

			quota.denied[3] = true
			result, err = f.svc.SelectAccountWithLoadAwareness(context.Background(), &f.group.ID, "capacity", "claude-capacity", nil, "", 0)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, result, "no wait plan may bypass a full session quota")
		})
	}
}

func TestGatewayCapacityFallbackKeepsEligibilityGates(t *testing.T) {
	for _, batch := range []bool{false, true} {
		for _, gate := range []string{"excluded", "model", "platform", "overloaded", "session_limit"} {
			t.Run(fmt.Sprintf("batch_%v_%s", batch, gate), func(t *testing.T) {
				f := newGatewayCapacityFixture(batch, []int64{1, 2, 3})
				var excluded map[int64]struct{}
				switch gate {
				case "excluded":
					excluded = map[int64]struct{}{2: {}}
				case "model":
					f.repo.accounts[1].Credentials = map[string]any{"model_mapping": map[string]any{"different-model": "different-model"}}
				case "platform":
					f.repo.accounts[1].Platform = PlatformOpenAI
				case "overloaded":
					until := time.Now().Add(time.Hour)
					f.repo.accounts[1].OverloadUntil = &until
				case "session_limit":
					for i := range f.repo.accounts {
						f.repo.accounts[i].Type = AccountTypeOAuth
						f.repo.accounts[i].Extra = map[string]any{"max_sessions": 1}
					}
					f.svc.sessionLimitCache = &gatewayCapacitySessionCache{denied: map[int64]bool{2: true}}
				}
				result, err := f.svc.SelectAccountWithLoadAwareness(context.Background(), &f.group.ID, "capacity", "claude-capacity", excluded, "", 0)
				require.NoError(t, err)
				require.True(t, result.Acquired)
				require.Equal(t, int64(3), result.Account.ID)
				require.Equal(t, int64(3), f.cache.sessionBindings["capacity"])
				if gate == "session_limit" {
					require.Contains(t, f.slots.released, int64(2), "session rejection must release the acquired slot")
					quota := f.svc.sessionLimitCache.(*gatewayCapacitySessionCache)
					require.NotContains(t, quota.registered, int64(1), "a deferred wait must not occupy session quota when another account is used")
				} else {
					require.NotContains(t, f.slots.attempted, int64(2))
				}
				result.ReleaseFunc()
			})
		}
	}
}

func TestGatewayCapacityNonBatchRoutedFallbackHonorsChannelRestriction(t *testing.T) {
	for _, forced := range []bool{false, true} {
		t.Run(fmt.Sprintf("forced_platform_%v", forced), func(t *testing.T) {
			f := newLoadAwareRestrictionFixture(t, true, map[string]int64{"capacity": 2}, map[string][]int64{"claude-fable-5-1": {1, 2}})
			f.svc.cfg.Gateway.Scheduling.LoadBatchEnabled = false
			f.svc.cfg.Gateway.Scheduling.StickySessionMaxWaiting = 2
			f.svc.cfg.Gateway.Scheduling.StickySessionWaitTimeout = time.Second
			f.concurrencyCache.acquireResults = map[int64]bool{2: false}
			for i := range f.svc.accountRepo.(*mockAccountRepoForPlatform).accounts {
				f.svc.accountRepo.(*mockAccountRepoForPlatform).accounts[i].AccountGroups = []AccountGroup{{GroupID: f.groupID}}
			}
			ctx := f.ctx
			if forced {
				ctx = context.WithValue(ctx, ctxkey.ForcePlatform, PlatformAnthropic)
			}
			result, err := f.svc.SelectAccountWithLoadAwareness(ctx, &f.groupID, "capacity", "claude-fable-5-1", nil, "", 0)
			require.NoError(t, err)
			require.False(t, result.Acquired)
			require.NotNil(t, result.WaitPlan)
			require.Equal(t, int64(2), result.Account.ID, "an idle but channel-restricted routed account must not receive the request")
			require.Equal(t, int64(2), f.cache.sessionBindings["capacity"])
		})
	}
}
