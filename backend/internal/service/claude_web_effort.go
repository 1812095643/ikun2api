package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/claude"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/tidwall/gjson"
)

const claudeWebDefaultEffort = "xhigh"

func resolveClaudeWebThinking(ctx context.Context, account *Account, parsed *ParsedRequest, prepared *claudeweb.PreparedMessages, turnEffortOverride bool) (effort, mode string, err error) {
	model := strings.TrimSuffix(account.GetMappedModel(parsed.Model), "-thinking")
	levels := claude.EffortLevelsForModel(model)
	rawEffort := strings.TrimSpace(prepared.Request.OutputConfig.Effort)
	if prepared.TurnEffort != "" {
		rawEffort = prepared.TurnEffort
		turnEffortOverride = true
	}
	mode = "auto"
	if strings.EqualFold(prepared.Request.Thinking.Type, "disabled") {
		mode = "off"
	}
	if rawEffort == "" && mode == "off" {
		return "", mode, nil
	}
	// 老模型只有开关或完全不支持思考，保留原来的网页能力。
	if levels == nil && rawEffort == "" {
		return "", "", nil
	}
	effort = rawEffort
	if effort == "" || turnEffortOverride {
		modelForPolicy := gatewaySchedulingModelFromContext(ctx)
		if modelForPolicy == "" {
			modelForPolicy = parsed.Model
		}
		effort, err = applyClaudeWebEffortPolicy(ctx, parsed.GroupID, modelForPolicy, effort)
		if err != nil {
			return "", "", err
		}
	}
	if strings.EqualFold(effort, "none") {
		return "", "off", nil
	}
	effort = NormalizeMaxReasoningEffort(effort)
	if effort == "" {
		return "", "", &claudeweb.RequestError{Message: "Invalid thinking effort. Use low, medium, high, xhigh, or max."}
	}
	if effort == "minimal" {
		effort = "low"
	}
	if len(levels) > 0 && !slices.Contains(levels, effort) {
		if rawEffort != "" {
			return "", "", &claudeweb.RequestError{Message: "The requested thinking effort is not supported by this model."}
		}
		// 选择不超过缺省值和分组上限的最近档位，避免把 xhigh 提升到 max。
		maxRank, _ := reasoningEffortRank(effort)
		for i := len(levels) - 1; i >= 0; i-- {
			if rank, _ := reasoningEffortRank(levels[i]); rank <= maxRank {
				return levels[i], mode, nil
			}
		}
	}
	return effort, mode, nil
}

// 顶层参数已经由入口处理。这里只处理内联档位和网关生成的缺省值，避免重复执行映射。
func applyClaudeWebEffortPolicy(ctx context.Context, groupID *int64, model, effort string) (string, error) {
	defaulted := effort == ""
	if defaulted {
		effort = claudeWebDefaultEffort
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) || groupID == nil || group.ID != *groupID {
		group = gatewayTokenRequestBillingGroupFromContext(ctx)
	}
	if !IsGroupContextValid(group) || groupID == nil || group.ID != *groupID {
		return effort, nil
	}
	maxEffort, mappings, overLimit := group.MaxReasoningEffort, group.ReasoningEffortMappings, group.MaxReasoningEffortOverLimit
	// 与 Anthropic 入口一致，复合分组中的 minimal 对应 Claude 的 low。
	if NormalizeMaxReasoningEffort(maxEffort) == "minimal" {
		maxEffort = "low"
	}
	if defaulted {
		// 缺省值不是用户选档，只按分组上限下调，不触发显式档位的拒绝规则。
		mappings, overLimit = nil, ReasoningEffortOverLimitDowngrade
	}
	if maxEffort == "" && len(mappings) == 0 {
		return effort, nil
	}
	payload, _ := json.Marshal(map[string]string{"model": model, "reasoning_effort": effort})
	body, _, err := ApplyReasoningEffortPolicy(payload, maxEffort, mappings, overLimit)
	if err != nil {
		return "", err
	}
	return gjson.GetBytes(body, "reasoning_effort").Str, nil
}
