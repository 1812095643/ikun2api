package service

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/config"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

// 开关和范围写入同一个设置项，避免切换范围时短暂放开未选分组。
const SettingKeyWebChat = "web_chat"

type WebChatSettings struct {
	Enabled   bool    `json:"enabled"`
	AllGroups bool    `json:"all_groups"`
	GroupIDs  []int64 `json:"group_ids"`
}

func (p WebChatSettings) Allows(groupID int64) bool {
	return p.Enabled && groupID > 0 && (p.AllGroups || slices.Contains(p.GroupIDs, groupID))
}

// 只向管理员提示部署限制，不接受客户端覆盖这两个运行条件。
func (s *SettingService) WebChatRestriction() string {
	if s.cfg == nil || s.cfg.RunMode == config.RunModeSimple {
		return "simple"
	}
	if !s.cfg.Billing.InflightReservation.Enabled {
		return "subscription_only"
	}
	return ""
}

func (s *SettingService) parseWebChatSettings(values map[string]string) *WebChatSettings {
	p := &WebChatSettings{}
	if raw, exists := values[SettingKeyWebChat]; exists {
		// 已保存的关闭状态和损坏的记录都不能回退到旧环境变量。
		if err := json.Unmarshal([]byte(raw), p); err != nil {
			return &WebChatSettings{GroupIDs: []int64{}}
		}
	} else {
		// 首次在后台保存前沿用旧版本的启动条件，升级本身不扩大开放范围。
		for _, v := range strings.Split(os.Getenv("IKUN_WEB_CHAT_GROUPS"), ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && id > 0 && !slices.Contains(p.GroupIDs, id) {
				p.GroupIDs = append(p.GroupIDs, id)
			}
		}
		p.AllGroups = len(p.GroupIDs) == 0
		p.Enabled = !p.AllGroups && s.cfg != nil && !s.cfg.Gateway.LogUpstreamErrorBody
	}
	if p.GroupIDs == nil {
		p.GroupIDs = []int64{}
	}
	if s.cfg == nil || s.cfg.RunMode == config.RunModeSimple || (!p.AllGroups && len(p.GroupIDs) == 0) {
		p.Enabled = false
	}
	return p
}

// 目录、发送及排队后转发均读取当前设置，跨实例关闭也无需等待本地缓存过期。
func (s *SettingService) GetWebChatSettings(ctx context.Context) (*WebChatSettings, error) {
	values, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyWebChat})
	if err != nil {
		return nil, err
	}
	return s.parseWebChatSettings(values), nil
}

func (s *SettingService) validateWebChatSettings(ctx context.Context, p *WebChatSettings) error {
	if p.Enabled && (s.cfg == nil || s.cfg.RunMode == config.RunModeSimple) {
		return infraerrors.BadRequest("WEB_CHAT_STANDARD_REQUIRED", "网页对话仅支持标准模式")
	}
	if p.AllGroups {
		p.GroupIDs = []int64{}
		return nil
	}
	if p.Enabled && len(p.GroupIDs) == 0 {
		return infraerrors.BadRequest("WEB_CHAT_GROUP_REQUIRED", "请至少选择一个可用分组")
	}
	slices.Sort(p.GroupIDs)
	p.GroupIDs = slices.Compact(p.GroupIDs)
	if len(p.GroupIDs) > 0 && p.GroupIDs[0] <= 0 {
		return infraerrors.BadRequest("WEB_CHAT_GROUP_INVALID", "请选择有效的网页对话分组")
	}
	// 分组下线后仍应允许管理员关闭功能，保留上次选择。
	if !p.Enabled {
		return nil
	}
	reader, ok := s.defaultSubGroupReader.(interface {
		ListActive(context.Context) ([]Group, error)
	})
	if !ok {
		return ErrBillingServiceUnavailable
	}
	groups, err := reader.ListActive(ctx)
	if err != nil {
		return err
	}
	available := make(map[int64]bool, len(groups))
	for i := range groups {
		available[groups[i].ID] = WebChatGroupAllowed(&groups[i])
	}
	for _, id := range p.GroupIDs {
		if !available[id] {
			return infraerrors.BadRequest("WEB_CHAT_GROUP_INVALID", "所选分组已停用或不支持网页对话，请刷新后重新选择")
		}
	}
	return nil
}
