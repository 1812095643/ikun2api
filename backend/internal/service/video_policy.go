package service

import (
	"context"
	"encoding/json"
	"fmt"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/shopspring/decimal"
	"math"
	"slices"
	"strings"
)

type VideoRate struct {
	Model     string                 `json:"model"`
	Unit      string                 `json:"unit"`
	Price     *float64               `json:"price,omitempty"`
	Tiers     []ChannelVideoRateTier `json:"tiers,omitempty"`
	MaxTokens int                    `json:"max_tokens,omitempty"`
	Source    string                 `json:"source,omitempty"`
}
type VideoPolicy struct {
	Enabled *bool       `json:"enabled,omitempty"`
	Rates   []VideoRate `json:"rates,omitempty"`
}
type VideoConnection struct {
	Provider    string `json:"provider"`
	Protocol    string `json:"protocol"`
	Only        bool   `json:"only"`
	MaxPending  int    `json:"max_pending"`
	MaxSeconds  int    `json:"max_seconds"`
	PollRPS     int    `json:"poll_rps"`
	CreatePath  string `json:"create_path"`
	StatusPath  string `json:"status_path"`
	LinkPath    string `json:"link_path"`
	ContentPath string `json:"content_path"`
	Hosts       string `json:"hosts"`
	Delivery    string `json:"delivery"`
}

func videoDecode[T any](src any) (out T) {
	b, _ := json.Marshal(src)
	_ = json.Unmarshal(b, &out)
	return
}
func (a *Account) VideoOnly() bool {
	if a == nil {
		return false
	}
	v, _ := a.Extra["video"].(map[string]any)
	return v["only"] == true
}
func (a *Account) VideoConnection() VideoConnection {
	v := videoDecode[VideoConnection](a.Extra["video"])
	switch v.Provider {
	case "grok":
		v.Protocol = "xai"
	case "seedance":
		v.Protocol = "ark"
		v.Delivery = "direct"
	case PlatformMiniMax:
		v.Protocol = PlatformMiniMax
		v.Delivery = "direct"
	case "muse":
		v.Protocol = "meta"
	case "custom":
		if v.Protocol == "" {
			v.Protocol = "videos"
		}
	}
	if v.MaxPending <= 0 {
		v.MaxPending = max(1, a.Concurrency)
	}
	if v.PollRPS <= 0 {
		v.PollRPS = 20
	}
	if v.MaxSeconds <= 0 {
		v.MaxSeconds = 60
	}
	return v
}
func GroupAllowsVideo(g *Group) bool {
	if g == nil {
		return false
	}
	if b, ok := g.VideoPolicy["enabled"].(bool); ok {
		return b
	}
	return GroupAllowsImageGeneration(g)
}
func validateVideoPolicy(raw map[string]any) error {
	if raw == nil {
		return nil
	}
	var p VideoPolicy
	b, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(b, &p) != nil {
		return infraerrors.BadRequest("VIDEO_POLICY", "请检查视频定价格式")
	}
	return validateVideoRates(p.Rates)
}
func validateVideoRates(rates []VideoRate) error {
	seen := map[string]bool{}
	for _, r := range rates {
		k := strings.ToLower(strings.TrimSpace(r.Model))
		if k == "" || seen[k] || r.MaxTokens < 0 || r.MaxTokens > 1000000000 || r.Price != nil && (*r.Price < 0 || *r.Price > 1e6 || math.IsNaN(*r.Price)) {
			return infraerrors.BadRequest("VIDEO_RATE", "请检查视频模型、单价和用量上限，每个模型只填一次")
		}
		seen[k] = true
		p := 0.
		if err := validateChannelPricingOptions(ChannelModelPricing{BillingMode: BillingModeVideo, PerRequestPrice: &p, Options: &ChannelPricingOptions{Video: &ChannelVideoRate{Unit: r.Unit, Tiers: r.Tiers}}}); err != nil {
			return err
		}
	}
	return nil
}
func validateAccountVideo(extra map[string]any) error {
	if extra == nil {
		return nil
	}
	if raw, ok := extra["video_costs"]; ok {
		if err := validateVideoPolicy(map[string]any{"rates": raw}); err != nil {
			return err
		}
	}
	if data := extra["video"]; data != nil {
		c := (&Account{Extra: extra}).VideoConnection()
		if c.Provider == "" && !c.Only {
			return nil
		}
		switch c.Provider {
		case "muse", "grok", "seedance", PlatformMiniMax:
			if c.CreatePath+c.StatusPath+c.LinkPath+c.ContentPath != "" {
				return infraerrors.BadRequest("VIDEO_CONNECTION", "仅通用视频支持自定义路径")
			}
		case "custom":
			if c.Protocol == "meta" || c.Protocol == PlatformMiniMax {
				return infraerrors.BadRequest("VIDEO_CONNECTION", "请选择通用协议模板")
			}
		default:
			return infraerrors.BadRequest("VIDEO_CONNECTION", "请选择视频平台")
		}
		if c.MaxPending > 100000 || c.PollRPS > 10000 || c.MaxSeconds > 86400 || !validVideoPaths(c) {
			return infraerrors.BadRequest("VIDEO_CONNECTION", "请检查视频协议、同站相对路径和任务上限")
		}
	}
	return nil
}
func tierScore(t ChannelVideoRateTier) int {
	n := 0
	if t.Resolution != "" {
		n++
	}
	if t.Audio != nil {
		n++
	}
	if t.Reference != nil {
		n++
	}
	if t.Seconds > 0 {
		n++
	}
	return n
}
func overlapVideoTiers(a, b ChannelVideoRateTier) bool {
	return tierScore(a) == tierScore(b) && (a.Resolution == "" || b.Resolution == "" || a.Resolution == b.Resolution) && (a.Seconds == 0 || b.Seconds == 0 || a.Seconds == b.Seconds) && (a.Audio == nil || b.Audio == nil || *a.Audio == *b.Audio) && (a.Reference == nil || b.Reference == nil || *a.Reference == *b.Reference)
}

type VideoFacts struct {
	Seconds, Tokens                                   int
	InputSeconds, InputImages, FreeImages             int
	InputAudioSeconds, PromptTokens, CompletionTokens int
	Resolution                                        string
	Audio, Reference, Auto                            bool
}

func (r VideoRate) amount(f VideoFacts, reserve bool) (float64, bool) {
	if reserve && f.Auto {
		// 只需比较各个指定时长及其余时长中的最大值。清晰度档可独立生效，不要求再填默认价。
		f.Auto = false
		seconds := f.Seconds
		var highest float64
		for _, tier := range r.Tiers {
			if tier.Seconds <= 0 || tier.Seconds > seconds {
				continue
			}
			f.Seconds = tier.Seconds
			value, ok := r.amount(f, true)
			if !ok {
				return 0, false
			}
			highest = math.Max(highest, value)
		}
		for f.Seconds = seconds; f.Seconds > 0; f.Seconds-- {
			if slices.ContainsFunc(r.Tiers, func(t ChannelVideoRateTier) bool { return t.Seconds == f.Seconds }) {
				continue
			}
			value, ok := r.amount(f, true)
			return math.Max(highest, value), ok
		}
		return highest, seconds > 0
	}
	price := r.Price
	var inputPrice, imagePrice *float64
	score := -1
	for _, t := range r.Tiers {
		if t.Resolution != "" && f.Resolution != t.Resolution || t.Audio != nil && *t.Audio != f.Audio || t.Reference != nil && *t.Reference != f.Reference {
			continue
		}
		if t.Seconds != 0 && t.Seconds != f.Seconds {
			continue
		}
		if n := tierScore(t); n > score {
			score = n
			price = &t.Price
			inputPrice, imagePrice = t.InputPrice, t.ImagePrice
		}
	}
	if price == nil {
		return 0, false
	}
	q := decimal.NewFromFloat(*price)
	switch r.Unit {
	case "second":
		if f.Seconds <= 0 {
			return 0, false
		}
		q = q.Mul(decimal.NewFromInt(int64(f.Seconds)))
		if f.FreeImages > 0 {
			// H3 的参考视频与成片分开计时，第三方视频仍只按原有规则计费。
			if f.Reference {
				seconds := f.InputSeconds
				if reserve {
					seconds = 15
				}
				if seconds <= 0 || seconds > 15 {
					return 0, false
				}
				if inputPrice == nil {
					inputPrice = price
				}
				q = q.Add(decimal.NewFromFloat(*inputPrice).Mul(decimal.NewFromInt(int64(seconds))))
			}
			if extra := f.InputImages - f.FreeImages; extra > 0 {
				if imagePrice == nil {
					return 0, false
				}
				q = q.Add(decimal.NewFromFloat(*imagePrice).Mul(decimal.NewFromInt(int64(extra))))
			}
		}
	case "token":
		if reserve {
			f.Tokens = r.MaxTokens
		}
		if f.Tokens <= 0 {
			return 0, false
		}
		q = q.Mul(decimal.NewFromInt(int64(f.Tokens))).Shift(-6)
	case "request":
	default:
		return 0, false
	}
	return q.Round(8).InexactFloat64(), true
}
func findVideoRate(rs []VideoRate, model, source string) (VideoRate, bool) {
	for _, r := range rs {
		if strings.EqualFold(strings.TrimSpace(r.Model), model) {
			for i, tier := range r.Tiers {
				if size, ok := videoTaskResolution(tier.Resolution); ok {
					r.Tiers[i].Resolution = size
				}
			}
			r.Source = source
			return r, true
		}
	}
	return VideoRate{}, false
}
func (s *OpenAIGatewayService) videoSale(ctx context.Context, g *Group, model string, f VideoFacts) (VideoRate, error) {
	p := videoDecode[VideoPolicy](g.VideoPolicy)
	r, _ := findVideoRate(p.Rates, model, "group")
	if r.Unit == "token" && (r.Price != nil || len(r.Tiers) > 0) && r.MaxTokens <= 0 {
		return VideoRate{}, fmt.Errorf("%s 请配置预留 Token 上限", model)
	}
	if _, ok := r.amount(f, true); ok {
		return r, nil
	}
	if price := g.GetVideoPriceForModel(model, f.Resolution); price != nil && (g.Platform == PlatformGrok || strings.HasPrefix(model, "grok-imagine-video")) {
		return VideoRate{Unit: "second", Price: price, Source: "group"}, nil
	}
	if s.channelService != nil {
		if ch := s.channelService.GetChannelModelPricing(ctx, g.ID, model); ch != nil && ch.BillingMode == BillingModeVideo && ch.PerRequestPrice != nil {
			ch = channelPricingInUSD(*ch)
			rate := VideoRate{Unit: "second", Price: ch.PerRequestPrice, Source: "channel", MaxTokens: r.MaxTokens}
			if ch.Options != nil && ch.Options.Video != nil {
				rate.Unit = ch.Options.Video.Unit
				rate.Tiers = ch.Options.Video.Tiers
				if rate.MaxTokens == 0 {
					rate.MaxTokens = ch.Options.Video.MaxTokens
				}
			}
			if _, ok := rate.amount(f, true); ok {
				return rate, nil
			}
		}
	}
	if price, ok := getDefaultGrokImagineVideoPrice(model, f.Resolution); ok {
		return VideoRate{Unit: "second", Price: &price, Source: "default"}, nil
	}
	if f.FreeImages > 0 && f.InputImages > f.FreeImages {
		return VideoRate{}, fmt.Errorf("%s %s 请配置成片和超额图片单价，免费请填 0", model, f.Resolution)
	}
	return VideoRate{}, fmt.Errorf("%s %s 缺少视频售价或最大计费 Token", model, f.Resolution)
}
