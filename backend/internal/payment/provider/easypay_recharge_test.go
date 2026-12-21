package provider

import (
	"context"
	"github.com/MACOS-DO/sub4api/internal/payment"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
)

func TestEasyPayFirstRechargeClosure(t *testing.T) {
	for _, tc := range []struct {
		body   string
		closed bool
	}{
		{`{"code":1,"out_trade_no":"sub2_ORDER1","status":0}`, false},
		{`{"code":1,"out_trade_no":"sub2_ORDER1","status":0,"trade_status":"TRADE_CLOSED"}`, true},
		{`{"code":1,"status":0,"trade_status":"TRADE_CLOSED"}`, false},
		{`{"code":1,"out_trade_no":"sub2_ORDER1","status":1,"trade_status":"TRADE_CLOSED"}`, false},
		{`{"code":1,"out_trade_no":"sub2_ORDER1","status":0,"trade_status":"TRADE_CLOSED","refund_money":"90.54"}`, false},
	} {
		e, _ := newConfirmTestEasyPay(t, tc.body, http.StatusOK)
		result, err := e.QueryOrder(context.Background(), "sub2_ORDER1")
		require.NoError(t, err)
		require.Equal(t, tc.closed, result.ClosedUnpaid, tc.body)
	}
}
func TestEasyPayFirstRechargeRefund(t *testing.T) {
	e, _ := newConfirmTestEasyPay(t, `{"code":1,"data":{"out_trade_no":"sub2_ORDER1","pid":1001,"trade_no":"upstream","refund_amount":"90.54","refund_status":"SUCCESS","out_refund_no":"request"}}`, 200)
	attempts := e.refundAttempts(payment.RefundRequest{OrderID: "sub2_ORDER1", TradeNo: "upstream", AttemptID: "request", Amount: "90.54"})
	require.Len(t, attempts, 1)
	require.Equal(t, "request", attempts[0].params["out_refund_no"])
	req := payment.RefundQueryRequest{OrderID: "sub2_ORDER1", TradeNo: "upstream", AttemptID: "request", Amount: "90.54", RequireExactAmount: true}
	for _, tc := range []struct{ trade, attempt, amount, status string }{
		{"upstream", "request", "90.54", payment.ProviderStatusSuccess},
		{"wrong", "request", "90.54", payment.ProviderStatusPending},
		{"upstream", "other", "90.54", payment.ProviderStatusPending},
		{"upstream", "request", "90.55", payment.ProviderStatusPending},
	} {
		req.TradeNo, req.AttemptID, req.Amount = tc.trade, tc.attempt, tc.amount
		result, err := e.QueryRefund(context.Background(), req)
		require.NoError(t, err)
		require.Equal(t, tc.status, result.Status)
	}
}
