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
	Decision         string  `json:"decision" binding:"required,oneof=closed_unpaid refunded refund_failed"`
	OrderNo          string  `json:"order_no" binding:"required,max=128"`
	Evidence         string  `json:"evidence" binding:"required,min=6,max=240"`
	AttemptID        string  `json:"attempt_id" binding:"max=64"`
	Amount           float64 `json:"amount" binding:"required,gt=0"`
	adminID          int64
	ExpectedRevision string `json:"-"`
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

// EasyPayReviewSnapshot 仅用于站内管理员审批，金额和退款批次均从原单推导，不取模型输入。
type EasyPayReviewSnapshot struct {
	OrderNo   string  `json:"order_no"`
	AttemptID string  `json:"attempt_id"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`
	Status    string  `json:"status"`
	Revision  string  `json:"revision"`
}

func (s *PaymentService) PreviewEasyPayFirstRecharge(ctx context.Context, oid int64, decision string) (EasyPayReviewSnapshot, error) {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return EasyPayReviewSnapshot{}, err
	}
	snapshot, _, err := s.easyPayReviewSnapshot(ctx, o, decision)
	return snapshot, err
}

// 预览只读本地记录。执行时重新检查订单、退款批次和渠道结果，不能以预览替代核验。
func (s *PaymentService) easyPayReviewSnapshot(ctx context.Context, o *dbent.PaymentOrder, decision string) (EasyPayReviewSnapshot, refundPendingAuditDetail, error) {
	invalid := infraerrors.Conflict("EASYPAY_REVIEW_CONFLICT", "订单、金额或渠道状态不一致，请重新核对原订单。")
	var pending refundPendingAuditDetail
	var empty EasyPayReviewSnapshot
	if !firstRechargeOrder(o) || psStringValue(o.ProviderKey) != payment.TypeEasyPay || o.OutTradeNo == "" {
		return empty, pending, invalid
	}
	v := EasyPayReviewSnapshot{OrderNo: o.OutTradeNo, Currency: PaymentOrderCurrency(o), Status: o.Status, Revision: o.UpdatedAt.UTC().Format(time.RFC3339Nano)}
	switch decision {
	case "closed_unpaid":
		if o.Status != OrderStatusPending || o.PaidAt != nil || time.Now().Before(o.ExpiresAt) {
			return empty, pending, invalid
		}
		v.Amount = o.PayAmount
	case "refunded", "refund_failed":
		if o.Status != OrderStatusRefundPending {
			return empty, pending, invalid
		}
		var err error
		pending, err = s.latestRefundPendingDetail(ctx, o.ID)
		if err != nil {
			return empty, pending, err
		}
		if pending.AttemptID == "" || !pending.DeductionHeld || pending.BalanceDeducted != o.RefundAmount || pending.RefundAmount != o.RefundAmount || time.Since(pending.requestedAt) < time.Minute {
			return empty, pending, invalid
		}
		v.AttemptID, v.Amount = pending.AttemptID, pending.GatewayAmount
	default:
		return empty, pending, invalid
	}
	if !firstRechargeAmountEqual(v.Amount, v.Amount, v.Currency) {
		return empty, pending, invalid
	}
	return v, pending, nil
}

func (s *PaymentService) ReviewEasyPayFirstRecharge(ctx context.Context, oid, adminID int64, r EasyPayReview) error {
	invalid := infraerrors.Conflict("EASYPAY_REVIEW_CONFLICT", "订单、金额或渠道状态不一致，请重新核对原订单。")
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return err
	}
	r.adminID = adminID
	if adminID <= 0 || o.OutTradeNo != r.OrderNo || len([]rune(strings.TrimSpace(r.Evidence))) < 6 {
		return invalid
	}
	v, pending, err := s.easyPayReviewSnapshot(ctx, o, r.Decision)
	if err != nil {
		return err
	}
	if (r.ExpectedRevision != "" && v.Revision != r.ExpectedRevision) || v.AttemptID != r.AttemptID || !firstRechargeAmountEqual(r.Amount, v.Amount, v.Currency) {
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
	if r.Decision == "closed_unpaid" {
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
