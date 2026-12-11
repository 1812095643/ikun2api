package service

import (
	"encoding/json"

	"github.com/MACOS-DO/sub4api/internal/pkg/antigravity"
	"github.com/tidwall/gjson"
)

// 原生响应额外保留厂商未建模的统计字段，只保留最近一帧，避免随轮次增长。
type antigravityUsageFrames struct {
	counts antigravity.GeminiUsageMetadata
	last   json.RawMessage
}

func (u *antigravityUsageFrames) observe(data []byte) bool {
	meta := gjson.GetBytes(data, "usageMetadata")
	if !meta.IsObject() {
		return false
	}
	raw := json.RawMessage(meta.Raw)
	var next antigravity.GeminiUsageMetadata
	if err := json.Unmarshal(raw, &next); err != nil {
		return false
	}
	u.counts.Merge(&next)
	u.last = raw
	return true
}

func (u *antigravityUsageFrames) billing() *ClaudeUsage {
	totals := u.counts.ClaudeUsage()
	return &ClaudeUsage{InputTokens: totals.InputTokens, OutputTokens: totals.OutputTokens, CacheReadInputTokens: totals.CacheReadInputTokens, ImageOutputTokens: totals.ImageOutputTokens}
}

func (u *antigravityUsageFrames) metadata(existing map[string]any) map[string]any {
	if existing == nil {
		existing = make(map[string]any)
	}
	// last 在 observe 中已经解析并验证，可安全合并到原响应里的元数据。
	_ = decodeOpenAIJSONUseNumber(u.last, &existing)
	m := &u.counts
	for key, counter := range map[string]*int{
		"promptTokenCount": m.PromptTokenCount, "candidatesTokenCount": m.CandidatesTokenCount, "thoughtsTokenCount": m.ThoughtsTokenCount,
		"cachedContentTokenCount": m.CachedContentTokenCount, "totalTokenCount": m.TotalTokenCount,
	} {
		if counter != nil {
			existing[key] = *counter
		}
	}
	if m.CandidatesTokensDetails != nil {
		existing["candidatesTokensDetails"] = m.CandidatesTokensDetails
	}
	if m.PromptTokensDetails != nil {
		existing["promptTokensDetails"] = m.PromptTokensDetails
	}
	return existing
}

func (u *antigravityUsageFrames) apply(response map[string]any) {
	if len(u.last) > 0 {
		meta, _ := response["usageMetadata"].(map[string]any)
		response["usageMetadata"] = u.metadata(meta)
	}
}
