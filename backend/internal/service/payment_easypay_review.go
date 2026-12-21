package service

import (
	"context"
	"strings"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	"github.com/MACOS-DO/sub4api/internal/payment/provider"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

// EasyPayReview records evidence from the merchant console. It cannot
// credit a payment, submit a refund or change the amount being settled.
type EasyPayReview struct {
	Decision  string  `json:"decision" binding:"required,oneof=closed_unpaid refunded refund_failed"`
	OrderNo   string  `json:"order_no" binding:"required,max=128"`
	Evidence  string  `json:"evidence" binding:"required,min=6,max=240"`
	AttemptID string  `json:"attempt_id" binding:"max=64"`
	Amount    float64 `json:"amount" binding:"required,gt=0"`
	adminID   int64
}

func (r *EasyPayReview) record(ctx context.Context, client *dbent.Client, oid int64) error {
	if r == nil {
		return nil
	}
	return createPaymentAuditLogTx(ctx, client, oid, "EASYPAY_REVIEW", map[string]any{
		"adminID": r.adminID, "orderNo": r.OrderNo, "decision": r.Decision, "evidence": r.Evidence,
		"attemptID": r.AttemptID, "amount": r.Amount,
	})
}

func (s *PaymentService) ReviewEasyPayFirstRecharge(ctx context.Context, oid, adminID int64, r EasyPayReview) error {
	invalid := infraerrors.Conflict("EASYPAY_REVIEW_CONFLICT", "订单、金额或渠道状态不一致，请重新核对原订单。")
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return err
	}
	r.adminID = adminID
	if adminID <= 0 || !firstRechargeOrder(o) || psStringValue(o.ProviderKey) != payment.TypeEasyPay ||
		o.OutTradeNo != r.OrderNo || r.OrderNo == "" || len([]rune(strings.TrimSpace(r.Evidence))) < 6 {
		return invalid
	}
	prov, err := s.getOrderProvider(ctx, o)
	if err != nil {
		return err
	}
	ep, ok := prov.(*provider.EasyPay)
	if !ok || validateProviderSnapshotMetadata(o, prov.ProviderKey(), providerMerchantIdentityMetadata(prov)) != nil {
		return invalid
	}
	currency := PaymentOrderCurrency(o)
	if r.Decision == "closed_unpaid" {
		if o.Status != OrderStatusPending || o.PaidAt != nil || time.Now().Before(o.ExpiresAt) || r.AttemptID != "" || !firstRechargeAmountEqual(r.Amount, o.PayAmount, currency) {
			return invalid
		}
		if err := ep.VerifyReview(ctx, o.OutTradeNo, o.PaymentTradeNo, "", "", r.Decision); err != nil {
			return invalid
		}
		n, err := s.changeReviewedFirstRecharge(ctx, o, OrderStatusCancelled, "", 0, &r)
		if err != nil {
			return err
		}
		if n != 1 {
			return invalid
		}
		return nil
	}
	if o.Status != OrderStatusRefundPending || (r.Decision != "refunded" && r.Decision != "refund_failed") {
		return invalid
	}
	pending, err := s.latestRefundPendingDetail(ctx, oid)
	if err != nil {
		return err
	}
	if r.AttemptID == "" || pending.AttemptID != r.AttemptID || !pending.DeductionHeld ||
		pending.BalanceDeducted != o.RefundAmount || pending.RefundAmount != o.RefundAmount ||
		!firstRechargeAmountEqual(r.Amount, pending.GatewayAmount, currency) || time.Since(pending.requestedAt) < time.Minute {
		return invalid
	}
	if err := ep.VerifyReview(ctx, o.OutTradeNo, o.PaymentTradeNo, formatGatewayRefundAmount(r.Amount, o), r.AttemptID, r.Decision); err != nil {
		return invalid
	}
	plan := s.refundFinalizePlan(o)
	pending.applyTo(plan)
	plan.GatewayAmount = pending.GatewayAmount
	plan.review = &r
	if r.Decision == "refunded" {
		_, err = s.finalizePendingRefundSuccess(ctx, plan)
	} else {
		_, err = s.finalizeFirstRechargeRefundFailure(ctx, plan, pending)
	}
	return err
}
