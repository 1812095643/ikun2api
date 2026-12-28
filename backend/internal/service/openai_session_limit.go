package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"
)

const (
	DefaultOpenAIOAuthConcurrency = 5
	defaultOpenAIOAuthSessions    = 5
	defaultOpenAIOAuthIdleMinutes = 10
)

// 仅创建时补默认值，显式零表示关闭。
func (a *Account) applyOpenAIOAuthCapacityDefaults() {
	if !a.IsOpenAIOAuth() {
		return
	}
	if a.Concurrency <= 0 {
		a.Concurrency = DefaultOpenAIOAuthConcurrency
	}
	if a.Extra == nil {
		a.Extra = make(map[string]any, 2)
	}
	if _, present := a.Extra["max_sessions"]; !present {
		a.Extra["max_sessions"] = defaultOpenAIOAuthSessions
	}
	if _, present := a.Extra["session_idle_timeout_minutes"]; !present && a.GetMaxSessions() > 0 {
		a.Extra["session_idle_timeout_minutes"] = defaultOpenAIOAuthIdleMinutes
	}
}

func (a *Account) openAISessionLimited() bool {
	return a != nil && a.IsOpenAIOAuth() && a.GetMaxSessions() > 0
}

type openAIQuotaKey struct{}

// WithOpenAIQuotaKey 仅为无状态请求提供独立计数，不改写上游缓存键。
func WithOpenAIQuotaKey(ctx context.Context, apiKeyID int64) context.Context {
	return context.WithValue(ctx, openAIQuotaKey{}, apiKeyID)
}

func openAIQuotaHash(ctx context.Context, hash string) string {
	if hash != "" && !strings.HasPrefix(hash, "openai-pool-retry-") {
		return hash
	}
	if id, _ := ctx.Value(openAIQuotaKey{}).(int64); id > 0 {
		return DeriveSessionHashFromSeed("stateless:" + scopeSessionSeed("openai", id))
	}
	return ""
}

// AdmitOpenAISession 在取得并发槽并通过价格检查后预留，失败重试不延长原会话。
func (s *OpenAIGatewayService) AdmitOpenAISession(ctx context.Context, groupID *int64, selection *AccountSelectionResult, sessionHash string) (bool, error) {
	if selection == nil || selection.Account == nil {
		return false, ErrNoAvailableAccounts
	}
	if selection.finishSession != nil {
		return true, nil
	}
	account := selection.Account
	if !account.openAISessionLimited() {
		if selection.PreserveStickyBinding() {
			return true, nil
		}
		if err := s.BindStickySessionAfterProfitAdmission(ctx, groupID, sessionHash, account.ID); err != nil {
			slog.Warn("openai.session_bind_failed", "account_id", account.ID, "error", err)
		}
		return true, nil
	}
	hash := openAIQuotaHash(ctx, sessionHash)
	if hash == "" || s.sessionLimitCache == nil {
		return false, fmt.Errorf("OpenAI session admission identity or cache unavailable")
	}
	idle := time.Duration(account.GetSessionIdleTimeoutMinutes()) * time.Minute
	finish, err := s.sessionLimitCache.ReserveOpenAISession(ctx, account.ID, hash, account.GetMaxSessions(), idle)
	if finish == nil || err != nil {
		return false, err
	}
	ttl := selection.pendingStickyTTL
	selection.finishSession = func(served bool) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		owner, err := finish(cleanup, served)
		if err != nil {
			slog.Warn("openai.session_settlement_failed", "account_id", account.ID, "error", err)
			return
		}
		if !owner || !served || sessionHash == "" || selection.PreserveStickyBinding() {
			return
		}
		if ttl > 0 && !gatewayProfitControlGateActive(cleanup) {
			err = s.setStickySessionAccountID(cleanup, groupID, sessionHash, account.ID, ttl)
		} else {
			err = s.BindStickySessionAfterProfitAdmission(cleanup, groupID, sessionHash, account.ID)
		}
		if err != nil {
			slog.Warn("openai.session_bind_failed", "account_id", account.ID, "error", err)
		}
	}
	return true, nil
}

// FinishOpenAISession 由实际转发结果决定归属，与断开时释放并发槽分开。
func (r *AccountSelectionResult) FinishOpenAISession(result *OpenAIForwardResult, err error) {
	if r == nil || r.finishSession == nil {
		return
	}
	served := result != nil && ((err == nil && !result.ClientDisconnect && result.UpstreamTerminalEvent != "response.failed" && result.UpstreamTerminalEvent != "error") ||
		openAIUsageHasTokens(&result.Usage) || result.ImageCount > 0)
	r.settleOpenAISession(served)
}

func (r *AccountSelectionResult) settleOpenAISession(served bool) {
	if finish := r.finishSession; finish != nil {
		r.finishSession = nil
		finish(served)
	}
}

// 只检查最终候选。会话满时局部排除，不改变调用方的上游重试次数和排除列表。
func (s *OpenAIGatewayService) selectWithOpenAISessionLimit(ctx context.Context, groupID *int64, sessionHash string, excluded map[int64]struct{}, strictPrevious bool, selectOnce func(map[int64]struct{}) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error)) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	var local map[int64]struct{}
	for {
		selection, decision, err := selectOnce(excluded)
		if err != nil || selection == nil || !selection.Account.openAISessionLimited() {
			return selection, decision, err
		}
		account := selection.Account
		register := selection.Acquired && !selection.ProfitGateActive()
		var allowed bool
		if register {
			allowed, err = s.AdmitOpenAISession(ctx, groupID, selection, sessionHash)
		} else if hash := openAIQuotaHash(ctx, sessionHash); hash == "" || s.sessionLimitCache == nil {
			err = fmt.Errorf("OpenAI session admission identity or cache unavailable")
		} else {
			allowed, err = s.sessionLimitCache.CanRegisterSession(ctx, account.ID, hash, account.GetMaxSessions(), time.Duration(account.GetSessionIdleTimeoutMinutes())*time.Minute)
		}
		if err == nil && allowed {
			return selection, decision, nil
		}
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		if err != nil {
			return nil, decision, fmt.Errorf("OpenAI session admission: %w", err)
		}
		if _, repeated := excluded[account.ID]; repeated || (strictPrevious && decision.StickyPreviousHit) {
			return nil, decision, ErrNoAvailableAccounts
		}
		if local == nil {
			local = make(map[int64]struct{}, len(excluded)+1)
			maps.Copy(local, excluded)
			excluded = local
		}
		local[account.ID] = struct{}{}
	}
}
