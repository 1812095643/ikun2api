//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"testing"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestInvoiceAmountAndFeeUseExactMinorUnits(t *testing.T) {
	amount, err := parseInvoiceMoney("345678901234.56", "CNY", false)
	require.NoError(t, err)
	require.EqualValues(t, 34567890123456, amount)
	require.Equal(t, "345678901234.56", invoiceMoneyText(amount, "CNY"))
	_, err = parseInvoiceMoney("25.001", "CNY", false)
	require.Error(t, err)
	_, err = parseInvoiceMoney("0", "CNY", false)
	require.Error(t, err)
	_, err = parseInvoiceMoney("1e5", "CNY", false)
	require.Error(t, err)
	require.True(t, exactInvoicePayment(325, 3.25))
	require.False(t, exactInvoicePayment(325, 3.24))
	require.False(t, exactInvoicePayment(325, 3.249))
}

func TestInvoiceReviewAmountsSplitInclusiveTotal(t *testing.T) {
	for _, tt := range []struct{ total, currency, rate, net, tax string }{
		{"106.00", "CNY", "6", "100.00", "6.00"},
		{"500.00", "CNY", "6", "471.70", "28.30"},
		{"12.25", "CNY", "0", "12.25", "0.00"},
		{"0.53", "CNY", "6", "0.50", "0.03"},
		{"0.01", "CNY", "100", "0.00", "0.01"},
		{"106.500", "KWD", "6.50", "100.000", "6.500"},
	} {
		got, err := invoiceReviewAmounts(&InvoiceRequest{RequestedAmount: tt.total, Currency: tt.currency}, tt.rate)
		require.NoError(t, err)
		require.Equal(t, tt.net, got.Subtotal)
		require.Equal(t, tt.tax, got.Tax)
		require.Equal(t, tt.total, got.Total)
	}
	inv := &InvoiceRequest{RequestedAmount: "201.00", Currency: "CNY", Preview: &InvoicePreview{TaxRate: "0"}}
	got, err := invoiceReviewAmounts(inv, "6")
	require.NoError(t, err)
	require.Equal(t, "0", got.TaxRate)
	require.Equal(t, "0.00", got.Tax)
}

func TestInvoiceDefaultTaxRateSettings(t *testing.T) {
	ctx := context.Background()
	repo := newMockSettingRepo()
	svc := &InvoiceService{settings: NewSettingService(repo, nil)}
	require.NoError(t, repo.Set(ctx, settingInvoiceTemplate, `{"seller_name":"已有开票单位"}`))
	tpl, err := svc.Template(ctx)
	require.NoError(t, err)
	require.Equal(t, "6", tpl.DefaultTaxRate)
	for _, rate := range []string{"-1", "100.01", "6.005", "1e1", "6%"} {
		require.Equal(t, "INVOICE_TAX_RATE", infraerrors.Reason(svc.SaveTemplate(ctx, InvoiceTemplate{DefaultTaxRate: rate})))
	}
	require.NoError(t, svc.SaveTemplate(ctx, InvoiceTemplate{DefaultTaxRate: " 4.50 "}))
	tpl, err = svc.Template(ctx)
	require.NoError(t, err)
	require.Equal(t, "4.5", tpl.DefaultTaxRate)
	require.NoError(t, svc.SaveTemplate(ctx, InvoiceTemplate{DefaultTaxRate: "0"}))
	require.NoError(t, svc.SaveTemplate(ctx, InvoiceTemplate{SellerName: "更新抬头"}))
	tpl, err = svc.Template(ctx)
	require.NoError(t, err)
	require.Equal(t, "0", tpl.DefaultTaxRate)
}

func TestInvoiceFinalizedPreviewCannotBeReopenedByReview(t *testing.T) {
	record := &InvoiceRequest{Status: invoicePreview, Version: 2}
	require.False(t, canReviewInvoice(record, 1))
	require.True(t, canReviewInvoice(record, 2))
	record.Status = invoiceIssue
	require.False(t, canReviewInvoice(record, 2))
	record.Status = invoiceCompleted
	require.False(t, canReviewInvoice(record, 2))
}

func TestInvoiceMailHasIntactAttachment(t *testing.T) {
	contents := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{0, 127, 33, 98, 250}, 31)...)
	kind, err := invoiceFileType(contents)
	require.NoError(t, err)
	_, err = invoiceFileType([]byte("<html><script></script>"))
	require.Error(t, err)
	msg, err := buildSMTPMessageWithAttachment(&SMTPConfig{From: "billing@example.test", Host: "localhost"},
		"recipient@example.test", "电子发票", "<p>发票见附件</p>", &emailAttachment{"invoice.pdf", kind, contents})
	require.NoError(t, err)
	message, err := mail.ReadMessage(bytes.NewReader(msg.data))
	require.NoError(t, err)
	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/mixed", mediaType)
	reader := multipart.NewReader(message.Body, params["boundary"])
	part, err := reader.NextPart()
	require.NoError(t, err)
	body, err := io.ReadAll(part)
	require.NoError(t, err)
	require.Equal(t, "<p>发票见附件</p>", string(body))
	part, err = reader.NextPart()
	require.NoError(t, err)
	require.Equal(t, "invoice.pdf", part.FileName())
	require.Equal(t, "application/pdf", part.Header.Get("Content-Type"))
	b, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
	require.NoError(t, err)
	require.Equal(t, contents, b)
	_, err = reader.NextPart()
	require.ErrorIs(t, err, io.EOF)
}
