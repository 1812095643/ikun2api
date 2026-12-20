//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateFirstRechargeReservationAndReversal(t *testing.T) {
	tx := testEntTx(t)
	ctx := dbent.NewTxContext(context.Background(), tx)
	client := tx.Client()
	repo := NewAffiliateRepository(client, integrationDB).(*affiliateRepository)
	createUser := func(name string) *service.User {
		return mustCreateUser(t, client, &service.User{
			Email:        fmt.Sprintf("fr-%s-%d@example.test", name, time.Now().UnixNano()),
			PasswordHash: "unused", Role: service.RoleUser, Status: service.StatusActive, Balance: 0, Concurrency: 1,
		})
	}
	inviter, invitee := createUser("source"), createUser("join")
	grant := service.AffiliateFirstRechargeGrant{
		AffiliateFirstRechargeOffer: service.AffiliateFirstRechargeOffer{PayPercent: 90, MaxDiscountUSD: 10},
		InviterID:                   inviter.ID, RebateAfterFirst: false,
	}
	bound, err := repo.BindInviterWithFirstRecharge(ctx, invitee.ID, grant)
	require.NoError(t, err)
	require.True(t, bound)
	saved, err := repo.GetFirstRecharge(ctx, invitee.ID)
	require.NoError(t, err)
	require.False(t, saved.RebateAfterFirst)
	require.Equal(t, inviter.ID, saved.InviterID)

	createOrder := func(suffix string) *dbent.PaymentOrder {
		order, err := client.PaymentOrder.Create().SetUserID(invitee.ID).SetUserEmail(invitee.Email).SetUserName("").
			SetAmount(100).SetPayAmount(90).SetRechargeCode("FR-test-" + suffix).SetOutTradeNo(fmt.Sprintf("fr-test-%d-%s", invitee.ID, suffix)).
			SetPaymentType("stripe").SetPaymentTradeNo("test").SetOrderType("balance").SetStatus("PENDING").
			SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("").SetSrcHost("").SetFirstRechargeSnapshot(map[string]any{
			"currency": "USD", "currency_digits": 2, "discount_usd": 10,
		}).Save(ctx)
		require.NoError(t, err)
		return order
	}
	first, second := createOrder("one"), createOrder("two")
	ok, err := repo.ReserveFirstRecharge(ctx, invitee.ID, first.ID)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.ReserveFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = repo.ReleaseFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = repo.ReleaseFirstRecharge(ctx, invitee.ID, first.ID)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.ReserveFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.ConsumeFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.ReleaseFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = repo.ConsumeFirstRecharge(ctx, invitee.ID, second.ID)
	require.NoError(t, err)
	require.False(t, ok)

	applied, err := repo.AccrueQuota(ctx, inviter.ID, invitee.ID, 10, 168, &second.ID)
	require.NoError(t, err)
	require.True(t, applied)
	require.NoError(t, repo.ReverseFirstRechargeRebate(ctx, second.ID, 4))
	require.NoError(t, repo.ReverseFirstRechargeRebate(ctx, second.ID, 4))
	summary, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 6.0, summary.AffFrozenQuota)
	require.Equal(t, 6.0, summary.AffHistoryQuota)
	_, err = client.ExecContext(ctx, "UPDATE user_affiliate_ledger SET frozen_until = NOW() - INTERVAL '1 hour' WHERE source_order_id = $1 AND action = 'accrue'", second.ID)
	require.NoError(t, err)
	thawed, err := repo.ThawFrozenQuota(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 6.0, thawed)

	_, err = client.PaymentOrder.UpdateOneID(second.ID).SetStatus("PARTIALLY_REFUNDED").
		SetPaidAt(time.Now()).SetCompletedAt(time.Now()).SetRefundAt(time.Now()).SetRefundAmount(40).Save(ctx)
	require.NoError(t, err)
	stats, err := repo.GetFirstRechargeStats(ctx, service.AffiliateRecordFilter{UserID: inviter.ID})
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Registrations)
	require.Equal(t, int64(1), stats.Paid)
	require.Equal(t, 54.0, stats.NetPaid["USD"])
	require.Equal(t, 6.0, stats.DiscountUSD)
	require.Equal(t, 6.0, stats.RebateUSD)
	day := time.Now().UTC().Truncate(24 * time.Hour)
	trends, err := repo.ListAffiliateTrends(ctx, service.AffiliateTrendQuery{
		StartAt: day, EndAt: day.Add(24*time.Hour - time.Microsecond), Timezone: "UTC", Bucket: "day", UserID: inviter.ID,
	})
	require.NoError(t, err)
	require.Len(t, trends, 1)
	require.Equal(t, int64(1), trends[0].Invitations)
	require.Equal(t, int64(1), trends[0].FirstRecharge)
	require.Equal(t, 6.0, trends[0].NetRebate)

	// 另一笔返利已解冻并转入余额后，退款只挂返利待抵扣，不动普通余额。
	other := createOrder("three")
	_, err = repo.AccrueQuota(ctx, inviter.ID, invitee.ID, 10, 0, &other.ID)
	require.NoError(t, err)
	transferred, balance, err := repo.TransferQuotaToBalance(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 16.0, transferred)
	require.Equal(t, 16.0, balance)
	require.NoError(t, repo.ReverseFirstRechargeRebate(ctx, other.ID, 10))
	summary, err = repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, -10.0, summary.AffQuota)
	balance, err = queryUserBalance(ctx, client, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, 16.0, balance)
}
