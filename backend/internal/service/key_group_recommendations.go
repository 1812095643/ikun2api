package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const keyGroupRecommendationsKey = "api_key_group_recommendations"

var recommendationColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// 配置顺序即展示顺序；每个标签按顺序优先选择第一条可绑定的分组。
type KeyGroupRecommendation struct {
	Label       string  `json:"label"`
	Description string  `json:"description"`
	Color       string  `json:"color"`
	Enabled     bool    `json:"enabled"`
	GroupIDs    []int64 `json:"group_ids"`
}

func (s *SettingService) GetKeyGroupRecommendations(ctx context.Context) ([]KeyGroupRecommendation, error) {
	raw, err := s.settingRepo.GetValue(ctx, keyGroupRecommendationsKey)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && raw == "") {
		return []KeyGroupRecommendation{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []KeyGroupRecommendation
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("读取密钥推荐配置: %w", err)
	}
	return items, nil
}

func (s *SettingService) SetKeyGroupRecommendations(ctx context.Context, items []KeyGroupRecommendation, groups []Group) error {
	invalid := func(msg string) error { return infraerrors.BadRequest("INVALID_KEY_RECOMMENDATIONS", msg) }
	if items == nil || len(items) > 20 {
		return invalid("请提交推荐标签列表，最多支持 20 个标签")
	}
	known := make(map[int64]bool, len(groups))
	for _, group := range groups {
		known[group.ID] = true
	}
	labels := make(map[string]bool, len(items))
	for i := range items {
		item := &items[i]
		item.Label = strings.TrimSpace(item.Label)
		item.Description = strings.TrimSpace(item.Description)
		item.Color = strings.TrimSpace(item.Color)
		name := strings.ToLower(item.Label)
		if name == "" || utf8.RuneCountInString(item.Label) > 24 || strings.IndexFunc(item.Label, unicode.IsControl) >= 0 || labels[name] {
			return invalid(fmt.Sprintf("第 %d 个标签请填写不重复的名称，最多 24 个字符", i+1))
		}
		labels[name] = true
		if utf8.RuneCountInString(item.Description) > 200 || strings.ContainsRune(item.Description, '\x00') {
			return invalid("请检查推荐说明，最多 200 个字符")
		}
		if item.Color != "" && !recommendationColor.MatchString(item.Color) {
			return invalid("标签颜色请使用六位十六进制色值，例如 #1677ff")
		}
		if len(item.GroupIDs) == 0 || len(item.GroupIDs) > 32 {
			return invalid("每个标签请关联 1 至 32 个分组")
		}
		seen := make(map[int64]bool, len(item.GroupIDs))
		for _, id := range item.GroupIDs {
			if id <= 0 || !known[id] || seen[id] {
				return invalid(fmt.Sprintf("请检查第 %d 个标签，分组不存在或已重复选择", i+1))
			}
			seen[id] = true
		}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return s.settingRepo.Set(ctx, keyGroupRecommendationsKey, string(data))
}

// 分组推荐不授予额外权限。只允许传入当前用户 GetAvailableGroups 的结果，
// 不把隐藏标签、失效分组或用户无权绑定的专属分组 ID 下发到浏览器。
func VisibleKeyGroupRecommendations(items []KeyGroupRecommendation, available []Group) []KeyGroupRecommendation {
	allowed := make(map[int64]bool, len(available))
	for i := range available {
		if available[i].IsActive() {
			allowed[available[i].ID] = true
		}
	}
	visible := make([]KeyGroupRecommendation, 0, len(items))
	for _, item := range items {
		if !item.Enabled {
			continue
		}
		ids := make([]int64, 0, len(item.GroupIDs))
		for _, id := range item.GroupIDs {
			if allowed[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			item.GroupIDs = ids
			visible = append(visible, item)
		}
	}
	return visible
}
