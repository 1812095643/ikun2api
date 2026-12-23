package service

import (
	"context"
	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEasyPayAssistantReviewRequiresExpiredUnpaidFirstOrder(t *testing.T) {
	ctx := context.Background()
	s := &PaymentService{}
	method := payment.TypeEasyPay
	o := &dbent.PaymentOrder{FirstRechargeSnapshot: map[string]any{"inviter_id": "42"}, ProviderKey: &method, OutTradeNo: "order-1", PayAmount: 12.5, Status: OrderStatusPending, ExpiresAt: time.Now().Add(-time.Minute), UpdatedAt: time.Now()}
	v, _, err := s.easyPayReviewSnapshot(ctx, o, "closed_unpaid")
	require.NoError(t, err)
	require.Equal(t, o.OutTradeNo, v.OrderNo)
	require.Equal(t, 12.5, v.Amount)
	require.NotEmpty(t, v.Revision)
	for _, alter := range []func(*dbent.PaymentOrder){
		func(x *dbent.PaymentOrder) { x.FirstRechargeSnapshot = nil },
		func(x *dbent.PaymentOrder) { x.ProviderKey = nil },
		func(x *dbent.PaymentOrder) { x.PaidAt = &x.UpdatedAt },
		func(x *dbent.PaymentOrder) { x.ExpiresAt = time.Now().Add(time.Hour) },
		func(x *dbent.PaymentOrder) { x.PayAmount = 0 },
	} {
		copy := *o
		alter(&copy)
		_, _, err := s.easyPayReviewSnapshot(ctx, &copy, "closed_unpaid")
		require.Error(t, err)
	}
	_, _, err = s.easyPayReviewSnapshot(ctx, o, "refunded")
	require.Error(t, err)
}

func TestFirstRechargeQuoteCapsAndFreezesAmount(t *testing.T) {
	grant := &AffiliateFirstRechargeGrant{
		AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{PayPercent: 90, MaxDiscountUSD: 10},
		InviterID:                   42,
	}
	quote, err := calculateFirstRechargeQuote(grant, 100, 1, 0, "USD")
	require.NoError(t, err)
	require.Equal(t, 90.0, quote.PayAmount)
	require.Equal(t, 100.0, quote.CreditedAmount)
	require.Equal(t, 10.0, quote.DiscountUSD)
	require.True(t, (&FirstRechargeExpectation{PayAmount: 90, CreditedAmount: 100, Currency: "USD"}).matches(quote))
	require.False(t, (&FirstRechargeExpectation{PayAmount: 90, CreditedAmount: 100, Currency: "CNY"}).matches(quote))
	require.False(t, (&FirstRechargeExpectation{PayAmount: 90, CreditedAmount: 100, Currency: "USD"}).matches(nil))
	require.False(t, firstRechargeAmountEqual(90, 89.99, "USD"))
	require.False(t, firstRechargeAmountEqual(89.999, 89.999, "USD"))

	quote, err = calculateFirstRechargeQuote(grant, 200, 0.25, 2, "CNY")
	require.NoError(t, err)
	require.Equal(t, 50.0, quote.CreditedAmount)
	require.Equal(t, 180.0, quote.PayBase)
	require.Equal(t, 183.60, quote.PayAmount)
	require.Equal(t, 5.0, quote.DiscountUSD)

	quote, err = calculateFirstRechargeQuote(grant, 700, 0.26, 0, "JPY")
	require.NoError(t, err)
	require.Equal(t, 38.0, quote.DiscountAmount)
	require.Equal(t, 9.88, quote.DiscountUSD)
	require.Equal(t, 662.0, quote.PayAmount)
	_, err = calculateFirstRechargeQuote(grant, 1, 1, 0, "JPY")
	require.Error(t, err)
	_, err = calculateFirstRechargeQuote(grant, 100, 1, 0, "KWD")
	require.Error(t, err)
}

func TestFirstRechargeRefundUsesOriginalOrderAndPreservesRoundedCash(t *testing.T) {
	require.Equal(t, 36.54, firstRechargeRefundPortion(91.35, 100, 40, 2))
	require.Equal(t, 4.0, firstRechargeRefundPortion(10, 100, 40, 8))
	require.Equal(t, 91.34, firstRechargeRefundPortion(91.35, 100, 99.99, 2))
	require.Equal(t, 91.35, firstRechargeRefundPortion(91.35, 100, 100, 2))
}

func TestFirstRechargeIndependentRates(t *testing.T) {
	g := &AffiliateFirstRechargeGrant{InviterID: 9, AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{PayPercent: 90, FirstRebatePercent: 10}}
	require.True(t, firstRechargeProviderSupported(&dbent.PaymentProviderInstance{ProviderKey: payment.TypeEasyPay, Enabled: true}))
	require.False(t, firstRechargeProviderSupported(&dbent.PaymentProviderInstance{ProviderKey: payment.TypeEasyPay}))
	for _, tc := range []struct{ base, cap, rate, pay, reward float64 }{
		{100, 0, 10, 90.54, 10}, {200, 0, 10, 181.08, 20}, {100, 2, 5, 98.59, 5}, {100, 0, 0, 90.54, 0},
	} {
		g.MaxDiscountUSD, g.FirstRebatePercent = tc.cap, tc.rate
		q, err := calculateFirstRechargeQuote(g, tc.base, 1, 0.6, "CNY")
		require.NoError(t, err)
		require.Equal(t, tc.pay, q.PayAmount)
		require.Equal(t, tc.base, q.CreditedAmount)
		o := &dbent.PaymentOrder{UserID: 42, Amount: q.CreditedAmount, FirstRechargeSnapshot: q.snapshot()}
		require.Equal(t, tc.reward, firstRechargeReward(o))
		require.Equal(t, tc.reward*0.5, firstRechargeRefundPortion(firstRechargeReward(o), o.Amount, o.Amount/2, 8))
	}
	svc := &PaymentService{}
	o := &dbent.PaymentOrder{UserID: 42, Amount: 100, OrderType: payment.OrderTypeBalance, ProviderSnapshot: map[string]any{repeatRebateKey: map[string]any{"inviter_id": "9", "rate": float64(0)}}}
	reward, err := svc.accruePaymentAffiliateRebate(context.Background(), o, 100)
	require.NoError(t, err)
	require.Zero(t, reward)
	o.ProviderSnapshot[repeatRebateKey] = map[string]any{"inviter_id": "9"}
	_, err = svc.accruePaymentAffiliateRebate(context.Background(), o, 100)
	require.Error(t, err)
}

func TestFirstRechargeWithoutDiscountExcludesOrdinaryBonus(t *testing.T) {
	q := FirstRechargeQuote{OriginalAmount: 100, CreditedAmount: 120, bonusAmount: 20, rebatePercent: 10, inviterID: 5}
	order := &dbent.PaymentOrder{Amount: 120, FirstRechargeSnapshot: q.snapshot()}
	require.Equal(t, 10.0, firstRechargeReward(order))
	require.Equal(t, 0.0, order.FirstRechargeSnapshot["discount_usd"])
}

func TestFirstRechargeInviterScope(t *testing.T) {
	cfg := AffiliateFirstRechargeCampaign{Enabled: true, AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{PayPercent: 90}}
	require.False(t, validFirstRechargeCampaign(cfg))
	cfg.InviterIDs = []int64{11, 22}
	require.True(t, validFirstRechargeCampaign(cfg))
	require.True(t, cfg.includesInviter(22))
	require.False(t, cfg.includesInviter(33))
	cfg.AllInviters = true
	require.True(t, validFirstRechargeCampaign(cfg))
	require.True(t, cfg.includesInviter(33))
	require.False(t, cfg.includesInviter(0))
	cfg.Enabled = false
	require.False(t, cfg.includesInviter(22))
	cfg.InviterIDs = []int64{0}
	require.False(t, validFirstRechargeCampaign(cfg))
	cfg.InviterIDs = nil
	for i := 1; i <= 101; i++ {
		cfg.InviterIDs = append(cfg.InviterIDs, int64(i))
		require.Equal(t, i <= 100, validFirstRechargeCampaign(cfg))
	}
}
