package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/payment"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

var invoiceTaxRatePattern = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)

func parseInvoiceTaxRate(value string) (decimal.Decimal, error) {
	if invoiceTaxRatePattern.MatchString(value) {
		rate, err := decimal.NewFromString(value)
		if err == nil && !rate.GreaterThan(decimal.NewFromInt(100)) {
			return rate, nil
		}
	}
	return decimal.Zero, infraerrors.BadRequest("INVOICE_TAX_RATE", "请输入 0% 至 100% 的税率，最多保留两位小数")
}

func invoiceReviewAmounts(inv *InvoiceRequest, defaultRate string) (InvoiceReviewAmounts, error) {
	rateText := defaultRate
	if inv.Preview != nil && inv.Preview.TaxRate != "" {
		// 已发过的预览沿用当时的税率；改申请金额只重算金额，不悄悄更改税率。
		rateText = inv.Preview.TaxRate
	}
	rate, err := parseInvoiceTaxRate(rateText)
	if err != nil {
		return InvoiceReviewAmounts{}, err
	}
	minor, err := parseInvoiceMoney(inv.RequestedAmount, inv.Currency, false)
	if err != nil {
		return InvoiceReviewAmounts{}, err
	}
	precision := int32(payment.CurrencyMaxFractionDigits(inv.Currency))
	total := decimal.NewFromInt(minor).Shift(-int32(payment.CurrencyMinorUnit(inv.Currency)))
	// 申请金额已含税，只在拆分税额时按票面币种精度舍入，未税金额取差额。
	tax := total.Mul(rate).DivRound(decimal.NewFromInt(100).Add(rate), precision)
	return InvoiceReviewAmounts{
		Subtotal: total.Sub(tax).StringFixed(precision),
		Tax:      tax.StringFixed(precision),
		Total:    total.StringFixed(precision),
		TaxRate:  rate.String(),
	}, nil
}

func (s *InvoiceService) GetAdminDetail(ctx context.Context, id int64) (*InvoiceRequest, error) {
	inv, err := s.Get(ctx, 0, id)
	if err != nil || !canReviewInvoice(inv, inv.Version) {
		return inv, err
	}
	var defaultRate string
	if inv.Preview == nil || inv.Preview.TaxRate == "" {
		tpl, err := s.Template(ctx)
		if err != nil {
			return nil, err
		}
		defaultRate = tpl.DefaultTaxRate
	}
	amounts, err := invoiceReviewAmounts(inv, defaultRate)
	if err != nil {
		return nil, err
	}
	inv.ReviewAmounts = &amounts
	return inv, nil
}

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
	tpl, err := s.Template(ctx)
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
		amounts, err := invoiceReviewAmounts(inv, tpl.DefaultTaxRate)
		if err != nil {
			return err
		}
		if p.TaxRate != amounts.TaxRate {
			return errInvoiceTaxRateChanged
		}
		if p.Total != amounts.Total {
			return errInvoiceChanged
		}
		var fee int64
		if !input.PlatformPays {
			feeText := amounts.Tax
			if inv.Currency != InvoiceFeeCurrency {
				// 只对旧外币申请保留人工确认人民币税费，不能把外币税额直接当作人民币收款。
				feeText = input.Fee
			}
			fee, err = parseInvoiceMoney(feeText, InvoiceFeeCurrency, true)
			if err != nil {
				return err
			}
		}
		p.Currency = inv.Currency
		p.Subtotal, p.Tax, p.Total, p.TaxRate = amounts.Subtotal, amounts.Tax, amounts.Total, amounts.TaxRate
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
		return invoiceStatusEvent(ctx, q, id, adminID, "preview", input.Note, invoicePreview)
	})
	if err != nil {
		return nil, err
	}
	return s.GetAdminDetail(ctx, id)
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
		return invoiceStatusEvent(ctx, q, id, adminID, "rejected", note, invoiceRejected)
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
		return invoiceStatusEvent(ctx, q, id, userID, "revision", note, invoiceRevision)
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
		return invoiceStatusEvent(ctx, q, id, userID, "confirmed", "", next)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, userID, id)
}
