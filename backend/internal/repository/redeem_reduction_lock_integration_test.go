//go:build integration

package repository

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

type lockedReductionReadRepo struct {
	service.UserSubscriptionRepository
	codes     *legacyReductionCodes
	lockReads atomic.Int32
}

// 旧订阅在读取兑换码后即被拒绝，必须在这个位置同步并发请求。
type legacyReductionCodes struct {
	service.RedeemCodeRepository
	afterRead func()
}

func (r *legacyReductionCodes) GetByCode(ctx context.Context, code string) (*service.RedeemCode, error) {
	row, err := r.RedeemCodeRepository.GetByCode(ctx, code)
	if err == nil && r.afterRead != nil {
		r.afterRead()
	}
	return row, err
}

func (r *legacyReductionCodes) requireUnused(t *testing.T, code string) {
	t.Helper()
	row, err := r.RedeemCodeRepository.GetByCode(context.Background(), code)
	require.NoError(t, err)
	require.Equal(t, service.StatusUnused, row.Status)
	require.Nil(t, row.UsedBy)
	require.Nil(t, row.UsedAt)
}

func (r *lockedReductionReadRepo) GetByIDForUpdate(ctx context.Context, id int64) (*service.UserSubscription, error) {
	r.lockReads.Add(1)
	return r.UserSubscriptionRepository.GetByIDForUpdate(ctx, id)
}
func newReductionLockFixture(t *testing.T, name string) (*service.RedeemService, *lockedReductionReadRepo, *service.UserSubscription, int64, []string) {
	t.Helper()
	ctx := context.Background()
	client := testEntClient(t)
	user, err := client.User.Create().SetEmail(name + "@example.com").SetPasswordHash("test").Save(ctx)
	require.NoError(t, err)
	group, err := client.Group.Create().SetName(name).Save(ctx)
	require.NoError(t, err)
	// Redemption commits its own transaction; remove fixtures explicitly so
	// repository list/count tests cannot observe this test's subscriptions.
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), `DELETE FROM redeem_codes WHERE group_id=$1`, group.ID)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(context.Background(), `DELETE FROM user_subscriptions WHERE user_id=$1`, user.ID)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(context.Background(), `DELETE FROM groups WHERE id=$1`, group.ID)
		require.NoError(t, err)
		_, err = integrationDB.ExecContext(context.Background(), `DELETE FROM users WHERE id=$1`, user.ID)
		require.NoError(t, err)
	})
	now := time.Now().UTC().Truncate(time.Microsecond)
	sub, err := client.UserSubscription.Create().SetUserID(user.ID).SetGroupID(group.ID).SetStartsAt(now.Add(-time.Hour)).SetExpiresAt(now.AddDate(0, 0, 10)).SetStatus(service.SubscriptionStatusActive).SetNotes("initial").Save(ctx)
	require.NoError(t, err)
	codes := &legacyReductionCodes{RedeemCodeRepository: NewRedeemCodeRepository(client)}
	repo := &lockedReductionReadRepo{UserSubscriptionRepository: NewUserSubscriptionRepository(client), codes: codes}
	values := []string{name + "-first", name + "-second"}
	for _, value := range values {
		require.NoError(t, codes.Create(ctx, &service.RedeemCode{Code: value, Type: service.RedeemTypeSubscription, Status: service.StatusUnused, ValidityDays: -1, GroupID: &group.ID}))
	}
	subscriptions := service.NewSubscriptionService(nil, repo, nil, client, nil)
	redeem := service.NewRedeemService(codes, NewUserRepository(client, integrationDB), subscriptions, nil, nil, client, nil, nil)
	return redeem, repo, userSubscriptionEntityToService(sub), user.ID, values
}
func TestRedeemReductionRetiredCodePreservesRenewal(t *testing.T) {
	redeem, repo, sub, userID, codes := newReductionLockFixture(t, "reduction-renewal")
	renewed := sub.ExpiresAt.AddDate(0, 0, 10)
	repo.codes.afterRead = func() {
		require.NoError(t, repo.ExtendExpiry(context.Background(), sub.ID, renewed))
		require.NoError(t, repo.UpdateNotes(context.Background(), sub.ID, "renewal"))
	}
	_, err := redeem.RedeemForAdminFulfillment(context.Background(), userID, codes[0])
	require.ErrorIs(t, err, service.ErrLegacySubscriptionRetired)
	got, err := repo.GetByID(context.Background(), sub.ID)
	require.NoError(t, err)
	require.True(t, renewed.Equal(got.ExpiresAt))
	require.Equal(t, "renewal", got.Notes)
	require.Zero(t, repo.lockReads.Load())
	repo.codes.requireUnused(t, codes[0])
}

func TestRedeemConcurrentReductionsRejectBothRetiredCodes(t *testing.T) {
	redeem, repo, sub, userID, codes := newReductionLockFixture(t, "reduction-concurrent")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	repo.codes.afterRead = func() {
		ready <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	results := make(chan error, 2)
	for _, code := range codes {
		go func(code string) { _, err := redeem.RedeemForAdminFulfillment(ctx, userID, code); results <- err }(code)
	}
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("both deductions did not reach the read barrier")
		}
	}
	close(release)
	for range 2 {
		select {
		case err := <-results:
			require.ErrorIs(t, err, service.ErrLegacySubscriptionRetired)
		case <-ctx.Done():
			t.Fatal("deductions did not finish")
		}
	}
	got, err := repo.GetByID(ctx, sub.ID)
	require.NoError(t, err)
	require.True(t, sub.ExpiresAt.Equal(got.ExpiresAt))
	require.Equal(t, sub.Notes, got.Notes)
	for _, code := range codes {
		repo.codes.requireUnused(t, code)
	}
	require.Zero(t, repo.lockReads.Load())
}
