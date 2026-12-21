package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/ent/paymentauditlog"
	"github.com/MACOS-DO/sub4api/ent/paymentorder"
	dbuser "github.com/MACOS-DO/sub4api/ent/user"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

func firstRechargeRefundPortion(amount, orderAmount, refundCredit float64, digits int32) float64 {
	if orderAmount <= 0 || refundCredit <= 0 || amount <= 0 {
		return 0
	}
	ratio := decimal.Min(decimal.NewFromInt(1), decimal.NewFromFloat(refundCredit).Div(decimal.NewFromFloat(orderAmount)))
	return decimal.NewFromFloat(amount).Mul(ratio).Round(digits).InexactFloat64()
}

func (s *PaymentService) executeFirstRechargeRefund(ctx context.Context, p *RefundPlan) (*RefundResult, error) {
	p.firstRechargeAttempt = "fr" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	p.BalanceToDeduct = p.RefundAmount
	p.DeductionType = payment.DeductionTypeBalance
	c, err := s.changeRefundWithInvoiceCheck(ctx, p.Order, p.GatewayAmount, func(client *dbent.Client) (int, error) {
		// 在请求网关前，扣回到账额度、保存唯一退款请求和锁定订单一起提交。
		// 网络超时不能重新开一笔退款，也不能把待退款的额度释放给用户消费。
		n, err := client.PaymentOrder.Update().
			Where(paymentorder.IDEQ(p.OrderID), paymentorder.UpdatedAtEQ(p.Order.UpdatedAt), paymentorder.StatusIn(OrderStatusCompleted, OrderStatusRefundRequested, OrderStatusRefundFailed)).
			SetStatus(OrderStatusRefundPending).
			SetRefundAmount(p.RefundAmount).SetRefundReason(p.Reason).SetForceRefund(false).
			ClearRefundAt().ClearFailedAt().ClearFailedReason().Save(ctx)
		if err != nil || n == 0 {
			return n, err
		}
		n, err = client.User.Update().
			Where(dbuser.IDEQ(p.Order.UserID), dbuser.DeletedAtIsNil(), dbuser.BalanceGTE(p.RefundAmount)).
			AddBalance(-p.RefundAmount).Save(ctx)
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return 0, infraerrors.Conflict("FIRST_RECHARGE_REFUND_BALANCE", "首充退款需扣回对应的到账额度；余额不足，请调整退款金额。")
		}
		err = createPaymentAuditLogTx(ctx, client, p.OrderID, "REFUND_PENDING", map[string]any{
			"attemptID": p.firstRechargeAttempt, "gatewayAmount": p.GatewayAmount, "refundAmount": p.RefundAmount,
			"balanceDeducted": p.RefundAmount, "deductionHeld": true, "deductionType": payment.DeductionTypeBalance,
		})
		return n, err
	})
	if err != nil {
		return nil, err
	}
	if c != 1 {
		return nil, infraerrors.Conflict("CONFLICT", "订单状态已变化，请刷新后重试。")
	}
	s.invalidateRefundBalanceCache(ctx, p.Order.UserID)
	pending := &RefundResult{Pending: true, Warning: "首充退款已锁定，请查询原退款单确认结果。"}
	resp, gatewayErr := s.gwRefund(ctx, p)
	if gatewayErr != nil {
		s.writeAuditLog(ctx, p.OrderID, "FIRST_RECHARGE_REFUND_UNCONFIRMED", "system", map[string]any{"detail": gatewayErr.Error()})
		return pending, nil
	}
	if resp.Status == payment.ProviderStatusSuccess || resp.Status == payment.ProviderStatusRefunded {
		if result, err := s.QueryAndFinalizeRefund(ctx, p.OrderID); err == nil {
			return result, nil
		}
	}
	return pending, nil
}

func (s *PaymentService) finalizeFirstRechargeRefundFailure(ctx context.Context, p *RefundPlan, pending refundPendingAuditDetail) (*RefundResult, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	txCtx := dbent.NewTxContext(ctx, tx)
	claimed, err := tx.PaymentOrder.Update().
		Where(paymentorder.IDEQ(p.OrderID), paymentorder.StatusEQ(OrderStatusRefundPending), paymentorder.UpdatedAtEQ(p.Order.UpdatedAt)).
		SetStatus(OrderStatusRefundFailed).SetFailedReason("首充退款渠道已确认未退款").
		Save(txCtx)
	if err != nil {
		return nil, err
	}
	if claimed != 1 {
		return nil, infraerrors.Conflict("CONFLICT", "订单状态已变化，请刷新后重试。")
	}
	restored, err := tx.User.Update().Where(dbuser.IDEQ(p.Order.UserID), dbuser.DeletedAtIsNil()).
		AddBalance(p.BalanceToDeduct).Save(txCtx)
	if err != nil {
		return nil, err
	}
	if restored != 1 {
		return nil, ErrUserNotFound
	}
	// 确认原请求失败后才能允许新的退款请求；保留原请求号及其审计，不覆盖历史。
	archived, err := tx.PaymentAuditLog.Update().Where(
		paymentauditlog.OrderIDEQ(strconv.FormatInt(p.OrderID, 10)),
		paymentauditlog.ActionEQ("REFUND_PENDING")).
		SetAction("REFUND_FAILED_" + pending.AttemptID).Save(txCtx)
	if err != nil {
		return nil, err
	}
	if archived != 1 {
		return nil, infraerrors.Conflict("FIRST_RECHARGE_REFUND_AUDIT", "未找到首充退款记录，请联系管理员核对。")
	}
	if err := p.review.record(txCtx, tx.Client(), p.OrderID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.invalidateRefundBalanceCache(ctx, p.Order.UserID)
	return &RefundResult{Warning: "渠道确认没有退款，已归还预扣的余额。"}, nil
}

func (s *PaymentService) reverseFirstRechargeOnRefund(ctx context.Context, p *RefundPlan) error {
	repo := s.affiliateService.firstRechargeRepo()
	if repo == nil {
		return infraerrors.ServiceUnavailable("FIRST_RECHARGE_UNAVAILABLE", "暂不能处理首充返利冲回，请稍后重试。")
	}
	// 用充值到账的退款比例冲回原返利，不用当前活动或代理的比例。
	reward := firstRechargeReward(p.Order)
	if reward < 0 {
		return infraerrors.BadRequest("INVALID_RECHARGE_REWARD", "首充返利快照异常，请人工核对。")
	}
	if reward == 0 {
		return nil
	}
	amount := firstRechargeRefundPortion(reward, p.Order.Amount, p.RefundAmount, 8)
	return repo.ReverseFirstRechargeRebate(ctx, p.OrderID, amount)
}
