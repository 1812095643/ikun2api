//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChannelPricingOptions_CNYAndVideoTiers(t *testing.T) {
	base := 0.72
	audio := true
	tier := ChannelVideoRateTier{Resolution: "1080p", Seconds: 8, Audio: &audio, Price: 1.44}
	raw := ChannelModelPricing{BillingMode: BillingModeVideo, PerRequestPrice: &base, Options: &ChannelPricingOptions{Currency: "CNY", CNYPerUSD: 7.2, Video: &ChannelVideoRate{Unit: "second", Tiers: []ChannelVideoRateTier{tier}}}}
	require.NoError(t, validateChannelPricingOptions(raw))
	usd := channelPricingInUSD(raw)
	require.Equal(t, "CNY", raw.Options.Currency)
	require.InDelta(t, 0.1, *usd.PerRequestPrice, 1e-12)
	require.InDelta(t, 1.6, channelVideoCost(usd.Options.Video, *usd.PerRequestPrice, CostInput{RequestCount: 1, SizeTier: "1080p", VideoDurationSeconds: 8, VideoWithAudio: &audio}), 1e-12)
	require.InDelta(t, 0.8, channelVideoCost(usd.Options.Video, *usd.PerRequestPrice, CostInput{RequestCount: 1, SizeTier: "1080p", VideoDurationSeconds: 8}), 1e-12)
	usd.Options.Video.Unit = "request"
	require.InDelta(t, 0.4, channelVideoCost(usd.Options.Video, *usd.PerRequestPrice, CostInput{RequestCount: 2, SizeTier: "1080p", VideoDurationSeconds: 8, VideoWithAudio: &audio}), 1e-12)
	require.Equal(t, "second", raw.Options.Video.Unit)
	raw.Options.Video.Tiers = append(raw.Options.Video.Tiers, tier)
	require.Error(t, validateChannelPricingOptions(raw))
}
