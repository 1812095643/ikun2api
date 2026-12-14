package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

type chatInput struct {
	OfferID  string `json:"offer_id"`
	Version  string `json:"pricing_version"`
	Funding  string `json:"funding_source"`
	Attempt  string `json:"attempt_id"`
	Messages []struct {
		Role   string   `json:"role"`
		Text   string   `json:"text"`
		Images []string `json:"images"`
	} `json:"messages"`
	Options struct {
		MaxOutput   *int64   `json:"max_output"`
		Temperature *float64 `json:"temperature"`
		TopP        *float64 `json:"top_p"`
		Effort      string   `json:"effort"`
	} `json:"options"`
}

var errChatInput = errors.New("invalid chat input")

func readChatInput(r io.Reader) (*chatInput, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var in chatInput
	if err := dec.Decode(&in); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || len(in.Messages) == 0 || len(in.OfferID) != 32 || len(in.Version) != 32 {
		return nil, errChatInput
	}
	id, err := uuid.Parse(in.Attempt)
	if err != nil || id.Version() != 4 || id.String() != in.Attempt {
		return nil, errChatInput
	}
	return &in, nil
}

func chatImageOK(data string) bool {
	prefix, encoded, found := strings.Cut(data, ",")
	if !found || len(encoded) > base64.StdEncoding.EncodedLen(10<<20) {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > 10<<20 {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && (format == "png" || format == "jpeg" || format == "webp") && prefix == "data:image/"+format+";base64" && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= 16_000_000
}

// 从白名单字段构造全新的网关请求。客户端不能传上游工具、远程图片地址或会话引用。
func (in *chatInput) gatewayBody(offer webChatOffer) ([]byte, error) {
	meta := offer.Model.Metadata
	opts := in.Options
	if meta == nil || (opts.Effort != "" && !slices.Contains(offer.Efforts, opts.Effort)) {
		return nil, errChatInput
	}
	body := map[string]any{"model": offer.Model.Name, "stream": true, "stream_options": map[string]bool{"include_usage": true}, "store": false}
	if opts.Effort != "" {
		body["reasoning_effort"] = opts.Effort
	}
	if opts.Temperature != nil {
		if !offer.Sampling || *opts.Temperature < 0 || *opts.Temperature > 2 {
			return nil, errChatInput
		}
		body["temperature"] = *opts.Temperature
	}
	if opts.TopP != nil {
		if !offer.Sampling || *opts.TopP <= 0 || *opts.TopP > 1 {
			return nil, errChatInput
		}
		body["top_p"] = *opts.TopP
	}
	if opts.MaxOutput != nil {
		n := *opts.MaxOutput
		limit := meta.ContextWindow
		if limit == 0 {
			limit = meta.CatalogContext
		}
		if n <= 0 || n >= limit || (meta.MaxOutputTokens > 0 && n > meta.MaxOutputTokens) {
			return nil, errChatInput
		}
		if offer.Group.Platform == service.PlatformOpenAI {
			body["max_completion_tokens"] = n
		} else {
			body["max_tokens"] = n
		}
	}
	var messages []map[string]any
	next := "user"
	for i, m := range in.Messages {
		if !(i == 0 && m.Role == "system") {
			if m.Role != next {
				return nil, errChatInput
			}
			if m.Role == "user" {
				next = "assistant"
			} else {
				next = "user"
			}
		}
		if len(m.Images) == 0 && strings.TrimSpace(m.Text) == "" {
			return nil, errChatInput
		}
		item := map[string]any{"role": m.Role, "content": m.Text}
		if len(m.Images) > 0 {
			if i != len(in.Messages)-1 || m.Role != "user" || len(m.Images) > 5 || !slices.Contains(meta.Capabilities, "vision") {
				return nil, errChatInput
			}
			parts := []map[string]any{}
			if m.Text != "" {
				parts = append(parts, map[string]any{"type": "text", "text": m.Text})
			}
			for _, src := range m.Images {
				if !chatImageOK(src) {
					return nil, errChatInput
				}
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": src}})
			}
			item["content"] = parts
		}
		messages = append(messages, item)
	}
	if next != "assistant" {
		return nil, errChatInput
	}
	body["messages"] = messages
	return json.Marshal(body)
}
