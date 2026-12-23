package service

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

type smtpMessage struct {
	envelopeFrom string
	envelopeTo   string
	data         []byte
}

type emailAttachment struct {
	filename    string
	contentType string
	content     []byte
}

func buildSMTPMessage(config *SMTPConfig, to, subject, body string) (smtpMessage, error) {
	return buildSMTPMessageWithAttachment(config, to, subject, body, nil)
}

func buildSMTPMessageWithAttachment(config *SMTPConfig, to, subject, body string, file *emailAttachment) (smtpMessage, error) {
	return buildSMTPMessageWithPart(config, to, subject, body, file, "")
}

func buildSMTPMessageWithPart(config *SMTPConfig, to, subject, body string, file *emailAttachment, contentID string) (smtpMessage, error) {
	if config == nil {
		return smtpMessage{}, errors.New("missing SMTP configuration")
	}

	fromAddress, err := parseSMTPAddress(config.From, "from")
	if err != nil {
		return smtpMessage{}, err
	}
	recipientAddress, err := parseSMTPAddress(to, "recipient")
	if err != nil {
		return smtpMessage{}, err
	}
	messageID, err := generateEmailMessageID(fromAddress.Address, config.Host)
	if err != nil {
		return smtpMessage{}, fmt.Errorf("generate message ID: %w", err)
	}

	fromName := sanitizeEmailHeader(config.FromName)
	if strings.TrimSpace(fromName) == "" {
		fromName = fromAddress.Name
	}
	fromHeader := (&mail.Address{
		Name:    fromName,
		Address: fromAddress.Address,
	}).String()
	toHeader := (&mail.Address{
		Name:    recipientAddress.Name,
		Address: recipientAddress.Address,
	}).String()
	subjectHeader := mime.QEncoding.Encode("UTF-8", sanitizeEmailHeader(subject))

	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\n", fromHeader)
	fmt.Fprintf(&message, "To: %s\r\n", toHeader)
	fmt.Fprintf(&message, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&message, "Message-ID: %s\r\n", messageID)
	fmt.Fprintf(&message, "Subject: %s\r\n", subjectHeader)
	fmt.Fprint(&message, "MIME-Version: 1.0\r\n")
	if file == nil {
		fmt.Fprint(&message, "Content-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		if err := writeEmailBody(&message, body); err != nil {
			return smtpMessage{}, err
		}
	} else if err := writeEmailAttachment(&message, body, *file, contentID); err != nil {
		return smtpMessage{}, err
	}

	return smtpMessage{
		envelopeFrom: fromAddress.Address,
		envelopeTo:   recipientAddress.Address,
		data:         message.Bytes(),
	}, nil
}

func writeEmailBody(w io.Writer, body string) error {
	encoder := quotedprintable.NewWriter(w)
	if _, err := io.WriteString(encoder, body); err != nil {
		return err
	}
	return encoder.Close()
}

func writeEmailAttachment(message *bytes.Buffer, body string, file emailAttachment, contentID string) error {
	// 内嵌站点图与 HTML 组成 related，发票等普通附件仍保持 mixed。
	mediaType, disposition := "multipart/mixed", "attachment"
	if contentID != "" {
		mediaType, disposition = "multipart/related", "inline"
	}
	mixed := multipart.NewWriter(message)
	params := map[string]string{"boundary": mixed.Boundary()}
	if contentID != "" {
		params["type"] = "text/html"
	}
	fmt.Fprintf(message, "Content-Type: %s\r\n\r\n", mime.FormatMediaType(mediaType, params))
	bodyPart, err := mixed.CreatePart(textproto.MIMEHeader{
		"Content-Type": {"text/html; charset=UTF-8"}, "Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	if err := writeEmailBody(bodyPart, body); err != nil {
		return err
	}
	header := textproto.MIMEHeader{
		"Content-Type": {file.contentType}, "Content-Transfer-Encoding": {"base64"},
		"Content-Disposition": {mime.FormatMediaType(disposition, map[string]string{"filename": file.filename})},
	}
	if contentID != "" {
		header.Set("Content-ID", "<"+contentID+">")
	}
	attachment, err := mixed.CreatePart(header)
	if err != nil {
		return err
	}
	// 57 字节的原文编码为一行不超过 76 字符的 MIME Base64。
	content := file.content
	var line [78]byte
	for len(content) > 0 {
		n := min(57, len(content))
		width := base64.StdEncoding.EncodedLen(n)
		base64.StdEncoding.Encode(line[:width], content[:n])
		line[width], line[width+1] = '\r', '\n'
		if _, err := attachment.Write(line[:width+2]); err != nil {
			return err
		}
		content = content[n:]
	}
	return mixed.Close()
}

func parseSMTPAddress(value, field string) (*mail.Address, error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, fmt.Errorf("invalid SMTP %s address: contains a line break", field)
	}

	cleaned := strings.TrimSpace(value)
	address, err := mail.ParseAddress(cleaned)
	if err != nil || strings.TrimSpace(address.Address) == "" {
		if err == nil {
			err = fmt.Errorf("address is empty")
		}
		return nil, fmt.Errorf("invalid SMTP %s address: %w", field, err)
	}
	return address, nil
}

func generateEmailMessageID(fromAddress, smtpHost string) (string, error) {
	randomID := make([]byte, 16)
	if _, err := rand.Read(randomID); err != nil {
		return "", err
	}

	domain := strings.TrimSpace(sanitizeEmailHeader(smtpHost))
	if at := strings.LastIndexByte(fromAddress, '@'); at >= 0 && at < len(fromAddress)-1 {
		domain = fromAddress[at+1:]
	}
	domain = strings.Trim(domain, "[]<>")
	if domain == "" {
		domain = "localhost"
	}

	return fmt.Sprintf("<%s@%s>", hex.EncodeToString(randomID), domain), nil
}
