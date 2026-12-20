package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/ent/paymentorder"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

var errInvoicePaymentPending = infraerrors.Conflict("INVOICE_PAYMENT_IN_PROGRESS", "已有发票待付订单，请先查看原支付状态；如无法继续请联系财务")

func invoiceFee(inv *InvoiceRequest) (int64, error) {
	if inv.Status != invoicePayment || inv.ConfirmedAt == nil || inv.PlatformPays {
		return 0, errInvoiceChanged
	}
	return parseInvoiceMoney(inv.Fee, InvoiceFeeCurrency, false)
}

func (s *PaymentService) prepareInvoicePayment(ctx context.Context, req *CreateOrderRequest) (*CreateOrderResponse, error) {
	if req.InvoiceID <= 0 || req.UserID <= 0 {
		return nil, infraerrors.BadRequest("INVOICE_REQUIRED", "缺少待支付的发票申请")
	}
	inv, err := loadInvoice(ctx, s.entClient, req.UserID, req.InvoiceID, false)
	if err != nil {
		return nil, err
	}
	fee, err := invoiceFee(inv)
	if err != nil {
		return nil, err
	}
	req.invoiceFeeMinor = fee
	req.Amount = payment.MinorUnitToAmount(fee, InvoiceFeeCurrency)
	if inv.PaymentOrderID == nil {
		return nil, nil
	}
	prev, err := s.entClient.PaymentOrder.Get(ctx, *inv.PaymentOrderID)
	if err != nil {
		return nil, err
	}
	if prev.OrderType != payment.OrderTypeInvoiceFee || prev.UserID != req.UserID {
		return nil, fmt.Errorf("invalid invoice payment order link for invoice %d", inv.ID)
	}
	req.invoicePriorID = prev.ID
	if prev.Status == OrderStatusPending && prev.ExpiresAt.After(time.Now()) {
		if prev.PaymentType == req.PaymentType && (prev.PayURL != nil || prev.QrCode != nil) {
			resp := &CreateOrderResponse{
				OrderID: prev.ID, Amount: prev.Amount, PayAmount: prev.PayAmount, Currency: InvoiceFeeCurrency,
				Status: prev.Status, ResultType: payment.CreatePaymentResultOrderCreated, PaymentType: prev.PaymentType,
				OutTradeNo: prev.OutTradeNo, ExpiresAt: prev.ExpiresAt,
			}
			if prev.PayURL != nil {
				resp.PayURL = *prev.PayURL
			}
			if prev.QrCode != nil {
				resp.QRCode = *prev.QrCode
			}
			return resp, nil
		}
		return nil, errInvoicePaymentPending
	}
	switch prev.Status {
	case OrderStatusFailed, OrderStatusCancelled, OrderStatusExpired, OrderStatusPending:
		// 未明确关单时不重建另一笔，以免旧二维码或收银台仍然能扣款。
		provider, err := s.getOrderProvider(ctx, prev)
		if err != nil {
			return nil, errInvoicePaymentPending
		}
		ref := paymentOrderQueryReference(prev, provider)
		if ref == "" {
			return nil, errInvoicePaymentPending
		}
		upstream, err := provider.QueryOrder(ctx, ref)
		if err != nil || upstream == nil {
			return nil, errInvoicePaymentPending
		}
		if upstream.Status == payment.ProviderStatusPaid {
			if err := s.confirmPayment(ctx, prev.ID, upstream.TradeNo, upstream.Amount, provider.ProviderKey(), upstream.Metadata); err != nil {
				return nil, err
			}
			return nil, errInvoiceChanged
		}
		if upstream.Status != payment.ProviderStatusFailed && upstream.Status != payment.ProviderStatusRefunded {
			return nil, errInvoicePaymentPending
		}
		return nil, nil
	default:
		return nil, errInvoicePaymentPending
	}
}

func reserveInvoicePayment(ctx context.Context, q *dbent.Client, req CreateOrderRequest) error {
	inv, err := loadInvoice(ctx, q, req.UserID, req.InvoiceID, true)
	if err != nil {
		return err
	}
	fee, err := invoiceFee(inv)
	if err != nil {
		return err
	}
	priorID := int64(0)
	if inv.PaymentOrderID != nil {
		priorID = *inv.PaymentOrderID
	}
	if fee != req.invoiceFeeMinor || priorID != req.invoicePriorID {
		return errInvoiceChanged
	}
	return nil
}

func linkInvoicePayment(ctx context.Context, q *dbent.Client, invoiceID, orderID int64) error {
	if _, err := q.ExecContext(ctx, `INSERT INTO invoice_payment_links(order_id,invoice_id) VALUES($1,$2)`, orderID, invoiceID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE invoice_requests SET payment_order_id=$2,updated_at=NOW() WHERE id=$1`, invoiceID, orderID)
	return err
}

func (s *PaymentService) fulfillInvoiceFee(ctx context.Context, order *dbent.PaymentOrder) error {
	return invoiceTx(ctx, s.entClient, func(q *dbent.Client) error {
		var id int64
		if err := invoiceRow(ctx, q, `SELECT invoice_id FROM invoice_payment_links WHERE order_id=$1`, []any{order.ID}, &id); err != nil {
			return fmt.Errorf("read invoice payment link: %w", err)
		}
		inv, err := loadInvoice(ctx, q, order.UserID, id, true)
		if err != nil {
			return err
		}
		o, err := q.PaymentOrder.Query().Where(paymentorder.IDEQ(order.ID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if o.Status == OrderStatusCompleted {
			return nil
		}
		if o.Status != OrderStatusPaid {
			return infraerrors.Conflict("INVOICE_PAYMENT_NOT_PAID", "支付尚未确认")
		}
		fee, err := invoiceFee(inv)
		if err != nil || inv.PaymentOrderID == nil || *inv.PaymentOrderID != o.ID ||
			PaymentOrderCurrency(o) != InvoiceFeeCurrency || !exactInvoicePayment(fee, o.PayAmount) {
			return fmt.Errorf("invoice %d payment order %d requires financial reconciliation", inv.ID, o.ID)
		}
		if err := q.PaymentOrder.UpdateOneID(o.ID).SetStatus(OrderStatusCompleted).SetCompletedAt(time.Now()).Exec(ctx); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,updated_at=NOW() WHERE id=$1`, inv.ID, invoiceIssue); err != nil {
			return err
		}
		return invoiceStatusEvent(ctx, q, inv.ID, 0, "paid", "", invoiceIssue)
	})
}

func exactInvoicePayment(expectedMinor int64, paid float64) bool {
	if expectedMinor <= 0 || !isValidProviderAmount(paid) {
		return false
	}
	actual, err := parseInvoiceMoney(strconv.FormatFloat(paid, 'f', -1, 64), InvoiceFeeCurrency, false)
	return err == nil && actual == expectedMinor
}
