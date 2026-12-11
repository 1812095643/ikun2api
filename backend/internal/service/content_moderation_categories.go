package service

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// IDs stay stable when names or instructions change, including in historical logs.
type ContentModerationCustomCategory struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Instructions string  `json:"instructions"`
	Threshold    float64 `json:"threshold"`
	Enforce      bool    `json:"enforce,omitempty"`
}

var moderationCustomCategoryID = regexp.MustCompile(`^custom_[a-z0-9][a-z0-9_-]{0,56}$`)

func validateModerationCustomCategories(engine string, categories []ContentModerationCustomCategory) error {
	if len(categories) > 0 && engine != ContentModerationEngineTypeSafe && engine != ContentModerationEngineCloudflare {
		return fmt.Errorf("自定义分类仅支持 Cloudflare Workers AI 和 TypeSafe/JEV")
	}
	seen := make(map[string]struct{}, len(categories))
	for i := range categories {
		category := &categories[i]
		category.Name = strings.TrimSpace(category.Name)
		category.Instructions = strings.TrimSpace(category.Instructions)
		if !moderationCustomCategoryID.MatchString(category.ID) {
			return fmt.Errorf("自定义分类 %d 的 ID 无效：须为 custom_ 前缀加 1-57 位小写字母、数字、下划线或连字符，首位为字母或数字，总长不超过 64", i+1)
		}
		if _, exists := seen[category.ID]; exists {
			return fmt.Errorf("自定义分类 %d 的 ID 重复", i+1)
		}
		seen[category.ID] = struct{}{}
		if category.Name == "" || category.Instructions == "" {
			return fmt.Errorf("自定义分类 %d 的名称和判断提示词不能为空", i+1)
		}
		if math.IsNaN(category.Threshold) || math.IsInf(category.Threshold, 0) || category.Threshold < 0 || category.Threshold > 1 {
			return fmt.Errorf("自定义分类 %d 的阈值必须在 0 到 1 之间", i+1)
		}
	}
	return nil
}

func moderationConfiguredThresholds(engine string, thresholds map[string]float64, categories []ContentModerationCustomCategory) map[string]float64 {
	out := mergeContentModerationThresholds(moderationEngineDefaults(engine).Thresholds, thresholds)
	if engine == ContentModerationEngineTypeSafe || engine == ContentModerationEngineCloudflare {
		for _, category := range categories {
			out[category.ID] = category.Threshold
		}
	}
	return out
}

func moderationCustomCategoryNames(categories []ContentModerationCustomCategory) map[string]string {
	if len(categories) == 0 {
		return nil
	}
	names := make(map[string]string, len(categories))
	for _, category := range categories {
		names[category.ID] = category.Name
	}
	return names
}

// 扩展分类只接受已配置的稳定 ID。固定遍历顺序，分数相同也能得到一致的展示。
func moderationScoreCategoryOrder(thresholds map[string]float64) []string {
	ordered := make([]string, 0, len(contentModerationCategoryOrder)+len(thresholds))
	for _, id := range contentModerationCategoryOrder {
		if id == "probe" {
			if _, configured := thresholds[id]; !configured {
				continue
			}
		}
		ordered = append(ordered, id)
	}
	start := len(ordered)
	for id := range thresholds {
		if moderationCustomCategoryID.MatchString(id) {
			ordered = append(ordered, id)
		}
	}
	sort.Strings(ordered[start:])
	return ordered
}

// 探针只记录。自定义分类只有在管理员明确启用处置后，才参与拦截、通知、哈希和违规计数。
func moderationEnforcedScores(cfg *ContentModerationConfig, scores map[string]float64) map[string]float64 {
	if cfg.Engine != ContentModerationEngineTypeSafe && cfg.Engine != ContentModerationEngineCloudflare {
		return scores
	}
	out := make(map[string]float64, len(scores))
	for key, value := range scores {
		if key != "probe" && !strings.HasPrefix(key, "custom_") {
			out[key] = value
		}
	}
	for _, category := range cfg.CustomCategories {
		if value, ok := scores[category.ID]; category.Enforce && ok {
			out[category.ID] = value
		}
	}
	return out
}
