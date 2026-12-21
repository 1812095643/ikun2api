package service

import (
	"context"
	"errors"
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
	FirstRechargeDiscount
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
	rebatePercent  float64
	bonusAmount    float64
}

func (q *FirstRechargeQuote) snapshot() map[string]any {
	base := decimal.NewFromFloat(q.CreditedAmount).Sub(decimal.NewFromFloat(q.bonusAmount))
	return map[string]any{
		"original_amount":      q.OriginalAmount,
		"first_rebate_percent": q.rebatePercent,
		"reward_usd":           base.Mul(decimal.NewFromFloat(q.rebatePercent)).Shift(-2).Round(8).InexactFloat64(),
		"discount_amount":      q.DiscountAmount,
		"discount_usd":         q.DiscountUSD,
		"currency":             q.Currency,
		"currency_digits":      float64(q.CurrencyDigits),
		"inviter_id":           strconv.FormatInt(q.inviterID, 10),
	}
}

func (s *PaymentService) firstRechargeGrant(ctx context.Context, userID int64) (*AffiliateFirstRechargeGrant, error) {
	repo := s.affiliateService.firstRechargeRepo()
	if repo == nil {
		return nil, nil
	}
	saved, err := repo.GetFirstRecharge(ctx, userID)
	if err != nil {
		return nil, err
	}
	// A pending order holds the only reservation across policy changes.
	if saved != nil && saved.OrderID > 0 && saved.RedeemedAt == nil {
		return saved, nil
	}
	cfg, err := s.affiliateService.GetFirstRechargeCampaign(ctx)
	if err != nil || !cfg.Enabled {
		return nil, err
	}
	enabled, err := s.affiliateService.settingService.settingRepo.GetValue(ctx, SettingKeyAffiliateEnabled)
	if errors.Is(err, ErrSettingNotFound) {
		return nil, nil
	}
	if err != nil || enabled != "true" {
		return nil, err
	}
	h, err := repo.RechargeHistory(ctx, userID)
	if err != nil || h.InviterID <= 0 {
		return nil, err
	}
	g := &AffiliateFirstRechargeGrant{
		AffiliateFirstRechargeOffer: h.AffiliateOverrides.apply(cfg.offerForInviter(h.InviterID)), InviterID: h.InviterID,
		PaidBefore: h.Paid || (saved != nil && saved.RedeemedAt != nil),
	}
	g.RebateAfterFirst = g.RepeatRebatePercent > 0
	if !g.PaidBefore {
		g.OrderID = h.PendingID
	}
	return g, nil
}

func (g *AffiliateFirstRechargeGrant) firstPayment() bool {
	return g != nil && !g.PaidBefore && g.RedeemedAt == nil
}

func (g *AffiliateFirstRechargeGrant) hasDiscount() bool {
	return g.firstPayment() && g.PayPercent > 0 && g.PayPercent < 100
}

func (s *PaymentService) GetFirstRechargeCheckout(ctx context.Context, userID int64) (*FirstRechargeCheckout, error) {
	grant, err := s.firstRechargeGrant(ctx, userID)
	if err != nil || !grant.hasDiscount() {
		return nil, err
	}
	return &FirstRechargeCheckout{FirstRechargeDiscount: grant.discount(), PendingOrderID: grant.OrderID}, nil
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
	if !grant.hasDiscount() {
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
	// 先按支付币种精度向下取整。0 表示不限优惠金额，代理返利另按基础到账额度计算。
	discount := base.Mul(decimal.NewFromInt(int64(100 - grant.PayPercent))).Shift(-2).Truncate(int32(digits))
	if grant.MaxDiscountUSD > 0 {
		capMinor, _ := decimal.NewFromFloat(grant.MaxDiscountUSD).Shift(int32(digits)).QuoRem(mult, 0)
		discount = decimal.Min(discount, capMinor.Shift(-int32(digits)))
	}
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
		Currency: currency, CurrencyDigits: digits, inviterID: grant.InviterID, rebatePercent: grant.FirstRebatePercent,
	}, nil
}

func firstRechargeProviderSupported(inst *dbent.PaymentProviderInstance) bool {
	if inst == nil || !inst.Enabled {
		return false
	}
	switch inst.ProviderKey {
	case payment.TypeEasyPay:
		return true
	case payment.TypeWxpay, payment.TypeAlipay, payment.TypeStripe:
		return inst.RefundEnabled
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
	if _, newRule := o.FirstRechargeSnapshot["first_rebate_percent"]; newRule {
		reward, ok := o.FirstRechargeSnapshot["reward_usd"].(float64)
		if !ok || reward < 0 || reward > o.Amount {
			return -1
		}
		return reward
	}
	// Legacy orders used the actual discount as their reward.
	value, _ := o.FirstRechargeSnapshot["discount_usd"].(float64)
	return value
}

func (s *PaymentService) accruePaymentAffiliateRebate(ctx context.Context, o *dbent.PaymentOrder, baseAmount float64) (float64, error) {
	if firstRechargeOrder(o) {
		amount, inviterID := firstRechargeReward(o), firstRechargeInviter(o)
		if amount < 0 || inviterID <= 0 || inviterID == o.UserID {
			return 0, fmt.Errorf("invalid first recharge reward snapshot for order %d", o.ID)
		}
		if amount == 0 {
			return 0, nil
		}
		freeze := max(affiliateFirstRechargeFreezeHours, s.affiliateService.settingService.GetAffiliateRebateFreezeHours(ctx))
		applied, err := s.affiliateService.repo.AccrueQuota(ctx, inviterID, o.UserID, amount, freeze, &o.ID)
		if !applied || err != nil {
			return 0, err
		}
		return amount, nil
	}
	if o.OrderType == payment.OrderTypeBalance {
		if raw, ok := o.ProviderSnapshot[repeatRebateKey]; ok {
			g, err := repeatRebateSnapshot(raw, o.UserID)
			if err != nil {
				return 0, err
			}
			return s.affiliateService.accrueInviteRebate(ctx, o.UserID, baseAmount, &o.ID, g)
		}
		// An unpaid legacy order keeps its original price. Its fulfillment must
		// not restore the legacy percentage for an existing referral.
		grant, err := s.firstRechargeGrant(ctx, o.UserID)
		if err != nil {
			return 0, err
		}
		if grant != nil {
			return s.affiliateService.accrueInviteRebate(ctx, o.UserID, baseAmount, &o.ID, grant)
		}
	}
	return s.affiliateService.AccrueInviteRebateForOrder(ctx, o.UserID, baseAmount, &o.ID)
}

const repeatRebateKey = "affiliate_repeat"

func repeatRebateSnapshot(raw any, userID int64) (*AffiliateFirstRechargeGrant, error) {
	m, _ := raw.(map[string]any)
	str, _ := m["inviter_id"].(string)
	inviterID, err := strconv.ParseInt(str, 10, 64)
	rate, ok := m["rate"].(float64)
	if err != nil || inviterID <= 0 || inviterID == userID || !ok || !rechargeBonusValueValid(rate, 100) {
		return nil, fmt.Errorf("invalid repeat recharge snapshot")
	}
	return &AffiliateFirstRechargeGrant{InviterID: inviterID, PaidBefore: true, AffiliateFirstRechargeOffer: AffiliateFirstRechargeOffer{RepeatRebatePercent: rate}}, nil
}

func firstRechargeAmountEqual(expected, actual float64, currency string) bool {
	return isValidProviderAmount(expected) && isValidProviderAmount(actual) &&
		decimal.NewFromFloat(expected).Equal(decimal.NewFromFloat(actual)) &&
		decimal.NewFromFloat(actual).Equal(decimal.NewFromFloat(actual).Truncate(int32(payment.CurrencyMaxFractionDigits(currency))))
}

// 成功收款和消耗优惠是同一事务；关单和释放优惠也必须同时提交。
func (s *PaymentService) changeFirstRechargeOrder(ctx context.Context, o *dbent.PaymentOrder, next string, tradeNo string, paid float64) (int, error) {
	return s.changeReviewedFirstRecharge(ctx, o, next, tradeNo, paid, nil)
}

func (s *PaymentService) changeReviewedFirstRecharge(ctx context.Context, o *dbent.PaymentOrder, next, tradeNo string, paid float64, review *EasyPayReview) (int, error) {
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
	if err := review.record(txCtx, tx.Client(), o.ID); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
