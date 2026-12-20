package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/ent/paymentorder"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

var errFirstRechargeQuoteChanged = infraerrors.Conflict("FIRST_RECHARGE_QUOTE_CHANGED", "首充报价已变动，请重新核对支付金额。")

type FirstRechargeCheckout struct {
	AffiliateFirstRechargeOffer
	PendingOrderID int64 `json:"pending_order_id,omitempty"`
}

type FirstRechargeExpectation struct {
	PayAmount      float64 `json:"pay_amount"`
	CreditedAmount float64 `json:"credited_amount"`
	Currency       string  `json:"currency"`
}

func (e *FirstRechargeExpectation) matches(q *FirstRechargeQuote) bool {
	return e == nil || (q != nil && e.Currency == q.Currency &&
		firstRechargeAmountEqual(q.PayAmount, e.PayAmount, q.Currency) && q.CreditedAmount == e.CreditedAmount)
}

type FirstRechargeQuote struct {
	OriginalAmount float64 `json:"original_amount"`
	PayBase        float64 `json:"pay_base"`
	PayAmount      float64 `json:"pay_amount"`
	CreditedAmount float64 `json:"credited_amount"`
	DiscountAmount float64 `json:"discount_amount"`
	DiscountUSD    float64 `json:"discount_usd"`
	Currency       string  `json:"currency"`
	CurrencyDigits int     `json:"-"`
	inviterID      int64
}

func (q *FirstRechargeQuote) snapshot() map[string]any {
	return map[string]any{
		"original_amount": q.OriginalAmount,
		"discount_amount": q.DiscountAmount,
		"discount_usd":    q.DiscountUSD,
		"currency":        q.Currency,
		"currency_digits": float64(q.CurrencyDigits),
		"inviter_id":      strconv.FormatInt(q.inviterID, 10),
	}
}

func (s *PaymentService) firstRechargeGrant(ctx context.Context, userID int64) (*AffiliateFirstRechargeGrant, error) {
	if repo := s.affiliateService.firstRechargeRepo(); repo != nil {
		return repo.GetFirstRecharge(ctx, userID)
	}
	return nil, nil
}

func (s *PaymentService) GetFirstRechargeCheckout(ctx context.Context, userID int64) (*FirstRechargeCheckout, error) {
	grant, err := s.firstRechargeGrant(ctx, userID)
	if err != nil || grant == nil || grant.RedeemedAt != nil {
		return nil, err
	}
	return &FirstRechargeCheckout{AffiliateFirstRechargeOffer: grant.AffiliateFirstRechargeOffer, PendingOrderID: grant.OrderID}, nil
}

func firstRechargePending(orderID int64) error {
	return infraerrors.Conflict("FIRST_RECHARGE_PENDING", "首充已有待确认的支付单，请先完成或关闭原订单。").
		WithMetadata(map[string]string{"order_id": strconv.FormatInt(orderID, 10)})
}

func (s *PaymentService) QuoteFirstRecharge(ctx context.Context, userID int64, amount float64, method string) (*FirstRechargeQuote, error) {
	grant, err := s.firstRechargeGrant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if grant == nil || grant.RedeemedAt != nil {
		return nil, errFirstRechargeQuoteChanged
	}
	if grant.OrderID > 0 {
		return nil, firstRechargePending(grant.OrderID)
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return nil, err
	}
	req := CreateOrderRequest{UserID: userID, Amount: amount, PaymentType: NormalizeVisibleMethod(method), OrderType: payment.OrderTypeBalance}
	if !cfg.Enabled {
		return nil, infraerrors.Forbidden("PAYMENT_DISABLED", "当前未开启在线充值。")
	}
	if _, err := s.validateOrderInput(ctx, req, cfg); err != nil {
		return nil, err
	}
	limits, err := s.configService.GetAvailableMethodLimits(ctx)
	if err != nil {
		return nil, err
	}
	limit, ok := limits.Methods[req.PaymentType]
	if !ok || !limit.FirstRechargeSupported {
		return nil, errFirstRechargeMethodUnsupported()
	}
	quote, err := calculateFirstRechargeQuote(grant, amount, cfg.BalanceRechargeMultiplier, limit.FeeRate, limit.Currency)
	if err != nil {
		return nil, err
	}
	if (limit.SingleMin > 0 && quote.PayAmount < limit.SingleMin) ||
		(limit.SingleMax > 0 && quote.PayAmount > limit.SingleMax) {
		return nil, infraerrors.BadRequest("FIRST_RECHARGE_METHOD_LIMIT", "折后金额超出该渠道的支付范围，请调整金额或换一个渠道。")
	}
	return quote, nil
}

func calculateFirstRechargeQuote(grant *AffiliateFirstRechargeGrant, amount, multiplier, feeRate float64, currency string) (*FirstRechargeQuote, error) {
	if err := validateCreateOrderAmountCurrency(amount, currency); err != nil {
		return nil, err
	}
	digits := payment.CurrencyMaxFractionDigits(currency)
	if digits > 2 {
		return nil, errFirstRechargeMethodUnsupported()
	}
	mult := decimal.NewFromFloat(normalizeBalanceRechargeMultiplier(multiplier))
	base := decimal.NewFromFloat(amount)
	// 活动封顶以余额币种计。支付币种先向下取到最小单位，再把同一份让利折算为返利额度。
	factor := decimal.New(1, int32(digits))
	capMinor, _ := decimal.NewFromFloat(grant.MaxDiscountUSD).Mul(factor).QuoRem(mult, 0)
	discount := decimal.Min(base.Mul(decimal.NewFromInt(int64(100-grant.PayPercent))).Shift(-2),
		capMinor.Shift(-int32(digits))).Truncate(int32(digits))
	discountUSD := discount.Mul(mult).Truncate(2)
	payBase := base.Sub(discount)
	if !discountUSD.IsPositive() || !payBase.IsPositive() {
		return nil, infraerrors.BadRequest("FIRST_RECHARGE_AMOUNT_TOO_SMALL", "这笔金额不足以计算首充优惠，请提高金额或选择其他支付方式。")
	}
	_, pay, err := calculateCreateOrderPayAmount(payBase.InexactFloat64(), feeRate, currency)
	if err != nil {
		return nil, err
	}
	return &FirstRechargeQuote{
		OriginalAmount: amount, PayBase: payBase.InexactFloat64(), PayAmount: pay,
		CreditedAmount: calculateCreditedBalance(amount, multiplier),
		DiscountAmount: discount.InexactFloat64(), DiscountUSD: discountUSD.InexactFloat64(),
		Currency: currency, CurrencyDigits: digits, inviterID: grant.InviterID,
	}, nil
}

func firstRechargeProviderSupported(inst *dbent.PaymentProviderInstance) bool {
	if inst == nil || !inst.Enabled || !inst.RefundEnabled {
		return false
	}
	switch inst.ProviderKey {
	case payment.TypeWxpay, payment.TypeAlipay, payment.TypeStripe:
		return true
	default:
		return false
	}
}

func (s *PaymentService) validateFirstRechargeInstance(ctx context.Context, selection *payment.InstanceSelection) error {
	if selection == nil {
		return errFirstRechargeMethodUnsupported()
	}
	id, err := strconv.ParseInt(selection.InstanceID, 10, 64)
	if err != nil || id <= 0 {
		return errFirstRechargeMethodUnsupported()
	}
	inst, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return err
	}
	if !firstRechargeProviderSupported(inst) || selection.ProviderKey != inst.ProviderKey {
		return errFirstRechargeMethodUnsupported()
	}
	return nil
}

func errFirstRechargeMethodUnsupported() error {
	return infraerrors.BadRequest("FIRST_RECHARGE_METHOD_UNSUPPORTED", "该支付方式暂不支持首充优惠，请选择支持的渠道。")
}

func firstRechargeOrder(o *dbent.PaymentOrder) bool {
	return o != nil && len(o.FirstRechargeSnapshot) > 0
}

func firstRechargeInviter(o *dbent.PaymentOrder) int64 {
	raw, _ := o.FirstRechargeSnapshot["inviter_id"].(string)
	id, _ := strconv.ParseInt(raw, 10, 64)
	return id
}

func firstRechargeReward(o *dbent.PaymentOrder) float64 {
	value, _ := o.FirstRechargeSnapshot["discount_usd"].(float64)
	return value
}

func (s *PaymentService) accruePaymentAffiliateRebate(ctx context.Context, o *dbent.PaymentOrder, baseAmount float64) (float64, error) {
	if firstRechargeOrder(o) {
		amount, inviterID := firstRechargeReward(o), firstRechargeInviter(o)
		if amount <= 0 || inviterID <= 0 || inviterID == o.UserID {
			return 0, fmt.Errorf("invalid first recharge reward snapshot for order %d", o.ID)
		}
		freeze := max(affiliateFirstRechargeFreezeHours, s.affiliateService.settingService.GetAffiliateRebateFreezeHours(ctx))
		applied, err := s.affiliateService.repo.AccrueQuota(ctx, inviterID, o.UserID, amount, freeze, &o.ID)
		if !applied || err != nil {
			return 0, err
		}
		return amount, nil
	}
	if o.OrderType == payment.OrderTypeBalance {
		grant, err := s.firstRechargeGrant(ctx, o.UserID)
		if err != nil {
			return 0, err
		}
		if grant != nil && grant.RedeemedAt != nil && !grant.RebateAfterFirst {
			return 0, nil
		}
	}
	return s.affiliateService.AccrueInviteRebateForOrder(ctx, o.UserID, baseAmount, &o.ID)
}

func firstRechargeAmountEqual(expected, actual float64, currency string) bool {
	return isValidProviderAmount(expected) && isValidProviderAmount(actual) &&
		decimal.NewFromFloat(expected).Equal(decimal.NewFromFloat(actual)) &&
		decimal.NewFromFloat(actual).Equal(decimal.NewFromFloat(actual).Truncate(int32(payment.CurrencyMaxFractionDigits(currency))))
}

// 成功收款和消耗优惠是同一事务；关单和释放优惠也必须同时提交。
func (s *PaymentService) changeFirstRechargeOrder(ctx context.Context, o *dbent.PaymentOrder, next string, tradeNo string, paid float64) (int, error) {
	repo := s.affiliateService.firstRechargeRepo()
	if repo == nil {
		return 0, fmt.Errorf("first recharge repository unavailable")
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	txCtx := dbent.NewTxContext(ctx, tx)
	update := tx.PaymentOrder.Update().Where(paymentorder.IDEQ(o.ID), paymentorder.StatusEQ(OrderStatusPending)).SetStatus(next)
	if next == OrderStatusPaid {
		update.SetPayAmount(paid).SetPaymentTradeNo(tradeNo).SetPaidAt(time.Now()).ClearFailedAt().ClearFailedReason()
	}
	n, err := update.Save(txCtx)
	if err != nil || n == 0 {
		return n, err
	}
	var applied bool
	if next == OrderStatusPaid {
		applied, err = repo.ConsumeFirstRecharge(txCtx, o.UserID, o.ID)
	} else {
		applied, err = repo.ReleaseFirstRecharge(txCtx, o.UserID, o.ID)
	}
	if err != nil {
		return 0, err
	}
	if !applied {
		return 0, fmt.Errorf("first recharge reservation does not match order %d", o.ID)
	}
	return n, tx.Commit()
}
