package service

import (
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
	Unit  string                 `json:"unit"`
	Tiers []ChannelVideoRateTier `json:"tiers,omitempty"`
}

type ChannelVideoRateTier struct {
	Resolution string  `json:"resolution,omitempty"`
	Seconds    int     `json:"seconds,omitempty"`
	Audio      *bool   `json:"audio,omitempty"`
	Price      float64 `json:"price"`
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
	if p.BillingMode != BillingModeVideo || (o.Video.Unit != "second" && o.Video.Unit != "request") || len(o.Video.Tiers) > 48 || p.PerRequestPrice == nil {
		return invalid("请选择视频计费单位，填写默认单价；细分价最多 48 档")
	}
	seen := map[string]bool{}
	for i, tier := range o.Video.Tiers {
		if tier.Resolution != "" {
			size, ok := LookupVideoBillingResolution(tier.Resolution)
			if !ok {
				return invalid("视频分辨率须为 480p、720p 或 1080p")
			}
			o.Video.Tiers[i].Resolution = size
		}
		if math.IsNaN(tier.Price) || math.IsInf(tier.Price, 0) || tier.Price < 0 || tier.Price > 1e6 || tier.Seconds < 0 || tier.Seconds > VideoBillingMaxDurationSeconds {
			return invalid("请检查视频时长和单价")
		}
		audio := "any"
		if tier.Audio != nil {
			audio = fmt.Sprint(*tier.Audio)
		}
		key := fmt.Sprintf("%s/%d/%s", o.Video.Tiers[i].Resolution, tier.Seconds, audio)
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
		}
	}
	p.Options.Currency = "USD"
	return &p
}

func channelVideoCost(rate *ChannelVideoRate, unitPrice float64, input CostInput) float64 {
	seconds := NormalizeVideoBillingDurationSecondsOrDefault(input.VideoDurationSeconds)
	size := NormalizeVideoBillingResolutionOrDefault(input.SizeTier)
	score := -1
	for _, tier := range rate.Tiers {
		rank := 0
		if tier.Resolution != "" {
			if tier.Resolution != size {
				continue
			}
			rank += 4
		}
		if tier.Seconds > 0 {
			if tier.Seconds != seconds {
				continue
			}
			rank += 2
		}
		if tier.Audio != nil {
			if input.VideoWithAudio == nil || *tier.Audio != *input.VideoWithAudio {
				continue
			}
			rank++
		}
		if rank > score {
			score, unitPrice = rank, tier.Price
		}
	}
	count := max(1, input.RequestCount)
	if rate.Unit == "second" {
		count *= seconds
	}
	return unitPrice * float64(count)
}
