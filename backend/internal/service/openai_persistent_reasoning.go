package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const persistentReasoningPath = "reasoning.experimental.persistent"

func isGPT63Astra(model string) bool {
	base, _ := openai.MatchGPT63AstraModel(model)
	return base != ""
}

func persistentEffort(raw string, models ...string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "persistent":
		return true
	case "disabled":
		// 客户端自行计时时使用此协议值。
		for _, model := range models {
			if isGPT63Astra(model) {
				return true
			}
		}
	}
	return false
}

// 转换前校验原始计时参数，避免掩盖无效时长或强度冲突。
func persistentReasoningRequest(body []byte, models ...string) (bool, error) {
	var config gjson.Result
	var fixed, persistent bool
	parseRawJSONView(body).ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "reasoning":
			config = value.Get("experimental.persistent")
			value = value.Get("effort")
		case "output_config":
			value = value.Get("effort")
		case "reasoning_effort":
		default:
			return true
		}
		if value.Exists() {
			if persistentEffort(value.String(), models...) {
				persistent = true
			} else {
				fixed = true
			}
		}
		return true
	})
	if config.Exists() && (!config.IsObject() || config.Get("deadline").String() != "24h") {
		return false, errors.New(`reasoning.experimental.persistent.deadline must be "24h"`)
	}
	if (config.Exists() && (fixed || persistent)) || (fixed && persistent) {
		return false, errors.New("persistent reasoning cannot be combined with a fixed reasoning effort")
	}
	if config.Exists() || persistent {
		return true, nil
	}
	if !fixed {
		for _, model := range models {
			if _, effort := openai.MatchGPT63AstraModel(model); effort == "persistent" {
				return true, nil
			}
		}
	}
	return false, nil
}

func hasNativePersistentReasoning(reasoning map[string]any) bool {
	experimental, _ := reasoning["experimental"].(map[string]any)
	_, ok := experimental["persistent"]
	return ok
}

func removePersistentReasoning(body []byte) ([]byte, error) {
	if !gjson.GetBytes(body, persistentReasoningPath).Exists() {
		return body, nil
	}
	out, err := sjson.DeleteBytes(body, persistentReasoningPath)
	if err == nil && len(gjson.GetBytes(out, "reasoning.experimental").Map()) == 0 {
		return sjson.DeleteBytes(out, "reasoning.experimental")
	}
	return out, err
}

// Responses 由上游计时，Codex 由客户端计时，两者都不代表后台模式。
func encodePersistentReasoning(body []byte, account *Account, model string, compact bool, models ...string) ([]byte, error) {
	if !account.IsOpenAI() {
		return body, nil
	}
	if len(models) == 0 {
		models = []string{model}
	}
	// 别名仅用于网关选择，不能发给上游；显式强度优先。
	if base, effort := openai.MatchGPT63AstraModel(gjson.GetBytes(body, "model").String()); base != "" && effort != "" {
		var err error
		body, err = sjson.SetBytes(body, "model", base)
		if err != nil {
			return body, err
		}
		if effort != "persistent" && !gjson.GetBytes(body, "reasoning.effort").Exists() && !gjson.GetBytes(body, persistentReasoningPath).Exists() {
			body, err = sjson.SetBytes(body, "reasoning.effort", effort)
			if err != nil {
				return body, err
			}
		}
	}
	persistent, err := persistentReasoningRequest(body, models...)
	if err != nil || !persistent {
		return body, err
	}
	if !isGPT63Astra(model) {
		return body, errors.New("persistent reasoning requires gpt-6.3-astra")
	}
	for _, path := range []string{"reasoning_effort", "output_config.effort"} {
		if gjson.GetBytes(body, path).Exists() {
			body, err = sjson.DeleteBytes(body, path)
			if err != nil {
				return nil, err
			}
		}
	}
	if account.UsesOpenAICodexProtocol() {
		body, err = removePersistentReasoning(body)
		if err != nil || gjson.GetBytes(body, "reasoning.effort").String() == "disabled" {
			return body, err
		}
		return sjson.SetBytes(body, "reasoning.effort", "disabled")
	}
	if compact {
		return body, errors.New("persistent reasoning requires Responses generation, not /compact")
	}
	if gjson.GetBytes(body, "reasoning.effort").Exists() {
		body, err = sjson.DeleteBytes(body, "reasoning.effort")
		if err != nil {
			return nil, err
		}
	}
	if !gjson.GetBytes(body, persistentReasoningPath).Exists() {
		body, err = sjson.SetBytes(body, persistentReasoningPath+".deadline", "24h")
		if err != nil {
			return nil, err
		}
	}
	tools := gjson.GetBytes(body, "tools")
	if !tools.Exists() || tools.Type == gjson.Null {
		return sjson.SetRawBytes(body, "tools", []byte(`[{"type":"clock"}]`))
	}
	if !tools.IsArray() {
		return body, errors.New("persistent reasoning requires tools to be an array")
	}
	if tools.Get(`#(type=="clock")`).Exists() {
		return body, nil
	}
	return sjson.SetRawBytes(body, "tools.-1", []byte(`{"type":"clock"}`))
}

func prepareHTTPPersistentReasoning(ctx context.Context, c *gin.Context, account *Account, body []byte, model, originalModel string, compact bool, write func(*gin.Context, int, string, string)) ([]byte, error) {
	if !account.IsOpenAI() {
		return body, nil
	}
	var err error
	body, _, err = enforceOpenAIGPT63PersistentCeilingFromContext(ctx, account, model, body)
	if err == nil {
		body, err = encodePersistentReasoning(body, account, model, compact, originalModel, model)
	}
	if err != nil {
		if IsReasoningEffortPolicyDenied(err) {
			MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
			write(c, http.StatusForbidden, "permission_error", err.Error())
		} else {
			write(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		}
	}
	return body, err
}

func requestedAstraEffort(ctx context.Context, original []byte, model, billingModel string) *string {
	if !isGPT63Astra(model) {
		return nil
	}
	if requested := RequestedReasoningEffortFromContext(ctx); requested != nil {
		return requested
	}
	return CanonicalRequestedReasoningEffort(original, gjson.GetBytes(original, "model").String(), billingModel, model)
}

func rejectPersistentChatOnly(account *Account, body []byte, models ...string) error {
	if !account.IsOpenAI() {
		return nil
	}
	persistent, err := persistentReasoningRequest(body, models...)
	if err != nil {
		return err
	}
	if persistent {
		return errors.New("persistent reasoning requires Responses; this account only supports Chat Completions")
	}
	return nil
}

func prepareOpenAIWSReasoning(payload []byte, account *Account, hooks *OpenAIWSIngressHooks, model, requested string, mapped ...string) ([]byte, error) {
	models := append([]string{requested, model}, mapped...)
	if account.IsOpenAI() {
		if _, err := persistentReasoningRequest(payload, models...); err != nil {
			return nil, err
		}
	}
	body, err := applyOpenAIWSReasoningEffortPolicy(payload, hooks)
	if err != nil {
		return nil, err
	}
	body, err = enforceOpenAIWSGPT63PersistentCeiling(body, model, hooks)
	if err != nil {
		return nil, err
	}
	return encodePersistentReasoning(body, account, model, false, models...)
}
