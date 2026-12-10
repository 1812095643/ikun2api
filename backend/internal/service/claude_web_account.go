package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

func (s *ClaudeWebService) applyWebAccountError(ctx context.Context, account *Account, model string, err error) {
	if account == nil || account.ID <= 0 || err == nil || isClientCanceledTransportError(ctx, err) {
		return
	}
	if errors.Is(err, claudeweb.ErrStreamIdleTimeout) {
		if s.rateLimits != nil {
			s.rateLimits.HandleStreamTimeout(ctx, account, account.GetMappedModel(model))
		}
		return
	}
	var transport *claudeweb.TransportError
	if errors.As(err, &transport) {
		if s.accounts != nil {
			safe := sanitizeUpstreamErrorMessage(transport.Err.Error())
			if errors.Is(transport.Err, pkghttputil.ErrStreamResponseHeaderTimeout) {
				tempUnscheduleAccountForDuration(ctx, s.accounts, account, gatewayStreamHeaderTimeoutTempUnschedDuration, "upstream stream response header timeout (auto temp-unschedule 1m): "+safe)
			} else if classifyUpstreamTransportError(transport.Err) != upstreamTransportTransient {
				tempUnscheduleAccountForTransportError(ctx, s.accounts, account, safe)
			}
		}
		return
	}
	var upstream *claudeweb.CompletionError
	if !errors.As(err, &upstream) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	// 上游明确的组织额度窗口优先，不能被短时停调规则缩短。
	if upstream.StatusCode == http.StatusTooManyRequests && !upstream.QuotaResetAt.IsZero() {
		until := upstream.RetryAt
		if until.IsZero() {
			until = time.Now().Add(10 * time.Minute)
		}
		if s.db != nil {
			_, _ = s.db.ExecContext(ctx, `WITH updated AS (
              UPDATE accounts SET rate_limited_at=NOW(),rate_limit_reset_at=GREATEST(rate_limit_reset_at,$1),updated_at=NOW()
              WHERE deleted_at IS NULL AND platform='anthropic' AND type='web' AND status='active'
                AND credentials->>'org_uuid'=$2 AND $2<>'' RETURNING id
            ) INSERT INTO scheduler_outbox(event_type,account_id) SELECT $3,id FROM updated`, until, account.GetCredential("org_uuid"), SchedulerOutboxEventAccountChanged)
		}
		return
	}
	if s.rateLimits != nil {
		body := []byte(claudeWebDiagnosticText(string(upstream.ResponseBody)))
		// 脱敏不能抹掉已确认的边缘错误码，否则共享策略会把链路拦截误判成账号失效。
		if isCloudflareBotBlockResponse(upstream.ResponseBody) && !isCloudflareBotBlockResponse(body) {
			body = append(body, []byte("\nerror code: 1010")...)
		}
		s.rateLimits.HandleUpstreamError(ctx, account, upstream.StatusCode, upstream.ResponseHeaders,
			body, account.GetMappedModel(model))
	}
}

func (s *ClaudeWebService) captureWebQuota(ctx context.Context, account *Account, usage *claudeweb.AccountUsage) {
	if usage == nil {
		return
	}
	q := &claudeweb.Quota{SampledAt: time.Now().UTC()}
	extra := map[string]any{}
	for _, item := range []struct {
		key  string
		slot **claudeweb.QuotaWindow
	}{{"5h", &q.FiveHour}, {"7d", &q.SevenDay}} {
		window, ok := usage.Windows[item.key]
		if !ok {
			continue
		}
		percent := window.Utilization * 100
		converted := &claudeweb.QuotaWindow{Utilization: &percent}
		if window.ResetsAt > 0 {
			reset := time.Unix(window.ResetsAt, 0)
			converted.ResetsAt = &reset
		}
		*item.slot = converted
		if item.key == "5h" {
			extra["session_window_utilization"] = window.Utilization

		} else {
			extra["passive_usage_7d_utilization"] = window.Utilization
			extra["passive_usage_7d_reset"] = window.ResetsAt
		}
	}
	if q.FiveHour == nil || q.SevenDay == nil {
		return
	}
	raw, _ := json.Marshal(q)
	var value any
	_ = json.Unmarshal(raw, &value)
	extra[claudeWebQuotaKey] = value
	_ = s.persistQuotaSnapshot(ctx, account, extra, q.FiveHour.ResetsAt)
}

func (s *AccountTestService) testClaudeWebConnection(c *gin.Context, account *Account, model, promptText string) (retErr error) {
	if s.settingService == nil || s.settingService.claudeWeb == nil {
		return s.sendErrorAndEnd(c, ErrClaudeWebDisabled.Error())
	}
	web := s.settingService.claudeWeb
	ctx, diagnostic := web.startDiagnostic(c.Request.Context(), account, "account_test")
	c.Request = c.Request.WithContext(ctx)
	defer func() { diagnostic.finish(ctx, nil, account, retErr) }()
	info, _, key, err := web.validate(c.Request.Context(), account, "")
	if err != nil {
		web.applyWebAccountError(ctx, account, model, err)
		return s.sendErrorAndEnd(c, err.Error())
	}
	if err := web.persistSessionKey(c.Request.Context(), account, key); err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	if model == "" && len(info.Models) > 0 {
		model = info.Models[0].ID
	}
	if !account.claudeWebSupportsModel(model) {
		return s.sendErrorAndEnd(c, "Web 账号当前不支持此模型")
	}
	client, err := web.client(c.Request.Context(), account, "")
	if err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	if err := client.WarmUp(); err != nil {
		web.applyWebAccountError(ctx, account, model, err)
		return s.sendErrorAndEnd(c, err.Error())
	}
	mapped := account.GetMappedModel(model)
	conversation, err := client.CreateConversation(strings.TrimSuffix(mapped, "-thinking"), strings.HasSuffix(mapped, "-thinking"))
	if err != nil {
		web.applyWebAccountError(ctx, account, model, err)
		return s.sendErrorAndEnd(c, err.Error())
	}
	if promptText == "" {
		promptText = "Reply with OK."
	}
	s.sendEvent(c, TestEvent{Type: "test_start", Model: model})
	prompt := claudeweb.Prompt{Text: promptText, Context: c.Request.Context(), HideThinking: true, MaxTokens: 64}
	prompt.IdleTimeout = &web.streamIdleTimeout
	_, record, err := client.SendMessage("", conversation, strings.TrimSuffix(mapped, "-thinking"), prompt, nil, nil, func(text string) { s.sendEvent(c, TestEvent{Type: "content", Text: text}) })
	checkpoint, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
	defer cancel()
	if record != nil {
		web.captureWebQuota(checkpoint, account, record.Quota)
	}
	_ = web.persistRotation(checkpoint, account, client)
	if err != nil {
		web.applyWebAccountError(checkpoint, account, model, err)
		return s.sendErrorAndEnd(c, err.Error())
	}
	if !client.LastCompletion.Completed {
		return s.sendErrorAndEnd(c, "网页尚未返回完成标记")
	}
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}

// ClaudeWebOnlyGroup 保留空模型目录的含义，避免仅 Web 分组在关闭后回落到默认目录。
func (s *GatewayService) ClaudeWebOnlyGroup(ctx context.Context, groupID *int64) bool {
	if groupID == nil || s == nil || s.accountRepo == nil || s.settingService == nil || s.settingService.claudeWeb == nil {
		return false
	}
	accounts, err := s.accountRepo.ListByGroup(ctx, *groupID)
	if err != nil || len(accounts) == 0 {
		return false
	}
	found := false
	for i := range accounts {
		if accounts[i].IsClaudeWeb() {
			found = true
			continue
		}
		if accounts[i].Status == StatusActive {
			return false
		}
	}
	return found
}

func (s *adminServiceImpl) prepareClaudeWebAccountEdit(ctx context.Context, account *Account, input *UpdateAccountInput) error {
	var plain string
	if raw, provided := input.Credentials["session_key"]; provided {
		var ok bool
		plain, ok = raw.(string)
		plain = strings.TrimSpace(plain)
		if !ok || (plain != "" && !claudeWebKeyPattern.MatchString(plain)) {
			return infraerrors.BadRequest("CLAUDE_WEB_SK_FORMAT", "请粘贴完整的 Claude 网页 sessionKey")
		}
	}
	candidate := *account
	if input.Credentials != nil {
		candidate.Credentials = MergePreservingSensitiveCreds(account.Credentials, input.Credentials)
		if _, provided := input.Credentials["model_mapping"]; !provided {
			if mapping, ok := account.Credentials["model_mapping"]; ok {
				candidate.Credentials["model_mapping"] = mapping
			}
		}
		for _, key := range []string{"session_key", "org_uuid", "email"} {
			delete(candidate.Credentials, key)
			if value, ok := account.Credentials[key]; ok {
				candidate.Credentials[key] = value
			}
		}
		input.Credentials = candidate.Credentials
	}
	if input.ProxyID != nil {
		candidate.ProxyID = input.ProxyID
		if *input.ProxyID == 0 {
			candidate.ProxyID = nil
		}
	}
	if plain != "" || !sameClaudeWebProxy(account.ProxyID, candidate.ProxyID) {
		if s.settingService == nil || s.settingService.claudeWeb == nil {
			return ErrClaudeWebDisabled
		}
		web := s.settingService.claudeWeb
		info, quota, latestKey, err := web.validate(ctx, &candidate, plain)
		if err != nil {
			return infraerrors.BadRequest("CLAUDE_WEB_QUOTA_UNVERIFIED", err.Error())
		}
		if web.encryptor == nil {
			return errors.New("账号凭据加密服务尚未就绪")
		}
		sealed, err := web.encryptor.Encrypt(latestKey)
		if err != nil {
			return err
		}
		candidate.Credentials = shallowCopyMap(candidate.Credentials)
		candidate.Credentials["session_key"] = sealed
		delete(candidate.Credentials, "email")
		candidate.Extra = shallowCopyMap(account.Extra)
		claudeWebExtra(&candidate, info, quota, nil)
		candidate.Extra[claudeWebIdentityKey] = web.hash([]byte(latestKey))
		account.SessionWindowEnd = candidate.SessionWindowEnd
		input.Credentials = candidate.Credentials
		if input.Extra == nil {
			input.Extra = shallowCopyMap(account.Extra)
		}
	}
	if input.Extra != nil {
		for _, key := range claudeWebManagedExtraKeys {
			delete(input.Extra, key)
			if value, ok := candidate.Extra[key]; ok {
				input.Extra[key] = value
			}
		}
	}
	return nil
}

func (s *ClaudeWebService) validateEnable(ctx context.Context, account *Account) error {
	info, quota, key, err := s.validate(ctx, account, "")
	if err != nil {
		s.applyWebAccountError(ctx, account, "", err)
		return fmt.Errorf("Web 额度尚未通过验证：%w", err)
	}
	sealed, err := s.rotatedSessionCipher(account, key)
	if err != nil {
		return err
	}
	// 批量导入可能连账号资料都未读到，重新启用时一起补齐组织和模型目录。
	updateDefault := account.hasDefaultClaudeWebModelMapping()
	snapshot := *account
	snapshot.Credentials = make(map[string]any)
	snapshot.Extra = make(map[string]any)
	claudeWebExtra(&snapshot, info, quota, nil)
	if !updateDefault {
		delete(snapshot.Credentials, "model_mapping")
	}
	snapshot.Extra["claude_web_validation_error"] = nil
	if sealed != "" {
		snapshot.Credentials["session_key"] = sealed
		snapshot.Extra[claudeWebIdentityKey] = s.hash([]byte(key))
	}
	return s.persistWebAccountSnapshotChecked(ctx, account, snapshot.Extra, snapshot.Credentials, snapshot.SessionWindowEnd, updateDefault)
}

// 队列可能持有旧快照，转发前读最新白名单与账号级、模型级停调。
func (s *ClaudeWebService) eligibleGenerationAccount(ctx context.Context, accountID int64, groupID *int64, model string) (*Account, error) {
	if !s.settings.IsClaudeWebEnabled(ctx) {
		return nil, ErrClaudeWebDisabled
	}
	current, err := s.accounts.GetByID(ctx, accountID)
	if errors.Is(err, ErrAccountNotFound) || (err == nil && current == nil) {
		return nil, errClaudeWebAccountUnavailable
	}
	if err != nil {
		return nil, err
	}
	if !current.IsClaudeWeb() || !current.IsActive() || !current.Schedulable {
		return nil, errClaudeWebAccountUnavailable
	}
	if groupID != nil && !slices.Contains(current.GroupIDs, *groupID) {
		return nil, errClaudeWebAccountOutsideGroup
	}
	if !current.claudeWebSupportsModel(model) {
		return nil, errClaudeWebAccountModelUnavailable
	}
	if current.IsProxyQuarantined() {
		return nil, ErrProxyQuarantined
	}
	if !current.IsSchedulable() {
		// 只有额度窗口是唯一停调原因时才报限流；手动停用、代理隔离等不能当作到时可重试。
		if current.IsRateLimited() {
			withoutQuota := *current
			withoutQuota.RateLimitResetAt = nil
			if withoutQuota.IsSchedulable() {
				return nil, &claudeWebCooldown{until: *current.RateLimitResetAt}
			}
		}
		return nil, errClaudeWebAccountUnavailable
	}
	if wait := current.GetModelRateLimitRemainingTimeWithContext(ctx, model); wait > 0 {
		return nil, &claudeWebCooldown{until: time.Now().Add(wait)}
	}
	return current, nil
}

// 首次生成与自动纠正都重新检查账号身份，旧客户端不会在换凭据或换代理后继续发送。
func (s *ClaudeWebService) admitGeneration(ctx context.Context, account *Account, groupID *int64, model string) error {
	current, err := s.eligibleGenerationAccount(ctx, account.ID, groupID, model)
	if err != nil {
		return err
	}
	if current.GetCredential("session_key") != account.GetCredential("session_key") ||
		current.GetCredential("org_uuid") != account.GetCredential("org_uuid") ||
		!sameClaudeWebProxy(current.ProxyID, account.ProxyID) ||
		current.GetMappedModel(model) != account.GetMappedModel(model) {
		return &claudeWebTurnError{status: http.StatusConflict, message: "账号配置已变更，请重试当前请求"}
	}
	return nil
}

type claudeWebSelectionSwitchKey struct{}
type claudeWebSelectionSwitch struct {
	once    sync.Once
	enabled bool
}

func (s *GatewayService) withClaudeWebSelectionSwitch(ctx context.Context) context.Context {
	if _, ok := ctx.Value(claudeWebSelectionSwitchKey{}).(*claudeWebSelectionSwitch); ok {
		return ctx
	}
	return context.WithValue(ctx, claudeWebSelectionSwitchKey{}, &claudeWebSelectionSwitch{})
}
func (s *GatewayService) claudeWebSelectionEnabled(ctx context.Context) bool {
	if snapshot, ok := ctx.Value(claudeWebSelectionSwitchKey{}).(*claudeWebSelectionSwitch); ok {
		snapshot.once.Do(func() { snapshot.enabled = s.settingService.IsClaudeWebEnabled(ctx) })
		return snapshot.enabled
	}
	return s.settingService.IsClaudeWebEnabled(ctx)
}
