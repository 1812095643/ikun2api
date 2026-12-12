//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/stretchr/testify/require"
)

func TestUserWebhookDispatchesBalanceCrossingWithoutSMTP(t *testing.T) {
	db, sql, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	settings := newMockSettingRepo()
	require.NoError(t, settings.Set(context.Background(), SettingKeyBalanceLowNotifyEnabled, "true"))
	require.NoError(t, settings.Set(context.Background(), SettingKeyBalanceLowNotifyThreshold, "5"))
	cipher := reversibleEncryptor{}
	endpoint, err := cipher.Encrypt("https://receiver.example.test/notify")
	require.NoError(t, err)
	sql.ExpectQuery("SELECT kind, endpoint_cipher, secret_cipher, destination_cipher FROM user_notification_webhooks WHERE user_id").
		WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"kind", "endpoint_cipher", "secret_cipher", "destination_cipher"}).AddRow("webhook", endpoint, "", ""))

	webhooks := NewUserWebhookService(db, cipher, settings, nil)
	sent := make(chan map[string]any, 1)
	webhooks.sender.Client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var payload map[string]any
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		sent <- payload
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})
	svc := NewBalanceNotifyService(nil, settings, nil)
	defer svc.Stop()
	svc.userWebhooks = webhooks
	user := &User{ID: 10, Email: "local@example.com", BalanceNotifyEnabled: true}
	svc.CheckBalanceAfterDeduction(context.Background(), user, 7, 3)
	svc.CheckBalanceAfterDeduction(context.Background(), user, 4, 1)

	select {
	case payload := <-sent:
		require.Equal(t, "balance_low", payload["event_type"])
		require.Equal(t, map[string]any{"balance": float64(4), "threshold": float64(5), "currency": "USD"}, payload["event"])
		require.NotContains(t, payload, "email")
	default:
		t.Fatal("未发送余额提醒")
	}
	require.NoError(t, sql.ExpectationsWereMet())
}

func TestUserWebhookRejectsUnsafeEndpointsAndUnrelatedRobotDomains(t *testing.T) {
	for _, endpoint := range []string{
		"http://receiver.example.test/notify",
		"https://localhost/notify",
		"https://127.0.0.1/notify",
		"https://[fd00::1]/notify",
		"https://receiver.example.test/notify#fragment",
	} {
		_, err := normalizeUserWebhookEndpoint("webhook", endpoint)
		require.ErrorIs(t, err, errPersonalWebhookEndpoint)
	}
	_, err := normalizeUserWebhookEndpoint("feishu_webhook", "https://receiver.example.test/notify")
	require.ErrorIs(t, err, errPersonalWebhookEndpoint)
	_, err = normalizeUserWebhookEndpoint("wecom", "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=example")
	require.NoError(t, err)
	_, err = normalizeUserWebhookEndpoint("lark_webhook", "https://open.larksuite.com/open-apis/bot/v2/hook/example")
	require.NoError(t, err)
}

func TestUserWebhookTelegramConfigurationPreservesSavedCredential(t *testing.T) {
	db, sql, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	cipher := reversibleEncryptor{}
	webhooks := NewUserWebhookService(db, cipher, nil, nil)

	token := "12345:test_token_123"
	first := &UserWebhookDestination{Address: "-1001234567", ThreadID: "07"}
	want := UserWebhookDestination{Address: first.Address, ThreadID: "7"}
	raw, err := json.Marshal(want)
	require.NoError(t, err)
	encryptedDestination, err := cipher.Encrypt(string(raw))
	require.NoError(t, err)
	encryptedToken, err := cipher.Encrypt(token)
	require.NoError(t, err)
	columns := []string{"secret_configured", "enabled", "destination_cipher"}
	sql.ExpectQuery("INSERT INTO user_notification_webhooks").
		WithArgs(int64(10), "telegram", nil, encryptedToken, encryptedDestination, true).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(true, true, encryptedDestination))

	status, err := webhooks.Update(context.Background(), 10, "telegram", UserWebhookUpdate{
		Enabled: true, Destination: first, Credential: &token,
	})
	require.NoError(t, err)
	require.Equal(t, &want, status.Destination)
	require.True(t, status.SecretConfigured)

	next := &UserWebhookDestination{Address: "@channel"}
	raw, err = json.Marshal(next)
	require.NoError(t, err)
	newDestination, err := cipher.Encrypt(string(raw))
	require.NoError(t, err)
	sql.ExpectQuery("UPDATE user_notification_webhooks").
		WithArgs(int64(10), "telegram", true, nil, newDestination).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(true, true, newDestination))
	status, err = webhooks.Update(context.Background(), 10, "telegram", UserWebhookUpdate{Enabled: true, Destination: next})
	require.NoError(t, err)
	require.Equal(t, next, status.Destination)
	require.True(t, status.SecretConfigured)
	require.NoError(t, sql.ExpectationsWereMet())
}

func TestUserWebhookAppTokensStayWithTheirOwnCredentials(t *testing.T) {
	cipher := reversibleEncryptor{}
	webhooks := NewUserWebhookService(nil, cipher, nil, nil)
	var authorizations []string
	tokenRequests := 0
	webhooks.sender.Client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		payload := `{"processQueryKey":"message"}`
		if req.URL.Path == "/v1.0/oauth2/accessToken" {
			tokenRequests++
			var auth map[string]string
			if err := json.NewDecoder(req.Body).Decode(&auth); err != nil {
				return nil, err
			}
			payload = fmt.Sprintf(`{"accessToken":%q,"expireIn":3600}`, "access-"+auth["appSecret"])
		} else {
			authorizations = append(authorizations, req.Header.Get("x-acs-dingtalk-access-token"))
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
	})
	for _, account := range []string{"one", "two", "rotated"} {
		raw, err := json.Marshal(UserWebhookDestination{Address: "group-id", Type: "group", AppID: "app", RobotCode: "robot"})
		require.NoError(t, err)
		destination, err := cipher.Encrypt(string(raw))
		require.NoError(t, err)
		secret, err := cipher.Encrypt(account)
		require.NoError(t, err)
		require.NoError(t, webhooks.send(context.Background(), personalWebhookTarget{
			kind: "dingtalk", destinationCipher: destination, secretCipher: secret,
		}, notify.Message{Kind: "test", Title: "测试"}))
	}
	require.Equal(t, 3, tokenRequests)
	require.Equal(t, []string{"access-one", "access-two", "access-rotated"}, authorizations)
}
