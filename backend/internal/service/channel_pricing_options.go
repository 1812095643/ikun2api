package service

import (
	"encoding/json"
	"fmt"
	"math"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

type ChannelPricingOptions struct {
	Currency  string            `json:"currency,omitempty"`
	CNYPerUSD float64           `json:"cny_per_usd,omitempty"`
	Video     *ChannelVideoRate `json:"video,omitempty"`
}

type ChannelVideoRate struct {
	Unit      string                 `json:"unit"`
	MaxTokens int                    `json:"max_tokens,omitempty"`
	Tiers     []ChannelVideoRateTier `json:"tiers,omitempty"`
}

type ChannelVideoRateTier struct {
	InputPrice *float64 `json:"input_price,omitempty"`
	ImagePrice *float64 `json:"image_price,omitempty"`
	Resolution string   `json:"resolution,omitempty"`
	Seconds    int      `json:"seconds,omitempty"`
	Reference  *bool    `json:"reference,omitempty"`
	Audio      *bool    `json:"audio,omitempty"`
	Price      float64  `json:"price"`
}

// 留空时应省略整条细分规则，避免 JSON 缺失字段时被 Go 的零值误判为免费。
func (t *ChannelVideoRateTier) UnmarshalJSON(data []byte) error {
	type fields ChannelVideoRateTier
	var input struct {
		fields
		Price *float64 `json:"price"`
	}
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	if input.Price == nil {
		return fmt.Errorf("请填写视频细分单价或移除此档，免费请明确填写 0")
	}
	*t = ChannelVideoRateTier(input.fields)
	t.Price = *input.Price
	return nil
}

func (o *ChannelPricingOptions) clone() *ChannelPricingOptions {
	if o == nil {
		return nil
	}
	copy := *o
	if o.Video != nil {
		video := *o.Video
		video.Tiers = append([]ChannelVideoRateTier(nil), video.Tiers...)
		for i := range video.Tiers {
			if ref := video.Tiers[i].Reference; ref != nil {
				value := *ref
				video.Tiers[i].Reference = &value
			}
			if audio := video.Tiers[i].Audio; audio != nil {
				value := *audio
				video.Tiers[i].Audio = &value
			}
		}
		copy.Video = &video
	}
	return &copy
}

func validateChannelPricingOptions(p ChannelModelPricing) error {
	o := p.Options
	if o == nil {
		return nil
	}
	invalid := func(message string) error { return infraerrors.BadRequest("INVALID_CHANNEL_PRICING_OPTIONS", message) }
	if o.Currency != "" && o.Currency != "USD" && o.Currency != "CNY" {
		return invalid("定价币种须为 USD 或 CNY")
	}
	if o.Currency == "CNY" && (math.IsNaN(o.CNYPerUSD) || math.IsInf(o.CNYPerUSD, 0) || o.CNYPerUSD < 0.001 || o.CNYPerUSD > 10000) {
		return invalid("请填写有效的人民币兑美元汇率")
	}
	if o.Video == nil {
		return nil
	}
	if o.Video.MaxTokens < 0 || o.Video.MaxTokens > 1000000000 {
		return invalid("请检查视频预留 Token 上限")
	}
	if p.BillingMode != BillingModeVideo || (o.Video.Unit != "second" && o.Video.Unit != "request" && o.Video.Unit != "token") || len(o.Video.Tiers) > 48 || p.PerRequestPrice == nil {
		return invalid("请选择视频计费单位，填写默认单价；细分价最多 48 档")
	}
	seen := map[string]bool{}
	for i, tier := range o.Video.Tiers {
		if tier.Resolution != "" {
			size, ok := videoTaskResolution(tier.Resolution)
			if !ok {
				return invalid("视频分辨率须为 480p、720p、768p、1080p、2K 或 4K")
			}
			o.Video.Tiers[i].Resolution = size
		}
		for _, p := range []*float64{tier.InputPrice, tier.ImagePrice} {
			if p != nil && (*p < 0 || *p > 1e6 || math.IsNaN(*p)) {
				return invalid("请检查参考素材单价")
			}
		}
		if math.IsNaN(tier.Price) || math.IsInf(tier.Price, 0) || tier.Price < 0 || tier.Price > 1e6 || tier.Seconds < 0 || tier.Seconds > 86400 {
			return invalid("请检查视频时长和单价")
		}
		audio := "any"
		if tier.Audio != nil {
			audio = fmt.Sprint(*tier.Audio)
		}
		key := fmt.Sprintf("%s/%d/%s", o.Video.Tiers[i].Resolution, tier.Seconds, audio)
		if tier.Reference != nil {
			key += fmt.Sprint(*tier.Reference)
		}
		for _, prior := range o.Video.Tiers[:i] {
			if overlapVideoTiers(prior, o.Video.Tiers[i]) {
				return invalid("同一优先级的视频价格条件重叠")
			}
		}
		if seen[key] {
			return invalid("视频价格有重复的条件")
		}
		seen[key] = true
	}
	return nil
}

// 仅在计费和用户目录的投影中换算，后台保留原币种价格，避免重复换算。
func channelPricingInUSD(p ChannelModelPricing) *ChannelModelPricing {
	if p.Options == nil || p.Options.Currency != "CNY" {
		return &p
	}
	p = p.Clone()
	rate := decimal.NewFromFloat(p.Options.CNYPerUSD)
	if !rate.IsPositive() {
		return &p
	}
	convert := func(price *float64) *float64 {
		if price == nil {
			return nil
		}
		value, _ := decimal.NewFromFloat(*price).DivRound(rate, 20).Float64()
		return &value
	}
	for _, v := range []**float64{&p.InputPrice, &p.OutputPrice, &p.CacheWritePrice, &p.CacheWrite1hPrice, &p.CacheWrite12hPrice, &p.CacheReadPrice, &p.ImageInputPrice, &p.ImageOutputPrice, &p.PerRequestPrice} {
		*v = convert(*v)
	}
	for i := range p.Intervals {
		t := &p.Intervals[i]
		for _, v := range []**float64{&t.InputPrice, &t.OutputPrice, &t.CacheWritePrice, &t.CacheWrite1hPrice, &t.CacheWrite12hPrice, &t.CacheReadPrice, &t.PerRequestPrice} {
			*v = convert(*v)
		}
	}
	if p.Options.Video != nil {
		for i := range p.Options.Video.Tiers {
			t := &p.Options.Video.Tiers[i]
			t.Price = *convert(&t.Price)
			t.InputPrice, t.ImagePrice = convert(t.InputPrice), convert(t.ImagePrice)
		}
	}
	p.Options.Currency = "USD"
	return &p
}

func channelVideoCost(rate *ChannelVideoRate, unitPrice float64, input CostInput) float64 {
	seconds := input.VideoDurationSeconds
	if seconds <= 0 {
		seconds = VideoBillingDefaultDurationSeconds
	}
	size := NormalizeVideoBillingResolutionOrDefault(input.SizeTier)
	score := -1
	for _, tier := range rate.Tiers {
		if tier.Reference != nil && (input.VideoWithReference == nil || *tier.Reference != *input.VideoWithReference) {
			continue
		}
		rank := tierScore(tier)
		if tier.Resolution != "" {
			if tier.Resolution != size {
				continue
			}

		}
		if tier.Seconds > 0 {
			if tier.Seconds != seconds {
				continue
			}

		}
		if tier.Audio != nil {
			if input.VideoWithAudio == nil || *tier.Audio != *input.VideoWithAudio {
				continue
			}

		}
		if rank > score {
			score, unitPrice = rank, tier.Price
		}
	}
	if rate.Unit == "token" {
		return unitPrice * float64(input.Tokens.OutputTokens) / 1e6
	}
	count := max(1, input.RequestCount)
	if rate.Unit == "second" {
		count *= seconds
	}
	return unitPrice * float64(count)
}
