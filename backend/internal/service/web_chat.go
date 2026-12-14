package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const WebChatStatus = "web_chat"

// 只使用已有聊天转换链路。强制留存、客户端专用、跨组兜底及媒体线路不进入首批开放目录。
func WebChatGroupAllowed(group *Group) bool {
	if group == nil || !group.IsActive() || group.BridgeRequired || group.ClaudeCodeOnly || group.FallbackGroupID != nil || group.FallbackGroupIDOnInvalidRequest != nil || group.ForceOpenAIFast || group.ForceOpenAIUltrafast {
		return false
	}
	switch group.Platform {
	case PlatformOpenAI, PlatformDeepseek, PlatformAnthropic, PlatformGemini, PlatformMiniMax:
		return true
	}
	return false
}

func (s *APIKeyService) WebChatUser(ctx context.Context, id int64) (*User, error) {
	u, err := s.userRepo.GetByID(ctx, id)
	if err != nil || u == nil || !u.IsActive() || u.ID != id {
		return nil, ErrGroupNotAllowed
	}
	return u, nil
}

func (s *APIKeyService) WebChatKey(ctx context.Context, userID, groupID int64, model, funding string) (*APIKey, error) {
	u, err := s.WebChatUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil || !WebChatGroupAllowed(group) || !s.canUserBindGroup(ctx, u, group) || !group.ModelAllowlist.Allows(model) {
		return nil, ErrGroupNotAllowed
	}
	if funding != FundingSourceUniversal && (funding != FundingSourceBalance || u.Balance <= 0) {
		return nil, ErrInsufficientBalance
	}
	store, ok := s.apiKeyRepo.(interface {
		WebChatAttribution(context.Context, int64, int64, string) (int64, error)
	})
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	id, err := store.WebChatAttribution(ctx, userID, groupID, funding)
	if err != nil || id <= 0 {
		return nil, ErrBillingServiceUnavailable
	}
	return &APIKey{ID: id, UserID: u.ID, User: u, GroupID: &group.ID, Group: group, FundingSource: funding, Name: "网页对话", Status: WebChatStatus}, nil
}

func (k *APIKey) IsWebChat() bool { return k != nil && k.Status == WebChatStatus }

// 保留网关原有审核行为，设置要求保存正文或摘录时不给网页会话发放报价。
func (s *ContentModerationService) WebChatPrivacyFilter(ctx context.Context) (func(int64, string) bool, error) {
	if s == nil {
		return func(int64, string) bool { return true }, nil
	}
	snapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil || snapshot == nil || snapshot.config == nil {
		return nil, ErrBillingServiceUnavailable
	}
	return func(id int64, model string) bool {
		return !snapshot.riskControlEnabled || !snapshot.config.Enabled || snapshot.config.Mode == ContentModerationModeOff || !snapshot.includesGroup(&id) || !snapshot.includesModel(model)
	}, nil
}

func WebChatEfforts(g *Group, m *PlazaModelMetadata) []string {
	if g.Platform != PlatformOpenAI || m == nil || !slices.Contains(m.Capabilities, "reasoning") || len(g.ReasoningEffortMappings) > 0 {
		return nil
	}
	levels := []string{"low", "medium", "high"}
	if v := strings.TrimSpace(g.MaxReasoningEffort); v != "" {
		maxRank, valid := reasoningEffortRank(v)
		if !valid {
			return nil
		}
		levels = slices.DeleteFunc(levels, func(s string) bool { rank, _ := reasoningEffortRank(s); return rank > maxRank })
	}
	return levels
}

// 排队后的复核只认本次有效的预留，重复叠加同一笔金额会误拦恰好用完额度的用户。
func (s *UniversalSubscriptionService) HasWebChatReservation(ctx context.Context, userID int64) (bool, error) {
	hold := InflightReservationFromContext(ctx)
	if hold == nil || hold.userID != userID || hold.universalHoldID == "" {
		return false, nil
	}
	rows, err := s.client.QueryContext(ctx, `SELECT 1 FROM universal_subscription_holds h JOIN universal_subscriptions s ON s.id=h.subscription_id
        WHERE h.id=$1 AND h.user_id=$2 AND h.state='reserved' AND h.expires_at>now() AND s.user_id=$2 AND s.status='active' AND s.starts_at<=now() AND s.expires_at>now()`, hold.universalHoldID, userID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return false, ErrUniversalUnavailable
	}
	return true, nil
}

// 与广场的可见性分开判断，避免把没有可用上游的默认目录当作可试聊方案。
func (s *GatewayService) WebChatSupport(ctx context.Context, group *Group) (func(string) bool, error) {
	accounts, err := s.listModelCatalogAccounts(ctx, &group.ID)
	if err != nil {
		return nil, err
	}
	return func(model string) bool {
		for i := range accounts {
			a := &accounts[i]
			if a.Platform == group.Platform && !a.IsClaudeWeb() && !a.IsCodexCLIOnlyEnabled() && a.IsSchedulable() && a.IsModelSupported(model) {
				return true
			}
		}
		return false
	}, nil
}

// 即使另一实例刚调整了正文审计范围，也不沿用本进程的旧准入决定。
func (s *UserRequestAuditService) WebChatBlockedGroups(ctx context.Context) ([]int64, error) {
	if s == nil || s.settings == nil {
		return nil, ErrBillingServiceUnavailable
	}
	cached, err := s.GetAuditGroupIDs(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := s.settings.GetValue(ctx, SettingKeyUserRequestAuditGroupIDs)
	if errors.Is(err, ErrSettingNotFound) {
		return cached, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return cached, nil
	}
	var live []int64
	if err := json.Unmarshal([]byte(raw), &live); err != nil {
		return nil, err
	}
	return append(cached, live...), nil
}
