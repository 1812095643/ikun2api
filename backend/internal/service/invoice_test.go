//go:build unit

package service

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"testing"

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
