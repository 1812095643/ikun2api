package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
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
	return &claudeWebAccountSwitch{binding: binding, cause: cause, signal: &UpstreamFailoverError{
		StatusCode: status, SafeToFailoverAfterWrite: true, Scope: GatewayFailureScopeAccount,
		Reason: ClaudeWebAccountFailoverReason, NextAccountAction: NextAccountRetry,
	}}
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
func claudeWebRejectedBeforeGeneration(err error) bool {
	var upstream *claudeweb.CompletionError
	if !errors.As(err, &upstream) || upstream.UpstreamStage != "completion" {
		return false
	}
	return upstream.StatusCode == http.StatusUnauthorized || upstream.StatusCode == http.StatusForbidden ||
		upstream.StatusCode == http.StatusTooManyRequests || upstream.StatusCode >= http.StatusInternalServerError
}

func claudeWebRetryablePreparation(err error) bool {
	var transport *claudeweb.TransportError
	if errors.As(err, &transport) {
		return !errors.Is(err, ErrProxyQuarantined) && classifyUpstreamTransportError(transport.Err) == upstreamTransportTransient
	}
	var upstream *claudeweb.CompletionError
	if !errors.As(err, &upstream) {
		return false
	}
	return upstream.StatusCode == http.StatusUnauthorized || upstream.StatusCode == http.StatusForbidden ||
		upstream.StatusCode == http.StatusTooManyRequests || upstream.StatusCode >= http.StatusInternalServerError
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
	*used = true
	if err := sleepWithContext(ctx, claudeWebRetryDelay); err != nil {
		return err
	}
	if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
		return err
	}
	return run()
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
