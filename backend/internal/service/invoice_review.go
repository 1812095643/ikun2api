package service

import (
	"context"
	"encoding/json"
	"fmt"

	dbent "github.com/MACOS-DO/sub4api/ent"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

func (s *InvoiceService) Review(ctx context.Context, adminID, id int64, input InvoiceApproval) (*InvoiceRequest, error) {
	if !checkInvoiceText(&input.Note, 1000, false) {
		return nil, infraerrors.BadRequest("INVOICE_NOTE", "留言最多 1000 字")
	}
	p := input.Preview
	if !checkInvoiceText(&p.SellerName, 160, true) || !checkInvoiceText(&p.SellerTaxID, 48, false) ||
		!checkInvoiceText(&p.InvoiceType, 64, true) || !checkInvoiceText(&p.ItemName, 160, true) ||
		!checkInvoiceText(&p.Notes, 1000, false) {
		return nil, infraerrors.BadRequest("INVOICE_PREVIEW", "请填写开票单位、票种与开票项目，并检查字段长度")
	}
	fee, err := parseInvoiceMoney(input.Fee, InvoiceFeeCurrency, true)
	if err != nil {
		return nil, err
	}
	err = invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, 0, id, true)
		if err != nil {
			return err
		}
		if !canReviewInvoice(inv, input.Version) {
			return errInvoiceChanged
		}
		// 票面价税合计使用用户填写的金额；票面税额和用户要付的费用分别处理。
		currency := inv.Currency
		total, err := parseInvoiceMoney(inv.RequestedAmount, currency, false)
		if err != nil {
			return err
		}
		tax, err := parseInvoiceMoney(p.Tax, currency, true)
		if err != nil {
			return err
		}
		if tax > total {
			return infraerrors.BadRequest("INVOICE_TAX", "票面税额不能超过申请金额")
		}
		p.Currency = currency
		p.Subtotal = invoiceMoneyText(total-tax, currency)
		p.Tax = invoiceMoneyText(tax, currency)
		p.Total = inv.RequestedAmount
		p.Header.Email = inv.Header.Email
		if err := p.Header.normalize(); err != nil {
			return err
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,preview=$3::jsonb,version=version+1,
fee_cents=$4,platform_pays=$5,updated_at=NOW() WHERE id=$1`, id, invoicePreview, string(raw), fee, input.PlatformPays); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, adminID, "preview", input.Note)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, 0, id)
}

func canReviewInvoice(inv *InvoiceRequest, version int) bool {
	return inv.Version == version && (inv.Status == invoicePending || inv.Status == invoicePreview || inv.Status == invoiceRevision)
}

func (s *InvoiceService) Reject(ctx context.Context, adminID, id int64, version int, note string) (*InvoiceRequest, error) {
	if !checkInvoiceText(&note, 1000, true) {
		return nil, infraerrors.BadRequest("INVOICE_NOTE", "请填写退回原因（最多 1000 字）")
	}
	err := invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, 0, id, true)
		if err != nil {
			return err
		}
		if !canReviewInvoice(inv, version) {
			return errInvoiceChanged
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,updated_at=NOW() WHERE id=$1`, id, invoiceRejected); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, adminID, "rejected", note)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, 0, id)
}

func (s *InvoiceService) RequestRevision(ctx context.Context, userID, id int64, version int, note, email, amount string) (*InvoiceRequest, error) {
	if !checkInvoiceText(&note, 1000, true) {
		return nil, infraerrors.BadRequest("INVOICE_NOTE", "请说明要修改的地方（最多 1000 字）")
	}
	if email != "" {
		address, err := normalizeInvoiceEmail(email)
		if err != nil {
			return nil, err
		}
		email = address
	}
	tpl, err := s.Template(ctx)
	if err != nil {
		return nil, err
	}
	multiplier, err := s.balanceRechargeMultiplier(ctx)
	if err != nil {
		return nil, err
	}
	err = invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		if err := lockInvoiceOwner(ctx, q, userID); err != nil {
			return err
		}
		inv, err := loadInvoice(ctx, q, userID, id, true)
		if err != nil {
			return err
		}
		if inv.Status != invoicePreview || inv.Version != version {
			return errInvoiceChanged
		}
		if email != "" {
			inv.Header.Email = email
		}
		var updatedAmount *int64
		if amount != "" {
			minor, err := parseInvoiceMoney(amount, inv.Currency, false)
			if err != nil {
				return err
			}
			original, err := parseInvoiceMoney(inv.RequestedAmount, inv.Currency, false)
			if err != nil {
				return err
			}
			if minor != original {
				var singleOrderID int64
				if len(inv.SourceOrderIDs) == 0 && inv.SourceOrderID != nil {
					singleOrderID = *inv.SourceOrderID
				}
				ids, err := invoiceSelection(singleOrderID, inv.SourceOrderIDs, inv.SourceRedeemIDs)
				if err != nil {
					return err
				}
				parts, err := reserveInvoiceAmount(ctx, q, userID, id, inv.Currency, minor, ids, *tpl.Policy, multiplier)
				if err != nil {
					return err
				}
				if err = writeInvoiceParts(ctx, q, id, parts); err != nil {
					return err
				}
			}
			updatedAmount = &minor
		}
		raw, err := json.Marshal(inv.Header)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,header=$3::jsonb,requested_minor=COALESCE($4,requested_minor),updated_at=NOW() WHERE id=$1`, id, invoiceRevision, string(raw), updatedAmount); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, userID, "revision", note)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}

func (s *InvoiceService) Confirm(ctx context.Context, userID, id int64, version int) (*InvoiceRequest, error) {
	err := invoiceTx(ctx, s.db, func(q *dbent.Client) error {
		inv, err := loadInvoice(ctx, q, userID, id, true)
		if err != nil {
			return err
		}
		if inv.Version != version || inv.Preview == nil {
			return errInvoiceChanged
		}
		if inv.ConfirmedAt != nil {
			return nil
		}
		if inv.Status != invoicePreview {
			return errInvoiceChanged
		}
		fee, err := parseInvoiceMoney(inv.Fee, InvoiceFeeCurrency, true)
		if err != nil {
			return fmt.Errorf("invalid stored fee: %w", err)
		}
		next := invoiceIssue
		if !inv.PlatformPays && fee > 0 {
			next = invoicePayment
		}
		if _, err := q.ExecContext(ctx, `UPDATE invoice_requests SET status=$2,confirmed_at=NOW(),updated_at=NOW() WHERE id=$1`, id, next); err != nil {
			return err
		}
		return invoiceEvent(ctx, q, id, userID, "confirmed", "")
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}
