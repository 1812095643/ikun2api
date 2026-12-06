package service

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

const (
	deepSeekOCRMaxPages   = 1000
	deepSeekASRMaxSeconds = 120
	deepSeekTTSMaxChars   = 10_000
)

type DeepSeekToolRequest struct {
	ReserveUnits int
	AuditText    string
}

func (tool DeepSeekTool) ParseRequest(contentType string, body []byte) (DeepSeekToolRequest, error) {
	if len(body) == 0 {
		return DeepSeekToolRequest{}, errors.New("Request body is empty")
	}
	if limit := tool.RequestLimit(); int64(len(body)) > limit {
		return DeepSeekToolRequest{}, &http.MaxBytesError{Limit: limit}
	}
	mediaType, params, _ := mime.ParseMediaType(contentType)
	if tool == DeepSeekToolOCR || tool == DeepSeekToolASR {
		if mediaType != "multipart/form-data" || params["boundary"] == "" {
			return DeepSeekToolRequest{}, errors.New("Content-Type must be multipart/form-data with a boundary")
		}
		units, err := tool.inspectUpload(params["boundary"], body)
		return DeepSeekToolRequest{ReserveUnits: units}, err
	}
	if mediaType != "application/json" && !(contentType == "" && tool != DeepSeekToolTTS) {
		return DeepSeekToolRequest{}, errors.New("Content-Type must be application/json")
	}
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return DeepSeekToolRequest{}, errors.New("Request body must be a JSON object")
	}
	field := "query"
	switch tool {
	case DeepSeekToolSearch:
	case DeepSeekToolFetch:
		field = "url"
	case DeepSeekToolTTS:
		field = "text"
	default:
		return DeepSeekToolRequest{}, errors.New("Unsupported tool")
	}
	if duplicateDeepSeekToolField(body, field) || tool == DeepSeekToolSearch && duplicateDeepSeekToolField(body, "ori_question") {
		return DeepSeekToolRequest{}, errors.New("Tool fields must not be declared more than once")
	}
	value := gjson.GetBytes(body, field)
	if value.Type != gjson.String || strings.TrimSpace(value.Str) == "" {
		return DeepSeekToolRequest{}, errors.New(field + " is required and must not be empty")
	}
	units, auditText := 1, value.Str
	switch tool {
	case DeepSeekToolSearch:
		original := gjson.GetBytes(body, "ori_question")
		if utf8.RuneCountInString(value.Str) > 128 ||
			original.Exists() && original.Type != gjson.Null && (original.Type != gjson.String || utf8.RuneCountInString(original.Str) > 128) {
			return DeepSeekToolRequest{}, errors.New("query and ori_question must be strings of at most 128 characters")
		}
		if original.Type == gjson.String {
			auditText += "\n" + original.Str
		}
	case DeepSeekToolFetch:
		u, err := url.Parse(value.Str)
		if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || utf8.RuneCountInString(value.Str) > 8192 {
			return DeepSeekToolRequest{}, errors.New("url must be an HTTP or HTTPS URL without credentials and at most 8192 characters")
		}
	case DeepSeekToolTTS:
		units = countDeepSeekTTSCharacters(value.Str)
		if units > deepSeekTTSMaxChars {
			return DeepSeekToolRequest{}, errors.New("text exceeds the 10,000 billable character limit")
		}
	}
	return DeepSeekToolRequest{ReserveUnits: units, AuditText: auditText}, nil
}

func duplicateDeepSeekToolField(body []byte, field string) bool {
	count := 0
	gjson.ParseBytes(body).ForEach(func(k, _ gjson.Result) bool {
		if strings.EqualFold(k.Str, field) {
			count++
		}
		return count < 2
	})
	return count > 1
}

func countDeepSeekTTSCharacters(text string) int {
	count := 0
	for _, ch := range text {
		count++
		if unicode.Is(unicode.Han, ch) {
			count++
		}
	}
	return count
}

func (tool DeepSeekTool) inspectUpload(boundary string, body []byte) (int, error) {
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	fileLimit, units := int64(8<<20), deepSeekASRMaxSeconds
	if tool == DeepSeekToolOCR {
		fileLimit, units = 100<<20, deepSeekOCRMaxPages
	}
	found := false
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, errors.New("Invalid multipart request")
		}
		if part.FormName() != "file" {
			continue
		}
		if found || part.FileName() == "" || part.Header.Get("Content-Transfer-Encoding") != "" {
			return 0, errors.New("Provide exactly one file part with a file name")
		}
		found = true
		var header [12]byte
		n, readErr := io.ReadFull(part, header[:])
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return 0, errors.New("Invalid file upload")
		}
		if n == 0 {
			return 0, errors.New("file must not be empty")
		}
		remaining, err := io.Copy(io.Discard, io.LimitReader(part, fileLimit-int64(n)+1))
		if err != nil {
			return 0, errors.New("Invalid file upload")
		}
		if remaining+int64(n) > fileLimit {
			return 0, &http.MaxBytesError{Limit: fileLimit}
		}
		// 单张图片只预留一页；多页文档无法仅凭上传字节可靠获知页数，按上限预留。
		if tool == DeepSeekToolOCR && (bytes.HasPrefix(header[:n], []byte("\x89PNG\r\n\x1a\n")) ||
			bytes.HasPrefix(header[:n], []byte("\xff\xd8\xff"))) {
			units = 1
		}
	}
	if !found {
		return 0, errors.New("file is required")
	}
	return units, nil
}
