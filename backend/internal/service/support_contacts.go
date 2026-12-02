package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	_ "golang.org/x/image/webp"
)

const supportContactsKey = "support_contacts"

const (
	supportContactLimit   = 10
	supportQRPerTypeLimit = 6
	supportQRImageLimit   = 256 * 1024
	supportQRTotalLimit   = 2 * 1024 * 1024
	supportQRMaxSide      = 1600
)

type SupportContact struct {
	Name       string   `json:"name"`
	Text       string   `json:"text"`
	SupportQRs []string `json:"support_qrs"`
	GroupQRs   []string `json:"group_qrs"`
}

func (s *SettingService) GetSupportContacts(ctx context.Context) ([]SupportContact, error) {
	value, err := s.settingRepo.GetValue(ctx, supportContactsKey)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && value == "") {
		return []SupportContact{}, nil
	}
	if err != nil {
		return nil, err
	}
	var contacts []SupportContact
	if err := json.Unmarshal([]byte(value), &contacts); err != nil {
		return nil, fmt.Errorf("read support contacts: %w", err)
	}
	if contacts == nil {
		contacts = []SupportContact{}
	}
	return contacts, nil
}

func (s *SettingService) SetSupportContacts(ctx context.Context, contacts []SupportContact) ([]SupportContact, error) {
	normalized, err := normalizeSupportContacts(contacts)
	if err != nil {
		return nil, infraerrors.BadRequest("INVALID_SUPPORT_CONTACTS", err.Error())
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	if err := s.settingRepo.Set(ctx, supportContactsKey, string(data)); err != nil {
		return nil, err
	}
	return normalized, nil
}

func normalizeSupportContacts(contacts []SupportContact) ([]SupportContact, error) {
	if len(contacts) > supportContactLimit {
		return nil, fmt.Errorf("最多配置 %d 个联系渠道", supportContactLimit)
	}
	normalized := make([]SupportContact, 0, len(contacts))
	totalBytes := 0
	for i, contact := range contacts {
		contact.Name = strings.TrimSpace(contact.Name)
		contact.Text = strings.TrimSpace(contact.Text)
		if contact.Name == "" || utf8.RuneCountInString(contact.Name) > 40 {
			return nil, fmt.Errorf("第 %d 个渠道需填写 1–40 字的名称", i+1)
		}
		if utf8.RuneCountInString(contact.Text) > 500 {
			return nil, fmt.Errorf("第 %d 个渠道的说明最多 500 字", i+1)
		}
		if contact.Text == "" && len(contact.SupportQRs)+len(contact.GroupQRs) == 0 {
			return nil, fmt.Errorf("第 %d 个渠道需填写联系方式或上传二维码", i+1)
		}
		for _, codes := range [][]string{contact.SupportQRs, contact.GroupQRs} {
			if len(codes) > supportQRPerTypeLimit {
				return nil, fmt.Errorf("第 %d 个渠道每种二维码最多 %d 张", i+1, supportQRPerTypeLimit)
			}
			for _, code := range codes {
				size, err := validateSupportQR(code)
				if err != nil {
					return nil, fmt.Errorf("第 %d 个渠道：%w", i+1, err)
				}
				totalBytes += size
				if totalBytes > supportQRTotalLimit {
					return nil, errors.New("二维码总大小不能超过 2 MB")
				}
			}
		}
		if contact.SupportQRs == nil {
			contact.SupportQRs = []string{}
		}
		if contact.GroupQRs == nil {
			contact.GroupQRs = []string{}
		}
		normalized = append(normalized, contact)
	}
	return normalized, nil
}

func validateSupportQR(value string) (int, error) {
	header, encoded, ok := strings.Cut(value, ",")
	format := ""
	switch header {
	case "data:image/png;base64":
		format = "png"
	case "data:image/jpeg;base64":
		format = "jpeg"
	case "data:image/webp;base64":
		format = "webp"
	}
	if !ok || format == "" || len(encoded) > base64.StdEncoding.EncodedLen(supportQRImageLimit) {
		return 0, errors.New("请上传 256 KB 以内的 PNG、JPG 或 WebP 图片")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) > supportQRImageLimit {
		return 0, errors.New("无法读取这张二维码，请重新上传图片")
	}
	// 仅接受本地上传的栅格图，限制尺寸后再解码，避免可执行内容和过大的图片。
	conf, decodedFormat, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || decodedFormat != format || conf.Width < 1 || conf.Height < 1 ||
		conf.Width > supportQRMaxSide || conf.Height > supportQRMaxSide {
		return 0, errors.New("图片格式或尺寸不符，宽高最多为 1600 像素")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return 0, errors.New("无法读取这张二维码，请重新上传图片")
	}
	return len(data), nil
}
