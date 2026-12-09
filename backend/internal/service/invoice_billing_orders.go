package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const (
	BillingSourceOnline             = "online"
	BillingSourceSubscription       = "subscription"
	BillingSourceRedeem             = "redeem"
	BillingSourceManual             = "manual"
	BillingSourceInvoiceFee         = "invoice_fee"
	BillingSourceSubscriptionRedeem = "subscription_redeem"
	BillingSourceBalanceGift        = "balance_gift"
	BillingSourceBalanceDebit       = "balance_deduction"
	BillingSourceOnAccount          = "on_account"
)

type BillingOrderQuery struct {
	Source, Status, Search string
	Page, PageSize         int
}

type BillingOrder struct {
	ID                 int64     `json:"id"`
	Source             string    `json:"source"`
	Status             string    `json:"status"`
	OrderNumber        string    `json:"out_trade_no,omitempty"`
	PaymentType        string    `json:"payment_type,omitempty"`
	ProviderInstanceID string    `json:"provider_instance_id,omitempty"`
	Amount             string    `json:"amount"`
	PayAmount          string    `json:"pay_amount,omitempty"`
	Currency           string    `json:"currency"`
	AmountCNY          string    `json:"amount_cny,omitempty"`
	FeeRate            string    `json:"fee_rate,omitempty"`
	BonusAmount        string    `json:"bonus_amount,omitempty"`
	Description        string    `json:"description,omitempty"`
	SubscriptionDays   *int64    `json:"subscription_days,omitempty"`
	Available          string    `json:"available,omitempty"`
	InvoiceID          *int64    `json:"invoice_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	fundingID          int64
}

type BillingOrderPage struct {
	Items          []BillingOrder `json:"items"`
	Total          int            `json:"total"`
	InvoiceEnabled bool           `json:"invoice_enabled"`
	Policy         *InvoicePolicy `json:"policy,omitempty"`
}

// 开票来源沿用独立留存的到账流水，其余活动只进入账单展示。
const billingUserOrders = `WITH records AS (
 SELECT p.id, CASE p.order_type WHEN 'subscription' THEN 'subscription' WHEN 'invoice_fee' THEN 'invoice_fee' ELSE 'online' END AS source,
        p.status,p.out_trade_no,p.payment_type,COALESCE(p.provider_instance_id,'') AS provider_instance_id,
        p.amount,p.pay_amount,
        CASE WHEN UPPER(TRIM(p.provider_snapshot->>'currency')) ~ '^[A-Z]{3}$' THEN UPPER(TRIM(p.provider_snapshot->>'currency')) ELSE 'CNY' END AS currency,
        p.fee_rate,p.bonus_amount,p.created_at,p.id AS funding_id,'' AS description,NULL::int AS subscription_days
 FROM payment_orders p WHERE p.user_id=$1
 UNION ALL
 SELECT c.redeem_id,c.source,'COMPLETED','','','',c.amount,NULL::numeric,'USD',NULL::numeric,NULL::numeric,
        c.created_at,-c.redeem_id,
        CASE WHEN c.source='manual' THEN COALESCE(r.notes,'')
             WHEN r.code IS NOT NULL THEN LEFT(r.code,8)||'…' ELSE '' END,NULL::int
 FROM invoice_recharge_credits c
 LEFT JOIN redeem_codes r ON r.id=c.redeem_id AND r.used_by=c.user_id
 WHERE c.user_id=$1
 UNION ALL
 SELECT r.id,
        CASE WHEN r.type='subscription' THEN 'subscription_redeem'
             WHEN r.value < 0 THEN 'balance_deduction'
             WHEN r.credit_source='on_account' THEN 'on_account'
             WHEN r.credit_source IN ('gift','lottery') OR r.notes LIKE '[赠送]%' THEN 'balance_gift'
             WHEN r.type='balance' THEN 'redeem' ELSE 'manual' END,
        'COMPLETED','','','',
        CASE WHEN r.type='subscription' THEN 0 ELSE r.value END,NULL::numeric,
        CASE WHEN r.type='subscription' THEN '' ELSE 'USD' END,NULL::numeric,NULL::numeric,
        COALESCE(r.used_at,r.created_at),NULL::bigint,
        CASE WHEN r.type='subscription' THEN COALESCE(NULLIF(r.subscription_snapshot->>'name',''),g.name,'')
             WHEN r.type='admin_balance' THEN COALESCE(r.notes,'')
             ELSE LEFT(r.code,8)||'…' END,
        CASE WHEN r.type='subscription' THEN COALESCE(NULLIF(r.validity_days,0),ROUND(r.value))::bigint END
 FROM redeem_codes r
 LEFT JOIN groups g ON g.id=r.group_id AND r.type='subscription'
 WHERE r.used_by=$1 AND r.type IN ('balance','admin_balance','subscription')
   AND NOT EXISTS (SELECT 1 FROM invoice_recharge_credits c WHERE c.redeem_id=r.id)
   AND (r.type<>'balance' OR NOT EXISTS (
     SELECT 1 FROM payment_orders p WHERE p.user_id=$1 AND p.order_type='balance' AND p.recharge_code=r.code
   ))
), filtered AS (
 SELECT * FROM records
 WHERE ($2='' OR source=$2) AND ($3='' OR status=$3)
   AND ($4='' OR strpos(lower(out_trade_no),lower($4))>0
      OR ((funding_id IS NULL OR funding_id<0) AND 'R-'||id::text=upper($4))
      OR ltrim($4,'#')=id::text)
)`

func (s *InvoiceService) BillingOrders(ctx context.Context, userID int64, input BillingOrderQuery) (*BillingOrderPage, error) {
	switch input.Source {
	case "", BillingSourceOnline, BillingSourceSubscription, BillingSourceRedeem, BillingSourceManual, BillingSourceInvoiceFee,
		BillingSourceSubscriptionRedeem, BillingSourceBalanceGift, BillingSourceBalanceDebit, BillingSourceOnAccount:
	default:
		return nil, infraerrors.BadRequest("BILLING_SOURCE", "请选择账单来源")
	}
	search := strings.TrimSpace(input.Search)
	if utf8.RuneCountInString(search) > 128 {
		return nil, infraerrors.BadRequest("BILLING_SEARCH", "请输入不超过 128 字的订单编号")
	}
	template, err := s.Template(ctx)
	if err != nil {
		return nil, err
	}
	result := &BillingOrderPage{Items: []BillingOrder{}, InvoiceEnabled: template.Enabled}
	if template.Enabled {
		result.Policy = template.Policy
	}
	multiplier, err := s.balanceRechargeMultiplier(ctx)
	if err != nil {
		return nil, err
	}
	args := []any{userID, input.Source, input.Status, search}
	err = invoiceRow(ctx, s.db, billingUserOrders+" SELECT COUNT(*) FROM filtered", args, &result.Total)
	if err != nil || result.Total == 0 {
		return result, err
	}
	pageSize := min(max(input.PageSize, 1), 100)
	offset := (max(input.Page, 1) - 1)
	if offset > (result.Total-1)/pageSize {
		return result, nil
	}
	args = append(args, pageSize, offset*pageSize, multiplier.String())
	rows, err := s.db.QueryContext(ctx, billingUserOrders+`, page AS (
 SELECT * FROM filtered ORDER BY created_at DESC, funding_id DESC NULLS LAST, id DESC LIMIT $5 OFFSET $6
)
SELECT id,source,status,out_trade_no,payment_type,provider_instance_id,trim_scale(amount)::text,
       COALESCE(trim_scale(pay_amount)::text,''),currency,
       COALESCE(trim_scale(CASE WHEN currency='CNY' THEN pay_amount
                                WHEN currency='USD' AND funding_id IS NOT NULL
                                    THEN div(COALESCE(pay_amount,amount)*100,$7::numeric)/100 END)::text,''),
       COALESCE(trim_scale(fee_rate)::text,''),
       COALESCE(trim_scale(bonus_amount)::text,''),description,subscription_days,created_at,COALESCE(funding_id,0),
       CASE WHEN source='invoice_fee'
           THEN (SELECT link.invoice_id FROM invoice_payment_links link JOIN invoice_requests r ON r.id=link.invoice_id
                 WHERE link.order_id=page.id AND r.user_id=$1 AND r.removed_at IS NULL)
           ELSE (SELECT r.id FROM invoice_order_allocations a JOIN invoice_requests r ON r.id=a.invoice_id
                 WHERE a.funding_id=page.funding_id AND r.user_id=$1 AND r.status<>'rejected' AND r.removed_at IS NULL
                 ORDER BY r.id DESC LIMIT 1)
       END AS invoice_id
FROM page ORDER BY created_at DESC, funding_id DESC NULLS LAST, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0, pageSize)
	for rows.Next() {
		var order BillingOrder
		if err := rows.Scan(&order.ID, &order.Source, &order.Status, &order.OrderNumber, &order.PaymentType,
			&order.ProviderInstanceID, &order.Amount, &order.PayAmount, &order.Currency, &order.AmountCNY, &order.FeeRate,
			&order.BonusAmount, &order.Description, &order.SubscriptionDays, &order.CreatedAt, &order.fundingID, &order.InvoiceID); err != nil {
			return nil, err
		}
		if template.Enabled && order.fundingID != 0 && order.Source != BillingSourceInvoiceFee &&
			(order.Status == "COMPLETED" || order.Status == "PARTIALLY_REFUNDED") {
			ids = append(ids, order.fundingID)
		}
		result.Items = append(result.Items, order)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	available := make(map[int64]string)
	if len(ids) > 0 {
		options, err := invoiceOrderBalances(ctx, s.db, userID, 0, payment.DefaultPaymentCurrency, ids, 0, 0, false, multiplier)
		if err != nil {
			return nil, err
		}
		for _, option := range options {
			available[option.ID] = option.Available
		}
	}
	for i := range result.Items {
		item := &result.Items[i]
		item.Available = available[item.fundingID]
	}
	return result, nil
}
