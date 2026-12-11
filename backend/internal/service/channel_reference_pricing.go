package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// 参考价单位为美元每 token。空指针表示上游未提供。
type ChannelReferencePrice struct {
	Source            string   `json:"source"`
	MatchedModel      string   `json:"matched_model"`
	InputPrice        *float64 `json:"input_price,omitempty"`
	OutputPrice       *float64 `json:"output_price,omitempty"`
	CacheReadPrice    *float64 `json:"cache_read_price,omitempty"`
	CacheWritePrice   *float64 `json:"cache_write_price,omitempty"`
	CacheWrite1hPrice *float64 `json:"cache_write_1h_price,omitempty"`
	ImageInputPrice   *float64 `json:"image_input_price,omitempty"`
	ImageOutputPrice  *float64 `json:"image_output_price,omitempty"`
}

type ChannelReferencePriceResult struct {
	Prices  map[string]ChannelReferencePrice `json:"prices"`
	Missing []string                         `json:"missing"`
}

// 这里只记录字段是否可用于草稿，价格读取当前目录快照。
type channelReferenceFields uint8

func flatChannelReferenceFields(raw json.RawMessage, e *LiteLLMRawEntry) channelReferenceFields {
	const (
		inputIndex = iota
		outputIndex
		cacheReadIndex
		cacheWriteIndex
		cacheWrite1hIndex
		imageInputIndex
		imageOutputIndex
	)
	var fields channelReferenceFields
	values := [...]*float64{e.InputCostPerToken, e.OutputCostPerToken, e.CacheReadInputTokenCost, e.CacheCreationInputTokenCost, e.CacheCreationInputTokenCostAbove1hr, e.InputCostPerImageToken, e.OutputCostPerImageToken}
	for i, v := range values {
		if v != nil && *v >= 0 {
			fields |= 1 << i
		}
	}
	if e.LongContextInputCostMultiplier != nil && *e.LongContextInputCostMultiplier != 1 {
		fields &^= 1<<inputIndex | 1<<cacheReadIndex | 1<<cacheWriteIndex | 1<<cacheWrite1hIndex
	}
	if e.LongContextOutputCostMultiplier != nil && *e.LongContextOutputCostMultiplier != 1 {
		fields &^= 1 << outputIndex
	}
	if e.CacheReadInputImageTokenCost != nil && e.CacheReadInputTokenCost != nil && *e.CacheReadInputImageTokenCost != *e.CacheReadInputTokenCost {
		fields &^= 1 << cacheReadIndex // 渠道规则无法单独表达图片缓存价格。
	}
	if !bytes.Contains(raw, []byte("_above_")) && !bytes.Contains(raw, []byte("output_cost_per_reasoning_token")) {
		return fields
	}
	// 从源条目核对各类阈值，避免把阶梯价当成一个固定价格。
	gjson.ParseBytes(raw).ForEach(func(k, v gjson.Result) bool {
		key := k.Str
		if strings.HasSuffix(key, "_priority") || strings.HasSuffix(key, "_flex") || strings.HasSuffix(key, "_batches") {
			return true
		}
		var index int
		switch {
		case strings.HasPrefix(key, "input_cost_per_token_above_"):
			index = inputIndex
		case strings.HasPrefix(key, "output_cost_per_token_above_"), key == "output_cost_per_reasoning_token":
			index = outputIndex
		case strings.HasPrefix(key, "cache_read_input_token_cost_above_"):
			index = cacheReadIndex
		case strings.HasPrefix(key, "cache_creation_input_token_cost_above_1hr_above_"):
			index = cacheWrite1hIndex
		case strings.HasPrefix(key, "cache_creation_input_token_cost_above_") && key != "cache_creation_input_token_cost_above_1hr":
			index = cacheWriteIndex
		case strings.HasPrefix(key, "input_cost_per_image_token_above_"):
			index = imageInputIndex
		case strings.HasPrefix(key, "output_cost_per_image_token_above_"):
			index = imageOutputIndex
		default:
			return true
		}
		if values[index] != nil && (v.Type != gjson.Number || v.Num != *values[index]) {
			fields &^= 1 << index
		}
		return true
	})
	return fields
}

func (p *LiteLLMModelPricing) channelReference(name string) (ChannelReferencePrice, bool) {
	if p.channelReferenceFields == 0 {
		return ChannelReferencePrice{}, false
	}
	r := ChannelReferencePrice{Source: "catalog", MatchedModel: name}
	values := [...]float64{p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost, p.CacheCreationInputTokenCost, p.CacheCreationInputTokenCostAbove1hr, p.InputCostPerImageToken, p.OutputCostPerImageToken}
	targets := [...]**float64{&r.InputPrice, &r.OutputPrice, &r.CacheReadPrice, &r.CacheWritePrice, &r.CacheWrite1hPrice, &r.ImageInputPrice, &r.ImageOutputPrice}
	for i, target := range targets {
		if p.channelReferenceFields&(1<<i) != 0 {
			*target = &values[i]
		}
	}
	return r, true
}

// 仅接受有明确归属的模型前缀，防止同名模型用错价格。
var referenceNamespaces = [...]struct{ prefix, modelPrefix string }{
	{"gemini/", "gemini-"}, {"google/", "gemini-"}, {"vertex_ai/", "gemini-"}, {"models/", "gemini-"}, {"publishers/google/models/", "gemini-"},
	{"anthropic/", "claude-"}, {"openai/", "gpt-"},
}

func referenceModelID(id string) string {
	for _, ns := range referenceNamespaces {
		if base, ok := strings.CutPrefix(id, ns.prefix); ok && strings.HasPrefix(base, ns.modelPrefix) && !strings.Contains(base, "/") {
			return base
		}
	}
	return id
}

func geminiReferenceFamily(id string) string {
	for _, suffix := range []string{"-low", "-medium", "-high", "-xhigh"} {
		if base, ok := strings.CutSuffix(id, suffix); ok {
			if suffix == "-xhigh" && (base == "gemini-4-carbon" || base == "gemini-4-argon") {
				return ""
			}
			id = base
			break
		}
	}
	switch id {
	case "gemini-4-neon", "gemini-4-hydrogen", "gemini-4-carbon", "gemini-4-argon":
		return id
	}
	return ""
}

func (s *PricingService) catalogReferenceLocked(requested, id, family string) (ChannelReferencePrice, bool) {
	if p := s.pricingData[requested]; p != nil {
		return p.channelReference(requested)
	}
	for _, base := range [...]string{id, family} {
		if base == "" || strings.Contains(base, "/") {
			continue
		}
		if p := s.pricingData[base]; p != nil {
			return p.channelReference(base)
		}
		for _, ns := range referenceNamespaces {
			if strings.HasPrefix(base, ns.modelPrefix) {
				key := ns.prefix + base
				if p := s.pricingData[key]; p != nil {
					return p.channelReference(key)
				}
			}
		}
		if base == family {
			break
		}
	}
	return ChannelReferencePrice{}, false
}

func (s *PricingService) ChannelReferencePrices(ctx context.Context, models []string) ChannelReferencePriceResult {
	return s.resolveChannelReferences(ctx, models, googleStandardReferences)
}

func (s *PricingService) resolveChannelReferences(ctx context.Context, models []string, fetch func(context.Context) (map[string]ChannelReferencePrice, error)) ChannelReferencePriceResult {
	result := ChannelReferencePriceResult{Prices: make(map[string]ChannelReferencePrice), Missing: []string{}}
	seen := make(map[string]bool, len(models))
	needGoogle := false
	s.mu.RLock()
	for _, requested := range models {
		if seen[requested] {
			continue
		}
		seen[requested] = true
		id := referenceModelID(requested)
		family := geminiReferenceFamily(id)
		if price, ok := s.catalogReferenceLocked(requested, id, family); ok {
			result.Prices[requested] = price
		} else {
			result.Missing = append(result.Missing, requested)
			needGoogle = needGoogle || family != ""
		}
	}
	s.mu.RUnlock()
	if !needGoogle {
		return result
	}
	google, err := fetch(ctx)
	if err != nil {
		return result
	}
	missing := result.Missing[:0]
	for _, requested := range result.Missing {
		family := geminiReferenceFamily(referenceModelID(requested))
		if price, ok := google[family]; ok && family != "" {
			result.Prices[requested] = price
		} else {
			missing = append(missing, requested)
		}
	}
	result.Missing = missing
	return result
}
