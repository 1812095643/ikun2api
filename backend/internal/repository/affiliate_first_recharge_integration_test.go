//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/migrations"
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

func TestAffiliateLegacyRechargeHistory(t *testing.T) {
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

	grant.MaxDiscountUSD = 0
	bound, err := repo.BindInviter(ctx, invitee.ID, inviter.ID)
	require.NoError(t, err)
	require.True(t, bound)
	h, err := repo.RechargeHistory(ctx, invitee.ID)
	require.NoError(t, err)
	require.Equal(t, service.RechargeHistory{InviterID: inviter.ID}, h)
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

	o := createOrder("older")
	h, err = repo.RechargeHistory(ctx, invitee.ID)
	require.NoError(t, err)
	require.False(t, h.Paid)
	require.Equal(t, o.ID, h.PendingID)
	check := func(want bool) {
		t.Helper()
		ok, err := repo.PrepareFirstRecharge(ctx, invitee.ID, grant)
		require.NoError(t, err)
		require.Equal(t, want, ok)
	}
	check(false)
	for _, status := range []string{"CANCELLED", "EXPIRED", "FAILED"} {
		require.NoError(t, o.Update().SetStatus(status).Exec(ctx))
		check(true)
	}
	ok, err := repo.ReserveFirstRecharge(ctx, invitee.ID, o.ID)
	require.NoError(t, err)
	require.True(t, ok)
	check(false)
	ok, err = repo.ReleaseFirstRecharge(ctx, invitee.ID, o.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, o.Update().SetOrderType("subscription").SetStatus("COMPLETED").Exec(ctx))
	check(true)
	for _, status := range []string{"PAID", "RECHARGING", "COMPLETED", "REFUNDED", "PARTIALLY_REFUNDED"} {
		require.NoError(t, o.Update().SetOrderType("balance").SetStatus(status).Exec(ctx))
		h, err = repo.RechargeHistory(ctx, invitee.ID)
		require.NoError(t, err)
		require.True(t, h.Paid)
		check(false)
	}
	require.NoError(t, o.Update().SetStatus("FAILED").SetPaidAt(time.Now()).Exec(ctx))
	check(false)
}

// Reapply just the cutover SQL inside a rolled-back transaction with
// historical data. Neither wallet nor immutable entries may move.
func TestAffiliateRechargeMigrationPreservesHistory(t *testing.T) {
	tx := testEntTx(t)
	ctx := dbent.NewTxContext(context.Background(), tx)
	client := tx.Client()
	repo := NewAffiliateRepository(client, integrationDB)
	newUser := func() *service.User {
		return mustCreateUser(t, client, &service.User{
			Email: fmt.Sprintf("migration-%d@example.test", time.Now().UnixNano()), PasswordHash: "fixture", Role: service.RoleUser, Status: service.StatusActive, Concurrency: 1,
		})
	}
	inviter, invitee := newUser(), newUser()
	ok, err := repo.BindInviter(ctx, invitee.ID, inviter.ID)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, repo.UpdateUserAffCode(ctx, inviter.ID, "KEEPCODE"))
	for _, hours := range []int{0, 168} {
		applied, err := repo.AccrueQuota(ctx, inviter.ID, invitee.ID, 20, hours, nil)
		require.NoError(t, err)
		require.True(t, applied)
	}
	_, err = client.ExecContext(ctx, "UPDATE user_affiliates SET aff_rebate_rate_percent=35 WHERE user_id=$1", inviter.ID)
	require.NoError(t, err)
	before, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	sr := NewSettingRepository(client)
	for _, k := range []string{"affiliate_enabled", "payment_enabled"} {
		require.NoError(t, sr.Set(ctx, k, "true"))
	}
	require.NoError(t, sr.Set(ctx, "affiliate_first_recharge", fmt.Sprintf(`{"enabled":true,"rebate_after_first":true,"all_inviters":false,"inviter_ids":[%d]}`, inviter.ID)))
	_, err = client.ExecContext(ctx, `INSERT INTO payment_provider_instances(provider_key,name,config,enabled,refund_enabled) VALUES ('easypay','fixture','{}',true,false)`)
	require.NoError(t, err)
	data, err := migrations.FS.ReadFile("314_affiliate_recharge_rates.sql")
	require.NoError(t, err)
	_, err = client.ExecContext(ctx, string(data))
	require.NoError(t, err)
	var cleared bool
	require.NoError(t, scanSingleRow(ctx, client, "SELECT aff_rebate_rate_percent IS NULL FROM user_affiliates WHERE user_id=$1", []any{inviter.ID}, &cleared))
	require.True(t, cleared)
	after, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Nil(t, after.First)
	require.Nil(t, after.Repeat)
	user, err := repo.EnsureUserAffiliate(ctx, invitee.ID)
	require.NoError(t, err)
	require.Equal(t, inviter.ID, *user.InviterID)
	total, err := repo.GetAccruedRebateFromInvitee(ctx, inviter.ID, invitee.ID)
	require.NoError(t, err)
	require.Equal(t, 40.0, total)
	cfg, err := service.NewAffiliateService(repo, service.NewSettingService(sr, nil), nil, nil).GetFirstRechargeCampaign(ctx)
	require.NoError(t, err)
	require.True(t, cfg.Enabled)
	require.False(t, cfg.AllInviters)
	require.Equal(t, []int64{inviter.ID}, cfg.InviterIDs)
	require.Equal(t, 90, cfg.PayPercent)
	require.Equal(t, 10.0, cfg.FirstRebatePercent)
	require.Zero(t, cfg.RepeatRebatePercent)
}
