package claudeweb

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

const MaxImageBytes = 20 << 20

func imageSource(block map[string]any) (string, error) {
	source, ok := block["source"].(map[string]any)
	if !ok {
		return "", &RequestError{Message: "image.source must be an object."}
	}
	kind, _ := source["type"].(string)
	if kind == "url" {
		address, _ := source["url"].(string)
		if strings.TrimSpace(address) == "" {
			return "", &RequestError{Message: "image.source.url is required."}
		}
		return address, nil
	}
	data, _ := source["data"].(string)
	media, _ := source["media_type"].(string)
	if kind != "base64" || data == "" || len(data) > (MaxImageBytes+2)/3*4 {
		return "", &RequestError{Message: "image.source must contain valid base64 data or a URL."}
	}
	return "data:" + media + ";base64," + data, nil
}

func DecodeImage(data string) ([]byte, error) {
	if strings.HasPrefix(data, "data:") {
		_, payload, ok := strings.Cut(data, ",")
		if !ok {
			return nil, &RequestError{Message: "Image data URL is malformed."}
		}
		data = payload
	}
	raw, err := io.ReadAll(io.LimitReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(data)), MaxImageBytes+1))
	if err != nil {
		return nil, &RequestError{Message: "Image base64 data is invalid."}
	}
	return ValidateImage(raw)
}

func ValidateImage(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw) > MaxImageBytes {
		return nil, &RequestError{Message: "Image size must be between 1 byte and 20 MB."}
	}
	switch http.DetectContentType(raw) {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return raw, nil
	default:
		return nil, &RequestError{Message: "Unsupported image format. Use JPEG, PNG, WebP or GIF."}
	}
}

// 两种 PDF 来源分别校验，下载与上传阶段再核对实际内容和大小。
func pdfSource(block map[string]any) (PDFSource, error) {
	source, _ := block["source"].(map[string]any)
	if source["type"] == "url" {
		address, _ := source["url"].(string)
		if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
			return PDFSource{}, &RequestError{Message: "Document URL must use HTTPS or HTTP."}
		}
		return PDFSource{URL: address}, nil
	}
	data, _ := source["data"].(string)
	if source["type"] != "base64" || source["media_type"] != "application/pdf" || data == "" || len(data) > ((MaxImageBytes+2)/3)*4 {
		return PDFSource{}, &RequestError{Message: "Use a base64 PDF document of up to 20 MB."}
	}
	return PDFSource{Data: data}, nil
}

func (c *ClaudeAI) UploadPDF(data string) (string, error) {
	if len(data) > ((MaxImageBytes+2)/3)*4 {
		return "", &RequestError{Message: "PDF exceeds the 20 MB limit."}
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", &RequestError{Message: "The document must contain a valid base64 PDF."}
	}
	return c.UploadPDFBytes(raw)
}

func (c *ClaudeAI) UploadPDFBytes(raw []byte) (string, error) {
	if len(raw) > MaxImageBytes || !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return "", &RequestError{Message: "Supply a valid PDF of up to 20 MB."}
	}
	return c.uploadAttachment("document.pdf", raw)
}

func (c *ClaudeAI) UploadFile(images [][]byte) ([]string, error) {
	files := make([]string, 0, len(images))
	for _, raw := range images {
		if _, err := ValidateImage(raw); err != nil {
			return nil, err
		}
		id, err := c.uploadAttachment("image", raw)
		if err != nil {
			return nil, err
		}
		files = append(files, id)
	}
	return files, nil
}

func (c *ClaudeAI) uploadAttachment(name string, raw []byte) (string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(raw); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	req, err := c.request(http.MethodPost, claudeAIBaseURL+"/api/"+c.orgUUID+"/upload", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", writer.FormDataContentType())
	req.Header.Set("referer", claudeAIBaseURL+"/new")
	response, err := c.do(req)
	if err != nil {
		return "", err
	}
	payload, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	_ = response.Body.Close()
	if readErr != nil {
		return "", readErr
	}
	if response.StatusCode != http.StatusOK {
		return "", upstreamHTTPResponseError("upload", response, payload, "Upstream file upload failed.")
	}
	var file struct {
		ID string `json:"file_uuid"`
	}
	if json.Unmarshal(payload, &file) != nil || file.ID == "" {
		return "", &CompletionError{StatusCode: http.StatusBadGateway, UpstreamStage: "upload", Err: io.ErrUnexpectedEOF}
	}
	return file.ID, nil
}
