package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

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
