package service

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
)

const claudeWebRetryDelay = 300 * time.Millisecond

// ClaudeWebAccountFailoverReason 标记 Web 会话需要在原分组内重新选号。
const ClaudeWebAccountFailoverReason GatewayFailureReason = "claude_web_account_unavailable"

type claudeWebAccountSwitch struct {
	binding claudeWebBinding
	cause   error
	signal  *UpstreamFailoverError
}

func (e *claudeWebAccountSwitch) Error() string   { return e.cause.Error() }
func (e *claudeWebAccountSwitch) Unwrap() []error { return []error{e.cause, e.signal} }

func newClaudeWebAccountSwitch(binding claudeWebBinding, status int, cause error) *claudeWebAccountSwitch {
	signal := &UpstreamFailoverError{
		StatusCode: status, SafeToFailoverAfterWrite: true, Scope: GatewayFailureScopeAccount,
		Reason: ClaudeWebAccountFailoverReason, NextAccountAction: NextAccountRetry,
	}
	if wait := claudeWebRetryAfter(cause, time.Now()); status == http.StatusTooManyRequests && wait > 0 {
		signal.ResponseHeaders = http.Header{"Retry-After": []string{strconv.Itoa(wait)}}
	}
	return &claudeWebAccountSwitch{binding: binding, cause: cause, signal: signal}
}

// WithClaudeWebAccountSwitch 将原会话范围交给同一请求的下一次选号。
func WithClaudeWebAccountSwitch(ctx context.Context, err error) context.Context {
	var next *claudeWebAccountSwitch
	if !errors.As(err, &next) {
		return ctx
	}
	return context.WithValue(ctx, claudeWebBindingKey{}, &next.binding)
}

var (
	errClaudeWebAccountUnavailable      = &claudeWebTurnError{status: http.StatusServiceUnavailable, message: "Web 原账号当前不可调度"}
	errClaudeWebAccountOutsideGroup     = &claudeWebTurnError{status: http.StatusForbidden, message: "Web 原账号已不属于当前分组"}
	errClaudeWebAccountModelUnavailable = &claudeWebTurnError{status: http.StatusForbidden, message: "Web 账号当前不支持此模型"}
)

func claudeWebAccountCanMove(err error) bool {
	var cooldown *claudeWebCooldown
	return errors.Is(err, errClaudeWebAccountUnavailable) ||
		errors.Is(err, errClaudeWebAccountOutsideGroup) ||
		errors.Is(err, errClaudeWebAccountModelUnavailable) ||
		errors.Is(err, ErrProxyQuarantined) || errors.As(err, &cooldown)
}

// 明确拒绝的生成请求允许原账号重试一次。连接重置等不明确结果仍只做只读恢复。
func claudeWebRejectedBeforeGeneration(err error, started bool) bool {
	var upstream *claudeweb.CompletionError
	if !errors.As(err, &upstream) {
		return false
	}
	if upstream.UpstreamStage == "stream" {
		return !started && claudeWebRetryableStatus(upstream.StatusCode)
	}
	return upstream.UpstreamStage == "completion" && claudeWebRetryableStatus(upstream.StatusCode)
}

func claudeWebRetryableStatus(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden ||
		status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

func claudeWebPreparationCanSwitch(err error) bool {
	var upstream *claudeweb.CompletionError
	return claudeWebAccountCanMove(err) || (errors.As(err, &upstream) && claudeWebRetryableStatus(upstream.StatusCode))
}

func claudeWebRetryablePreparation(err error) bool {
	var transport *claudeweb.TransportError
	if errors.As(err, &transport) {
		return !errors.Is(err, ErrProxyQuarantined) && classifyUpstreamTransportError(transport.Err) == upstreamTransportTransient
	}
	var upstream *claudeweb.CompletionError
	return errors.As(err, &upstream) && claudeWebRetryableStatus(upstream.StatusCode)
}

func claudeWebCanReadInterruptedTurn(err error) bool {
	var transport *claudeweb.TransportError
	return errors.Is(err, claudeweb.ErrStreamIdleTimeout) || errors.As(err, &transport)
}

// 同一次转发的预热和生成共用一次重试额度，各阶段仍需遵守实时停调。
func (s *ClaudeWebService) retryWebAccountOperation(ctx context.Context, account *Account, parsed *ParsedRequest, used *bool, run func() error, retryable func(error) bool) error {
	err := run()
	if err == nil || *used || ctx.Err() != nil || !retryable(err) {
		return err
	}
	// 明确的上游额度窗口不能用一次固定间隔的重试提前结束。
	if claudeWebRetryAfter(err, time.Now()) > 0 {
		return err
	}
	*used = true
	if err := sleepWithContext(ctx, claudeWebRetryDelay); err != nil {
		return err
	}
	if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
		return err
	}
	return run()
}

// 原账号不可用时只从已核实的客户端历史恢复，避免生成中的原请求被重复执行。
func (s *ClaudeWebService) prepareWebAccountReplacement(ctx context.Context, c *gin.Context, b *claudeWebBinding, cause error) error {
	if b.Client == "" || b.Superseded {
		return cause
	}
	prepared, err := claudeweb.PrepareMessages(b.Source.Body.Bytes())
	if err == nil {
		err = s.checkWebReplacement(ctx, b, prepared)
	}
	if err != nil {
		detail := claudeWebDiagnosticText(cause.Error() + "；会话换号检查：" + err.Error())
		setOpsUpstreamError(c, 0, "", detail)
		return cause
	}
	b.ReplaceAccount = true
	b.ReplacementCause = cause
	var cooldown *claudeWebCooldown
	if errors.As(cause, &cooldown) {
		b.ReplacementCooldown = cooldown
	}
	return nil
}

type claudeWebFreshCandidatesKey struct{}

// SelectAccountWithClaudeWebRecovery 在旧 Web 会话首次无候选时读实时状态，
// 并通过原调度器最多重选一次。会话绑定随所选账号一起交给转发。
func (s *GatewayService) SelectAccountWithClaudeWebRecovery(c *gin.Context, ctx context.Context, groupID *int64, sessionHash, model string, excludedIDs map[int64]struct{}, metadataUserID string, userID int64) (*AccountSelectionResult, context.Context, error) {
	selectAccount := func(ctx context.Context) (*AccountSelectionResult, error) {
		return s.SelectAccountWithLoadAwareness(ctx, groupID, sessionHash, model, excludedIDs, metadataUserID, userID)
	}
	result, err := selectAccount(ctx)
	if !errors.Is(err, ErrNoAvailableAccounts) || ctx.Err() != nil {
		return result, ctx, err
	}
	b, _ := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding)
	if b == nil || b.AccountID == 0 || b.Source == nil || derefGroupID(b.Source.GroupID) != derefGroupID(groupID) ||
		s.settingService == nil || s.settingService.claudeWeb == nil {
		return nil, ctx, err
	}
	web := s.settingService.claudeWeb
	if !b.ReplaceAccount {
		// 预检后账号可能刚好停调，也可能已恢复但快照尚未更新。
		if _, cause := web.eligibleGenerationAccount(ctx, b.AccountID, groupID, model); cause != nil {
			if !claudeWebAccountCanMove(cause) {
				return nil, ctx, cause
			}
			candidate := *b
			if cause = web.prepareWebAccountReplacement(ctx, c, &candidate, cause); cause != nil {
				return nil, ctx, cause
			}
			b = &candidate
			ctx = context.WithValue(ctx, claudeWebBindingKey{}, b)
		}
	}
	if s.schedulerSnapshot != nil || b.ReplaceAccount {
		result, err = selectAccount(context.WithValue(ctx, claudeWebFreshCandidatesKey{}, true))
	}
	if errors.Is(err, ErrNoAvailableAccounts) {
		// 绑定范围内没有可调度账号时，仍保留原账号有效的额度等待提示。
		if b.ReplacementCooldown != nil && claudeWebRetryAfter(b.ReplacementCooldown, time.Now()) > 0 {
			return nil, ctx, b.ReplacementCooldown
		}
		if b.ReplacementCause != nil {
			return nil, ctx, b.ReplacementCause
		}
		if len(excludedIDs) == 0 {
			return nil, ctx, errClaudeWebAccountUnavailable
		}
	}
	return result, ctx, err
}

// ClaudeWebSelectionError 将绑定账号的准入错误转成公开协议错误。
func ClaudeWebSelectionError(c *gin.Context, err error) (status int, kind, message string, ok bool) {
	var upstream *claudeweb.CompletionError
	handledUpstream := errors.As(err, &upstream) && claudeWebRetryableStatus(upstream.StatusCode)
	if !claudeWebAccountCanMove(err) && !errors.Is(err, ErrClaudeWebDisabled) && !handledUpstream {
		return 0, "", "", false
	}
	status, kind, message = ClaudeWebClientError(http.StatusServiceUnavailable, err)
	setClaudeWebRetryAfter(c, err)
	if _, recorded := c.Get(OpsUpstreamErrorDetailKey); !recorded {
		setOpsUpstreamError(c, 0, "", claudeWebDiagnosticText(err.Error()))
	}
	return status, kind, message, true
}

// 换号只使用客户端送来的上下文。仍可能在旧账号生成的精确重试留在原会话核对。
func (s *ClaudeWebService) checkWebReplacement(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages) error {
	if b.ID == "" {
		return nil
	}
	if b.Superseded {
		return errClaudeWebHistoryConflict
	}
	if _, err := claudeWebRebuildReferences(p); err != nil {
		return err
	}
	var blocked, hasDelivered bool
	err := s.db.QueryRowContext(ctx, `SELECT c.closed_at IS NOT NULL OR c.verify_requested_at IS NOT NULL OR EXISTS(
        SELECT 1 FROM claude_web_turns t WHERE t.conversation_id=c.id
        AND (t.logical_hash=$2 OR t.request_hash IN ($3,$4) OR t.delivery_aliases ? $3)
        AND t.state NOT IN ('prepared','failed')
        AND NOT (t.logical_hash=$2 AND t.state='invalid_output' AND t.recovery_prompt_hash<>'' AND t.error_message LIKE $5)),
        EXISTS(SELECT 1 FROM claude_web_turns t WHERE t.conversation_id=c.id AND t.state IN ('completed','delivered'))
        FROM claude_web_conversations c WHERE c.id=$1 AND NOT c.compact_retired`,
		b.ID, b.Identity.Logical, b.Identity.Delivery, s.legacyWebTurnHash(b.Identity.Legacy, p.History), claudeweb.ToolArgumentsSchemaMismatch+"%").Scan(&blocked, &hasDelivered)
	if err != nil {
		return err
	}
	if blocked {
		return errClaudeWebHistoryConflict
	}
	if hasDelivered && !b.Compacted {
		seenUser := false
		for _, message := range p.Messages {
			if message.Role == "user" {
				seenUser = true
			}
			if message.Role == "assistant" {
				if seenUser && b.Client != "" {
					return nil
				}
				break
			}
		}
		return errClaudeWebHistoryConflict
	}
	return nil
}

// 延迟到达的旧请求不能在新账号重新生成已发出的轮次。
func (s *ClaudeWebService) checkRetiredAccountReplay(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages) error {
	var blocked bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id
        WHERE c.scope_hash=$1 AND c.client_hash=$2 AND c.compact_retired
        AND (c.account_replaced OR c.account_id<>$7)
        AND (t.logical_hash=$3 OR t.request_hash IN ($4,$5) OR t.delivery_aliases ? $4)
        AND t.state NOT IN ('prepared','failed')
        AND NOT (t.logical_hash=$3 AND t.state='invalid_output' AND t.recovery_prompt_hash<>'' AND t.error_message LIKE $8)) AND NOT EXISTS(
        SELECT 1 FROM claude_web_turns t WHERE t.conversation_id=$6
        AND (t.logical_hash=$3 OR t.request_hash IN ($4,$5) OR t.delivery_aliases ? $4))`,
		b.Scope, b.Client, b.Identity.Logical, b.Identity.Delivery, s.legacyWebTurnHash(b.Identity.Legacy, p.History), b.ID, b.AccountID, claudeweb.ToolArgumentsSchemaMismatch+"%").Scan(&blocked)
	if err == nil && blocked {
		return errClaudeWebHistoryConflict
	}
	return err
}
