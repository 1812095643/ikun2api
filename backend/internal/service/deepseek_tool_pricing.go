package service

import (
	"context"
	"math"
	"strings"
)

type DeepSeekTool string

const (
	DeepSeekToolSearch DeepSeekTool = "search"
	DeepSeekToolFetch  DeepSeekTool = "fetch"
	DeepSeekToolOCR    DeepSeekTool = "ocr"
	DeepSeekToolTTS    DeepSeekTool = "tts"
	DeepSeekToolASR    DeepSeekTool = "asr"
)

func (tool DeepSeekTool) Path() string  { return "/v1/tools/" + string(tool) }
func (tool DeepSeekTool) Model() string { return "deepseek-tools-" + string(tool) }

func (tool DeepSeekTool) RequestLimit() int64 {
	switch tool {
	case DeepSeekToolOCR:
		return 101 << 20
	case DeepSeekToolASR:
		return 9 << 20
	case DeepSeekToolTTS:
		return 64 << 10
	default:
		return 128 << 10
	}
}

var deepSeekTools = [...]DeepSeekTool{DeepSeekToolSearch, DeepSeekToolFetch, DeepSeekToolOCR, DeepSeekToolTTS, DeepSeekToolASR}

func isDeepSeekToolBillingLabel(model string) bool {
	for _, tool := range deepSeekTools {
		if strings.EqualFold(strings.TrimSpace(model), tool.Model()) {
			return true
		}
	}
	return false
}

func (tool DeepSeekTool) basePrice() (price float64, scale int, unit string) {
	// 站内默认基准价；不随聊天模型价格或官方促销变化。
	switch tool {
	case DeepSeekToolSearch, DeepSeekToolFetch:
		return 0.005, 1, "request"
	case DeepSeekToolOCR:
		return 0.0015, 1, "page"
	case DeepSeekToolTTS:
		return 300, 1_000_000, "million_characters"
	case DeepSeekToolASR:
		return 0.78, 3600, "hour"
	default:
		return 0, 0, ""
	}
}

type deepSeekToolQuote struct {
	tool       DeepSeekTool
	price      float64
	scale      int
	multiplier float64
}

type deepSeekToolQuoteKey struct{}

type deepSeekToolUsage struct {
	quote deepSeekToolQuote
	units int
}

func (q deepSeekToolQuote) cost(units int) *CostBreakdown {
	base := q.price * (float64(units) / float64(q.scale))
	return &CostBreakdown{
		TotalCost: base, ActualCost: base * q.multiplier,
		BillingMode: string(BillingModePerRequest),
	}
}

// WithDeepSeekToolPricing 固定本次请求的单价和倍率，让预留与异步扣费使用同一份价格。
func (s *OpenAIGatewayService) WithDeepSeekToolPricing(ctx context.Context, key *APIKey, tool DeepSeekTool) context.Context {
	if key == nil || key.Group == nil || key.GroupID == nil || key.User == nil || key.Group.Platform != PlatformDeepseek {
		return ctx
	}
	price, scale, _ := resolveDeepSeekToolUnitPrice(WithDownstreamPricing(ctx, isDownstreamAPIKey(key)), s.channelService, key.Group, *key.GroupID, tool)
	if scale == 0 {
		return ctx
	}
	multiplier := s.ResolveUserGroupRateMultiplier(ctx, key.User.ID, *key.GroupID, key.Group.RateMultiplier)
	if multiplier < 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		multiplier = 0
	}
	return context.WithValue(ctx, deepSeekToolQuoteKey{}, deepSeekToolQuote{tool, price, scale, multiplier})
}

// 广场报价与实际扣费共用价卡优先级，并保留显式零价。
func resolveDeepSeekToolUnitPrice(ctx context.Context, channels *ChannelService, group *Group, groupID int64, tool DeepSeekTool) (price float64, scale int, unit string) {
	price, scale, unit = tool.basePrice()
	if scale == 0 {
		return
	}
	var override *float64
	for i := range group.ModelPricing {
		if override = exactDeepSeekToolPrice(&group.ModelPricing[i], tool); override != nil {
			break
		}
	}
	if override == nil && channels != nil {
		card := channels.GetChannelModelPricing(ctx, groupID, tool.Model())
		if channelPricingApplies(card, isDownstreamPricing(ctx)) {
			override = exactDeepSeekToolPrice(card, tool)
		}
	}
	if override != nil {
		price = *override
	}
	return
}

func exactDeepSeekToolPrice(card *ChannelModelPricing, tool DeepSeekTool) *float64 {
	if card == nil || card.BillingMode != BillingModePerRequest || card.PerRequestPrice == nil {
		return nil
	}
	price := *card.PerRequestPrice
	if price < 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return nil
	}
	// 各工具计价单位不同，不能把 deepseek-* 的通配价套在页、字符和时长上。
	for _, model := range card.Models {
		if strings.EqualFold(strings.TrimSpace(model), tool.Model()) {
			return card.PerRequestPrice
		}
	}
	return nil
}
