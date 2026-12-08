package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const claudeWebSwitchLock int64 = 6173946301
const claudeWebQuotaKey = "claude_web_usage"
const claudeWebIdentityKey = "claude_web_credential_hash"
const ClaudeWebModelsExtraKey = "claude_web_models"

var claudeWebManagedExtraKeys = []string{
	claudeWebQuotaKey, claudeWebIdentityKey, ClaudeWebModelsExtraKey, "claude_web_plan",
	"claude_web_validation_error", "claude_web_metering_source",
	"passive_usage_sampled_at", "session_window_utilization", "passive_usage_7d_utilization", "passive_usage_7d_reset",
}

var claudeWebKeyPattern = regexp.MustCompile(`^sk-ant-sid[0-9]{2}-[A-Za-z0-9_-]{20,}$`)
var ErrClaudeWebDuplicate = infraerrors.Conflict("CLAUDE_WEB_DUPLICATE", "该 SK 已添加，请编辑已有账号")
var ErrClaudeWebAccountChanged = infraerrors.Conflict("CLAUDE_WEB_CONFIG_CHANGED", "Web 账号配置已变更，请重试")
var ErrClaudeWebDisabled = infraerrors.Forbidden("CLAUDE_WEB_DISABLED", "Anthropic Web 已关闭，请先在系统设置开启")

type ClaudeWebService struct {
	queueMu           sync.Mutex
	queues            map[int64]*webConversationQueue
	diagnostics       *claudeWebDiagnosticWriter
	lastPrune         atomic.Int64
	db                *sql.DB
	settings          *SettingService
	rateLimits        *RateLimitService
	accounts          AccountRepository
	proxies           ProxyRepository
	upstream          HTTPUpstream
	encryptor         SecretEncryptor
	hashKey           []byte
	streamIdleTimeout time.Duration
}

func NewClaudeWebService(db *sql.DB, settings *SettingService, accounts AccountRepository, proxies ProxyRepository, upstream HTTPUpstream, cfg *config.Config, encryptor SecretEncryptor) *ClaudeWebService {
	return &ClaudeWebService{db: db, settings: settings, accounts: accounts, proxies: proxies, upstream: upstream, encryptor: encryptor, hashKey: []byte(cfg.JWT.Secret), streamIdleTimeout: time.Duration(cfg.Gateway.StreamDataIntervalTimeout) * time.Second}
}

func (s *SettingService) IsClaudeWebEnabled(ctx context.Context) bool {
	if s == nil || s.settingRepo == nil {
		return false
	}
	value, err := s.settingRepo.GetValue(ctx, SettingKeyClaudeWebEnabled)
	return err == nil && value == "true"
}

func (s *SettingService) IsClaudeWebSimulateCacheEnabled(ctx context.Context) bool {
	if s == nil || s.settingRepo == nil {
		return false
	}
	value, err := s.settingRepo.GetValue(ctx, SettingKeyClaudeWebSimulateCache)
	return err == nil && value == "true"
}

func parseClaudeWebCachePercent(raw string) float64 {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
		return 90
	}
	return value
}

func (s *SettingService) ClaudeWebCachePercent(ctx context.Context) float64 {
	if s == nil || s.settingRepo == nil {
		return 90
	}
	raw, _ := s.settingRepo.GetValue(ctx, SettingKeyClaudeWebCachePercent)
	return parseClaudeWebCachePercent(raw)
}

func (s *SettingService) claudeWebSettingVersion(ctx context.Context) (time.Time, bool) {
	if s == nil || s.settingRepo == nil {
		return time.Time{}, false
	}
	setting, err := s.settingRepo.Get(ctx, SettingKeyClaudeWebEnabled)
	if err != nil || setting == nil || setting.Value != "true" {
		return time.Time{}, false
	}
	return setting.UpdatedAt, true
}

func (s *SettingService) persistSystemSettings(ctx context.Context, updates map[string]string) error {
	value, changesWeb := updates[SettingKeyClaudeWebEnabled]
	_, changesCleanup := updates[SettingKeyClaudeWebIdleCleanupEnabled]
	_, changesTimeout := updates[SettingKeyClaudeWebIdleTimeoutMinutes]
	if (changesWeb || changesCleanup || changesTimeout) && s.claudeWeb != nil {
		// 总开关、停调及清理策略与清理任务的删除提交、出队串行。
		release, err := s.claudeWeb.switchLease(ctx, false)
		if err != nil {
			return err
		}
		defer release()
	}
	if err := s.settingRepo.SetMultiple(ctx, updates); err != nil {
		return err
	}
	if changesWeb && value == "false" && s.stopClaudeWebAccounts != nil {
		return s.stopClaudeWebAccounts(ctx)
	}
	return nil
}

// switchLease 只在写入/停调阶段持锁；代理查询不占用这把跨实例锁。
func (s *ClaudeWebService) switchLease(ctx context.Context, shared bool) (func(), error) {
	if s == nil || s.db == nil {
		return nil, errors.New("Web 数据库尚未就绪")
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	lock, unlock := "pg_advisory_lock", "pg_advisory_unlock"
	if shared {
		lock += "_shared"
		unlock += "_shared"
	}
	if _, err = conn.ExecContext(ctx, "SELECT "+lock+"($1)", claudeWebSwitchLock); err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		conn.Close()
		return nil, err
	}
	return func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(cleanup, "SELECT "+unlock+"($1)", claudeWebSwitchLock); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}, nil
}

func (s *ClaudeWebService) hash(value []byte) string {
	h := hmac.New(sha256.New, s.hashKey)
	_, _ = h.Write(value)
	return hex.EncodeToString(h.Sum(nil))
}

func (s *ClaudeWebService) client(ctx context.Context, account *Account, key string) (*claudeweb.ClaudeAI, error) {
	if !s.settings.IsClaudeWebEnabled(ctx) {
		return nil, ErrClaudeWebDisabled
	}
	if account.ProxyID == nil {
		return nil, infraerrors.BadRequest("CLAUDE_WEB_PROXY_REQUIRED", "请先选择已配置的账号代理")
	}
	proxy, err := resolveClaudeOAuthProxyURL(ctx, s.proxies, account.ProxyID)
	if err != nil {
		return nil, err
	}
	if proxy == "" {
		return nil, errors.New("请为 Web 账号选择可用代理")
	}
	if key == "" {
		if s.encryptor == nil {
			return nil, errors.New("账号凭据解密服务尚未就绪")
		}
		key, err = s.encryptor.Decrypt(account.GetCredential("session_key"))
		if err != nil {
			return nil, errors.New("Web 凭据无法解密，请重新粘贴 SK")
		}
	}
	if s.upstream == nil {
		return nil, errors.New("Web 连接服务尚未就绪")
	}
	client := claudeweb.NewClient(ctx, key, account.GetCredential("org_uuid"), func(req *http.Request) (*http.Response, error) {
		// 使用所选账号的同一出口；此类型不允许代理故障后回退直连。
		return claudeWebCaptureHTTP(req, func(req *http.Request) (*http.Response, error) {
			return s.upstream.Do(req.WithContext(WithHTTPUpstreamProfile(WithHTTPUpstreamRedirectsDisabled(req.Context()), HTTPUpstreamProfileClaudeWeb)), proxy, account.ID, account.Concurrency)
		})
	}, account.GetCredential("email"))
	return client, nil
}

func (s *ClaudeWebService) validate(ctx context.Context, account *Account, plainKey string) (info *claudeweb.UserInfo, quota *claudeweb.Quota, key string, err error) {
	ctx, diagnostic := s.startDiagnostic(ctx, account, "validate")
	defer func() { diagnostic.finish(ctx, nil, account, err) }()
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	client, err := s.client(ctx, account, plainKey)
	if err != nil {
		return nil, nil, plainKey, err
	}
	// 账号资料和额度接口都可能换发 Cookie；调用方保存最终凭据，不能继续写入旧 SK。
	defer func() { key, _ = client.LatestSessionKey() }()
	info, err = client.GetUserInfo()
	if err != nil {
		return nil, nil, "", err
	}
	quota, err = client.GetQuota()
	if err != nil {
		return info, nil, "", err
	}
	if err := quota.Validate(time.Now()); err != nil {
		return info, quota, "", err
	}
	return info, quota, "", nil
}

func claudeWebExtra(account *Account, info *claudeweb.UserInfo, quota *claudeweb.Quota, validation error) {
	if account.Extra == nil {
		account.Extra = map[string]any{}
	}
	delete(account.Extra, "claude_web_validation_error")
	if info != nil {
		if account.hasDefaultClaudeWebModelMapping() {
			account.Credentials["model_mapping"] = claudeWebIdentityMapping(info.Models)
		}
		account.Credentials["org_uuid"] = info.OrgUUID
		account.Extra[ClaudeWebModelsExtraKey] = info.Models
		account.Extra["claude_web_plan"] = info.SubscriptionPlan
		if info.Email != "" {
			account.Credentials["email"] = info.Email
		}
	}
	account.Extra["claude_web_metering_source"] = "kiro_weighted_v1_estimated"
	if quota != nil {
		encoded, _ := json.Marshal(quota)
		var value any
		_ = json.Unmarshal(encoded, &value)
		account.Extra[claudeWebQuotaKey] = value
		account.Extra["passive_usage_sampled_at"] = quota.SampledAt.Format(time.RFC3339)
		if w := quota.FiveHour; w != nil && w.Utilization != nil {
			account.Extra["session_window_utilization"] = *w.Utilization / 100
			account.SessionWindowEnd = w.ResetsAt
		}
		if w := quota.SevenDay; w != nil && w.Utilization != nil {
			account.Extra["passive_usage_7d_utilization"] = *w.Utilization / 100
			if w.ResetsAt != nil {
				account.Extra["passive_usage_7d_reset"] = w.ResetsAt.Unix()
			}
		}
	}
	if validation != nil {
		account.Extra["claude_web_validation_error"] = validation.Error()
	}
}

func (s *ClaudeWebService) prepareCreate(ctx context.Context, account *Account, allowUnverified bool) error {
	key := strings.TrimSpace(account.GetCredential("session_key"))
	if !claudeWebKeyPattern.MatchString(key) {
		return infraerrors.BadRequest("CLAUDE_WEB_SK_FORMAT", "请粘贴完整的 Claude 网页 sessionKey")
	}
	if !s.settings.IsClaudeWebEnabled(ctx) {
		return ErrClaudeWebDisabled
	}
	identity := s.hash([]byte(key))
	existing, err := s.accounts.FindByExtraField(ctx, claudeWebIdentityKey, identity)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return ErrClaudeWebDuplicate
	}
	info, quota, latestKey, validation := s.validate(ctx, account, key)
	if validation != nil && !allowUnverified {
		return infraerrors.BadRequest("CLAUDE_WEB_QUOTA_UNVERIFIED", validation.Error())
	}
	// 失败行从首次 INSERT 起就关闭原有调度，不产生短暂可用的账号快照。
	account.Schedulable = validation == nil
	account.Credentials = shallowCopyMap(account.Credentials)
	delete(account.Credentials, "org_uuid")
	delete(account.Credentials, "email")
	for _, managed := range claudeWebManagedExtraKeys {
		delete(account.Extra, managed)
	}
	claudeWebExtra(account, info, quota, validation)
	if latestKey != "" && latestKey != key {
		key, identity = latestKey, s.hash([]byte(latestKey))
		existing, err := s.accounts.FindByExtraField(ctx, claudeWebIdentityKey, identity)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return ErrClaudeWebDuplicate
		}
	}
	account.Extra[claudeWebIdentityKey] = identity
	if s.encryptor == nil {
		return errors.New("账号凭据加密服务尚未就绪")
	}
	sealed, err := s.encryptor.Encrypt(key)
	if err != nil {
		return errors.New("Web 凭据尚未安全保存，请重试")
	}
	account.Credentials["session_key"] = sealed
	return nil
}

func (s *ClaudeWebService) quota(ctx context.Context, account *Account) (result *UsageInfo, retErr error) {
	ctx, diagnostic := s.startDiagnostic(ctx, account, "quota")
	defer func() {
		diagnostic.finish(ctx, nil, account, retErr)
		s.applyWebAccountError(ctx, account, "", retErr)
	}()
	client, err := s.client(ctx, account, "")
	if err != nil {
		return nil, err
	}
	if account.GetCredential("org_uuid") == "" {
		if _, err = client.GetUserInfo(); err != nil {
			return nil, err
		}
	}
	quota, err := client.GetQuota()
	if err != nil {
		return nil, err
	}
	snapshot := *account
	snapshot.Credentials = shallowCopyMap(account.Credentials)
	snapshot.Extra = map[string]any{}
	claudeWebExtra(&snapshot, nil, quota, nil)
	snapshot.Extra["claude_web_validation_error"] = nil
	if err := s.persistQuotaSnapshot(ctx, account, snapshot.Extra, snapshot.SessionWindowEnd); err != nil {
		return nil, err
	}
	_ = s.persistRotation(ctx, account, client)
	return claudeWebUsageInfo(quota), nil
}

func claudeWebUsageInfo(q *claudeweb.Quota) *UsageInfo {
	info := &UsageInfo{Source: "web", UpdatedAt: &q.SampledAt}
	convert := func(w *claudeweb.QuotaWindow) *UsageProgress {
		if w == nil || w.Utilization == nil {
			return &UsageProgress{UtilizationUnknown: true}
		}
		return &UsageProgress{Utilization: *w.Utilization, ResetsAt: w.ResetsAt}
	}
	info.FiveHour = convert(q.FiveHour)
	info.SevenDay = convert(q.SevenDay)
	return info
}

func (s *ClaudeWebService) persistRotation(ctx context.Context, account *Account, client *claudeweb.ClaudeAI) error {
	key, changed := client.LatestSessionKey()
	if !changed || s.db == nil {
		return nil
	}
	return s.persistSessionKey(ctx, account, key)
}

func (s *ClaudeWebService) rotatedSessionCipher(account *Account, key string) (string, error) {
	if key == "" {
		return "", nil
	}
	if s.encryptor == nil {
		return "", errors.New("账号凭据加密服务尚未就绪")
	}
	previous, err := s.encryptor.Decrypt(account.GetCredential("session_key"))
	if err != nil || previous == key {
		return "", err
	}
	return s.encryptor.Encrypt(key)
}

func (s *ClaudeWebService) persistSessionKey(ctx context.Context, account *Account, key string) error {
	sealed, err := s.rotatedSessionCipher(account, key)
	if err != nil || sealed == "" {
		return err
	}
	credentials := map[string]any{"session_key": sealed}
	extra := map[string]any{claudeWebIdentityKey: s.hash([]byte(key))}
	if err := s.persistWebAccountSnapshot(ctx, account, extra, credentials, nil); err != nil {
		return err
	}
	account.Credentials = shallowCopyMap(account.Credentials)
	account.Credentials["session_key"] = sealed
	return nil
}

func (a *Account) claudeWebSupportsModel(model string) bool {
	if !a.IsClaudeWeb() {
		return true
	}
	target := a.GetMappedModel(model)
	for _, candidate := range a.claudeWebModels() {
		if candidate.ID == target || candidate.Thinking && candidate.ID == strings.TrimSuffix(target, "-thinking") {
			return a.IsModelSupported(model)
		}
	}
	return false
}

func (a *Account) claudeWebModels() []claudeweb.AccountModel {
	if models, ok := a.Extra[ClaudeWebModelsExtraKey].([]claudeweb.AccountModel); ok {
		return models
	}
	raw, _ := json.Marshal(a.Extra[ClaudeWebModelsExtraKey])
	var models []claudeweb.AccountModel
	if json.Unmarshal(raw, &models) != nil {
		return nil
	}
	return models
}

func (s *ClaudeWebService) persistQuotaSnapshot(ctx context.Context, account *Account, updates map[string]any, end *time.Time) error {
	return s.persistWebAccountSnapshot(ctx, account, updates, nil, end)
}

func (s *ClaudeWebService) persistWebAccountSnapshot(ctx context.Context, account *Account, extra, credentials map[string]any, end *time.Time) error {
	return s.persistWebAccountSnapshotChecked(ctx, account, extra, credentials, end, false)
}

func (s *ClaudeWebService) persistWebAccountSnapshotChecked(ctx context.Context, account *Account, extra, credentials map[string]any, end *time.Time, checkModelMapping bool) error {
	if s.db == nil {
		return errors.New("Web 数据库尚未就绪")
	}
	rawExtra, err := json.Marshal(extra)
	if err != nil {
		return err
	}
	rawCredentials, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	// 只更新当前凭据和代理版本，避免较早的探测或请求覆盖管理员刚保存的配置。
	query := `WITH updated AS (
      UPDATE accounts SET extra=COALESCE(extra,'{}'::jsonb)||$1::jsonb,
        credentials=credentials||COALESCE(NULLIF($7::jsonb,'null'::jsonb),'{}'::jsonb),
        session_window_end=COALESCE($2,session_window_end),updated_at=NOW()
      WHERE id=$3 AND deleted_at IS NULL AND platform='anthropic' AND type='web'
        AND credentials->>'session_key'=$4 AND proxy_id IS NOT DISTINCT FROM $5`
	args := []any{rawExtra, end, account.ID, account.GetCredential("session_key"), account.ProxyID, SchedulerOutboxEventAccountChanged, rawCredentials}
	if checkModelMapping {
		previous, err := json.Marshal(account.Credentials["model_mapping"])
		if err != nil {
			return err
		}
		// 同步期间保存的手工映射必须保留。
		query += " AND COALESCE(credentials->'model_mapping','null'::jsonb)=$8::jsonb"
		args = append(args, previous)
	}
	query += `
      RETURNING id
    ) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $6,id FROM updated`
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrClaudeWebAccountChanged
	}
	return nil
}
