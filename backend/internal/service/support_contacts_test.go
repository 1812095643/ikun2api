//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

type supportContactsRepo struct {
	SettingRepository
	value string
}

func (r *supportContactsRepo) GetValue(_ context.Context, key string) (string, error) {
	if key != supportContactsKey || r.value == "" {
		return "", ErrSettingNotFound
	}
	return r.value, nil
}

func (r *supportContactsRepo) Set(_ context.Context, key, value string) error {
	if key != supportContactsKey {
		return ErrSettingNotFound
	}
	r.value = value
	return nil
}

func sampleSupportPNG(t *testing.T, width int) string {
	t.Helper()
	var data bytes.Buffer
	require.NoError(t, png.Encode(&data, image.NewGray(image.Rect(0, 0, width, 16))))
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestSupportContacts_RoundTripAndClear(t *testing.T) {
	repo := &supportContactsRepo{}
	svc := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	empty, err := svc.GetSupportContacts(ctx)
	require.NoError(t, err)
	require.Equal(t, []SupportContact{}, empty)

	png := sampleSupportPNG(t, 16)
	items, err := svc.SetSupportContacts(ctx, []SupportContact{
		{Name: " QQ ", Text: " 客服与群号 ", SupportQRs: []string{png, png}, GroupQRs: []string{png, png}},
		{Name: "Telegram", Text: "联系说明"},
	})
	require.NoError(t, err)
	require.Equal(t, "QQ", items[0].Name)
	require.Equal(t, "客服与群号", items[0].Text)
	require.Len(t, items[0].SupportQRs, 2)
	require.Len(t, items[0].GroupQRs, 2)
	require.NotNil(t, items[1].GroupQRs)
	saved, err := svc.GetSupportContacts(ctx)
	require.NoError(t, err)
	require.Equal(t, items, saved)

	_, err = svc.SetSupportContacts(ctx, nil)
	require.NoError(t, err)
	saved, err = svc.GetSupportContacts(ctx)
	require.NoError(t, err)
	require.Equal(t, []SupportContact{}, saved)
}

func TestSupportContacts_RejectInvalidImagesWithoutReplacingSavedContacts(t *testing.T) {
	repo := &supportContactsRepo{}
	svc := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	saved, err := svc.SetSupportContacts(ctx, []SupportContact{{Name: "微信", Text: "联系说明"}})
	require.NoError(t, err)
	png := sampleSupportPNG(t, 16)
	for _, invalid := range [][]string{
		{"data:image/svg+xml;base64,PHN2Zy8+"},
		{"https://example.test/qr.png"},
		{"data:image/png;base64,AAAA"},
		{sampleSupportPNG(t, supportQRMaxSide+1)},
		{png, png, png, png, png, png, png},
	} {
		_, err := svc.SetSupportContacts(ctx, []SupportContact{{Name: "微信", GroupQRs: invalid}})
		require.Error(t, err)
		current, err := svc.GetSupportContacts(ctx)
		require.NoError(t, err)
		require.Equal(t, saved, current)
	}
}
