package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/middleware"
	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
)

var (
	personalWebhookKinds          = []string{"telegram", "dingtalk", "feishu_webhook", "feishu_app", "lark_webhook", "lark_app", "wecom", "qq", "webhook"}
	telegramPersonalBotToken      = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{10,128}$`)
	telegramPersonalChannel       = regexp.MustCompile(`^@[A-Za-z0-9_]{1,64}$`)
	qqPersonalDestination         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)
	errPersonalWebhookKind        = infraerrors.BadRequest("NOTIFY_WEBHOOK_KIND", "请选择受支持的推送渠道")
	errPersonalWebhookEndpoint    = infraerrors.BadRequest("NOTIFY_WEBHOOK_URL", "请填写该渠道可公网访问的 HTTPS Webhook 地址")
	errPersonalWebhookSecret      = infraerrors.BadRequest("NOTIFY_WEBHOOK_SECRET", "请检查签名密钥的长度和格式")
	errPersonalWebhookCredential  = infraerrors.BadRequest("NOTIFY_WEBHOOK_CREDENTIAL", "请检查机器人令牌或应用密钥")
	errPersonalWebhookDestination = infraerrors.BadRequest("NOTIFY_WEBHOOK_DESTINATION", "请检查应用信息与接收对象")
	errPersonalWebhookMissing     = infraerrors.NotFound("NOTIFY_WEBHOOK_MISSING", "请先填写并保存完整的推送配置")
	errPersonalWebhookDelivery    = infraerrors.New(http.StatusBadGateway, "NOTIFY_WEBHOOK_DELIVERY", "接收方未确认收到，请检查机器人权限和推送配置")
	errPersonalWebhookThrottled   = infraerrors.TooManyRequests("NOTIFY_WEBHOOK_RATE_LIMIT", "测试发送太频繁，请稍后再试")
	errPersonalWebhookUnavailable = infraerrors.ServiceUnavailable("NOTIFY_WEBHOOK_UNAVAILABLE", "Webhook 暂时无法使用，请稍后再试")
	personalWebhookSpecialNets    = mustParseCIDRs([]string{
		"192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	})
	personalWebhookIPv6Unicast = mustParseCIDRs([]string{"2000::/3"})[0]
)

type UserWebhookStatus struct {
	Kind             string                  `json:"kind"`
	Configured       bool                    `json:"configured"`
	SecretConfigured bool                    `json:"secret_configured"`
	Enabled          bool                    `json:"enabled"`
	Destination      *UserWebhookDestination `json:"destination,omitempty"`
}

type UserWebhookDestination struct {
	Address   string `json:"address"`
	Type      string `json:"type,omitempty"`
	ThreadID  string `json:"thread_id,omitempty"`
	AppID     string `json:"app_id,omitempty"`
	RobotCode string `json:"robot_code,omitempty"`
}

type UserWebhookUpdate struct {
	URL           *string                 `json:"url"`
	SigningSecret *string                 `json:"signing_secret"`
	Credential    *string                 `json:"credential"`
	Destination   *UserWebhookDestination `json:"destination"`
	Enabled       bool                    `json:"enabled"`
}

type UserWebhookService struct {
	db       *sql.DB
	cipher   SecretEncryptor
	settings SettingRepository
	sender   *notify.Sender
	limiter  *middleware.RateLimiter
}

func NewUserWebhookService(db *sql.DB, cipher SecretEncryptor, settings SettingRepository, redisClient *redis.Client) *UserWebhookService {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialCheckedAddress(ctx, network, address, isBlockedUserWebhookIP)
		},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     45 * time.Second,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	return &UserWebhookService{
		db: db, cipher: cipher, settings: settings, limiter: middleware.NewRateLimiter(redisClient),
		sender: &notify.Sender{Client: &http.Client{
			Timeout: 5 * time.Second, Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}},
	}
}

func isBlockedUserWebhookIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || isPrivateIP(ip) || (ip.To4() == nil && !personalWebhookIPv6Unicast.Contains(ip)) {
		return true
	}
	for _, prefix := range personalWebhookSpecialNets {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func normalizeUserWebhookEndpoint(kind, raw string) (string, error) {
	endpoint := strings.TrimSpace(raw)
	if len(endpoint) > 2048 || notify.ValidateEndpoint(kind, endpoint) != nil {
		return "", errPersonalWebhookEndpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Fragment != "" {
		return "", errPersonalWebhookEndpoint
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	ip := net.ParseIP(host)
	if isBlockedHostname(host) || (ip == nil && !strings.Contains(host, ".")) || (ip != nil && isBlockedUserWebhookIP(ip)) {
		return "", errPersonalWebhookEndpoint
	}
	return endpoint, nil
}

func validUserWebhookKind(kind string) bool {
	return slices.Contains(personalWebhookKinds, kind)
}

func userWebhookUsesURL(kind string) bool {
	switch kind {
	case "webhook", "feishu_webhook", "lark_webhook", "wecom":
		return true
	default:
		return false
	}
}

func normalizeUserWebhookDestination(kind string, raw UserWebhookDestination) (UserWebhookDestination, error) {
	dest := UserWebhookDestination{Address: strings.TrimSpace(raw.Address)}
	if dest.Address == "" || len(dest.Address) > 256 || strings.ContainsAny(dest.Address, "\r\n\x00") {
		return UserWebhookDestination{}, errPersonalWebhookDestination
	}
	if kind == "telegram" {
		id, err := strconv.ParseInt(dest.Address, 10, 64)
		if (err != nil || id == 0) && !telegramPersonalChannel.MatchString(dest.Address) {
			return UserWebhookDestination{}, errPersonalWebhookDestination
		}
		if thread := strings.TrimSpace(raw.ThreadID); thread != "" {
			id, err := strconv.ParseInt(thread, 10, 64)
			if err != nil || id < 1 {
				return UserWebhookDestination{}, errPersonalWebhookDestination
			}
			dest.ThreadID = strconv.FormatInt(id, 10)
		}
		return dest, nil
	}
	dest.AppID = strings.TrimSpace(raw.AppID)
	if dest.AppID == "" || len(dest.AppID) > 256 || strings.ContainsAny(dest.AppID, " \r\n\t\x00") {
		return UserWebhookDestination{}, errPersonalWebhookDestination
	}
	dest.Type = strings.TrimSpace(raw.Type)
	if kind == "feishu_app" || kind == "lark_app" {
		switch dest.Type {
		case "chat_id", "open_id", "user_id":
			return dest, nil
		}
		return UserWebhookDestination{}, errPersonalWebhookDestination
	}
	if dest.Type != "group" && dest.Type != "user" {
		return UserWebhookDestination{}, errPersonalWebhookDestination
	}
	if kind == "dingtalk" {
		dest.RobotCode = strings.TrimSpace(raw.RobotCode)
		if dest.RobotCode == "" || len(dest.RobotCode) > 256 || strings.ContainsAny(dest.RobotCode, "\r\n\x00") {
			return UserWebhookDestination{}, errPersonalWebhookDestination
		}
	}
	if kind == "qq" && !qqPersonalDestination.MatchString(dest.Address) {
		return UserWebhookDestination{}, errPersonalWebhookDestination
	}
	return dest, nil
}

func (s *UserWebhookService) decodeDestination(ciphertext string) (*UserWebhookDestination, error) {
	if ciphertext == "" {
		return nil, nil
	}
	raw, err := s.cipher.Decrypt(ciphertext)
	if err != nil {
		return nil, errPersonalWebhookUnavailable
	}
	var dest UserWebhookDestination
	if json.Unmarshal([]byte(raw), &dest) != nil {
		return nil, errPersonalWebhookUnavailable
	}
	return &dest, nil
}

func (s *UserWebhookService) List(ctx context.Context, userID int64) ([]UserWebhookStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT kind, secret_cipher <> '', enabled, destination_cipher FROM user_notification_webhooks WHERE user_id = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := make(map[string]UserWebhookStatus, len(personalWebhookKinds))
	for rows.Next() {
		status := UserWebhookStatus{Configured: true}
		var destinationCipher string
		if err := rows.Scan(&status.Kind, &status.SecretConfigured, &status.Enabled, &destinationCipher); err != nil {
			return nil, err
		}
		status.Destination, err = s.decodeDestination(destinationCipher)
		if err != nil {
			return nil, err
		}
		saved[status.Kind] = status
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	statuses := make([]UserWebhookStatus, 0, len(personalWebhookKinds))
	for _, kind := range personalWebhookKinds {
		status := saved[kind]
		status.Kind = kind
		statuses = append(statuses, status)
	}
	return statuses, nil
}

func (s *UserWebhookService) Update(ctx context.Context, userID int64, kind string, input UserWebhookUpdate) (UserWebhookStatus, error) {
	if !validUserWebhookKind(kind) {
		return UserWebhookStatus{}, errPersonalWebhookKind
	}
	usesURL := userWebhookUsesURL(kind)
	if usesURL && (input.Destination != nil || input.Credential != nil) ||
		!usesURL && (input.URL != nil || input.SigningSecret != nil) {
		return UserWebhookStatus{}, errPersonalWebhookDestination
	}
	var endpointCipher, secretCipher, destinationCipher *string
	if input.SigningSecret != nil {
		secret := strings.TrimSpace(*input.SigningSecret)
		if len(secret) > 512 || strings.ContainsAny(secret, "\r\n\x00") || (kind == "wecom" && secret != "") {
			return UserWebhookStatus{}, errPersonalWebhookSecret
		}
		encrypted := ""
		if secret != "" {
			var err error
			encrypted, err = s.cipher.Encrypt(secret)
			if err != nil {
				return UserWebhookStatus{}, errPersonalWebhookUnavailable
			}
		}
		secretCipher = &encrypted
	}

	if input.URL != nil {
		endpoint, err := normalizeUserWebhookEndpoint(kind, *input.URL)
		if err != nil {
			return UserWebhookStatus{}, err
		}
		encrypted, err := s.cipher.Encrypt(endpoint)
		if err != nil {
			return UserWebhookStatus{}, errPersonalWebhookUnavailable
		}
		endpointCipher = &encrypted
	}
	if input.Credential != nil {
		credential := strings.TrimSpace(*input.Credential)
		if credential == "" || len(credential) > 512 || strings.ContainsAny(credential, "\r\n\x00") ||
			kind == "telegram" && !telegramPersonalBotToken.MatchString(credential) {
			return UserWebhookStatus{}, errPersonalWebhookCredential
		}
		encrypted, err := s.cipher.Encrypt(credential)
		if err != nil {
			return UserWebhookStatus{}, errPersonalWebhookUnavailable
		}
		secretCipher = &encrypted
	}
	if input.Destination != nil {
		destination, err := normalizeUserWebhookDestination(kind, *input.Destination)
		if err != nil {
			return UserWebhookStatus{}, err
		}
		raw, err := json.Marshal(destination)
		if err != nil {
			return UserWebhookStatus{}, err
		}
		encrypted, err := s.cipher.Encrypt(string(raw))
		if err != nil {
			return UserWebhookStatus{}, errPersonalWebhookUnavailable
		}
		destinationCipher = &encrypted
	}

	var row *sql.Row
	if endpointCipher == nil && (destinationCipher == nil || secretCipher == nil) {
		row = s.db.QueryRowContext(ctx, `
			UPDATE user_notification_webhooks
			SET enabled = $3, secret_cipher = COALESCE($4, secret_cipher), destination_cipher = COALESCE($5, destination_cipher)
			WHERE user_id = $1 AND kind = $2
			RETURNING secret_cipher <> '', enabled, destination_cipher
		`, userID, kind, input.Enabled, secretCipher, destinationCipher)
	} else {
		row = s.db.QueryRowContext(ctx, `
			INSERT INTO user_notification_webhooks (user_id, kind, endpoint_cipher, secret_cipher, destination_cipher, enabled)
			VALUES ($1, $2, COALESCE($3, ''), COALESCE($4, ''), COALESCE($5, ''), $6)
			ON CONFLICT (user_id, kind) DO UPDATE SET
				endpoint_cipher = EXCLUDED.endpoint_cipher,
				secret_cipher = COALESCE($4, user_notification_webhooks.secret_cipher),
				destination_cipher = EXCLUDED.destination_cipher,
				enabled = EXCLUDED.enabled
			RETURNING secret_cipher <> '', enabled, destination_cipher
		`, userID, kind, endpointCipher, secretCipher, destinationCipher, input.Enabled)
	}
	status := UserWebhookStatus{Kind: kind, Configured: true}
	var savedDestination string
	if err := row.Scan(&status.SecretConfigured, &status.Enabled, &savedDestination); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return UserWebhookStatus{}, errPersonalWebhookMissing
		}
		return UserWebhookStatus{}, err
	}
	var err error
	status.Destination, err = s.decodeDestination(savedDestination)
	return status, err
}

func (s *UserWebhookService) Delete(ctx context.Context, userID int64, kind string) error {
	if !validUserWebhookKind(kind) {
		return errPersonalWebhookKind
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM user_notification_webhooks WHERE user_id = $1 AND kind = $2", userID, kind)
	return err
}

type personalWebhookTarget struct {
	kind, endpointCipher, secretCipher, destinationCipher string
}

func (s *UserWebhookService) TestSend(ctx context.Context, userID int64, kind string) error {
	if !validUserWebhookKind(kind) {
		return errPersonalWebhookKind
	}
	allowed, err := s.limiter.Allow(ctx, fmt.Sprintf("user-webhook-test:%d", userID), 3, time.Minute)
	if err != nil {
		return errPersonalWebhookUnavailable
	}
	if !allowed.Allowed {
		return errPersonalWebhookThrottled
	}
	target := personalWebhookTarget{kind: kind}
	err = s.db.QueryRowContext(ctx, `
		SELECT endpoint_cipher, secret_cipher, destination_cipher FROM user_notification_webhooks
		WHERE user_id = $1 AND kind = $2
	`, userID, kind).Scan(&target.endpointCipher, &target.secretCipher, &target.destinationCipher)
	if errors.Is(err, sql.ErrNoRows) {
		return errPersonalWebhookMissing
	}
	if err != nil {
		return err
	}
	siteName, _ := s.settings.GetValue(ctx, SettingKeySiteName)
	return s.send(ctx, target, notify.Message{
		Kind: "test", Title: "[" + firstNonEmpty(siteName, defaultSiteName) + "] 推送测试",
		Text:         "这是一条测试通知，当前渠道已能接收消息。",
		WebhookEvent: map[string]bool{"test": true},
	})
}

func (s *UserWebhookService) SendBalanceLow(ctx context.Context, userID int64, balance, threshold float64, siteName, rechargeURL string) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT kind, endpoint_cipher, secret_cipher, destination_cipher FROM user_notification_webhooks WHERE user_id = $1 AND enabled
	`, userID)
	if err != nil {
		slog.Warn("读取用户 Webhook 渠道失败", "user_id", userID)
		return
	}
	var channels []personalWebhookTarget
	for rows.Next() {
		var channel personalWebhookTarget
		if rows.Scan(&channel.kind, &channel.endpointCipher, &channel.secretCipher, &channel.destinationCipher) == nil {
			channels = append(channels, channel)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		slog.Warn("读取用户 Webhook 渠道失败", "user_id", userID)
		return
	}

	message := notify.Message{
		Kind: "balance_low", Title: "[" + siteName + "] 余额不足提醒",
		Text:         fmt.Sprintf("当前余额 $%.2f，已低于提醒阈值 $%.2f。", balance, threshold),
		DetailURL:    rechargeURL,
		WebhookEvent: map[string]any{"balance": balance, "threshold": threshold, "currency": "USD"},
	}
	var deliveries errgroup.Group
	deliveries.SetLimit(3)
	for _, channel := range channels {
		if ctx.Err() != nil {
			break
		}
		deliveries.Go(func() error {
			if ctx.Err() == nil && s.send(ctx, channel, message) != nil {
				slog.Warn("用户推送通知未送达", "user_id", userID, "channel", channel.kind)
			}
			return nil
		})
	}
	_ = deliveries.Wait()
}

func (s *UserWebhookService) send(ctx context.Context, target personalWebhookTarget, message notify.Message) error {
	channel := domain.Channel{Kind: target.kind}
	recipient := domain.Target{}
	secrets := map[string]string{}
	var credential string
	if target.secretCipher != "" {
		var err error
		credential, err = s.cipher.Decrypt(target.secretCipher)
		if err != nil {
			return errPersonalWebhookUnavailable
		}
	}
	if userWebhookUsesURL(target.kind) {
		endpoint, err := s.cipher.Decrypt(target.endpointCipher)
		if err != nil {
			return errPersonalWebhookUnavailable
		}
		if _, err := normalizeUserWebhookEndpoint(target.kind, endpoint); err != nil {
			return err
		}
		secrets["webhook"] = endpoint
		secrets["signing_secret"] = credential
	} else {
		destination, err := s.decodeDestination(target.destinationCipher)
		if err != nil {
			return err
		}
		if destination == nil || credential == "" {
			return errPersonalWebhookMissing
		}
		channel.Settings = map[string]string{"app_id": destination.AppID, "robot_code": destination.RobotCode}
		recipient.Address = destination.Address
		recipient.Settings = map[string]string{"type": destination.Type, "thread_id": destination.ThreadID}
		if target.kind == "telegram" {
			secrets["bot_token"] = credential
		} else {
			secrets["app_secret"] = credential
		}
	}
	if _, err := s.sender.Send(ctx, channel, secrets, recipient, message, ""); err != nil {
		return errPersonalWebhookDelivery
	}
	return nil
}
