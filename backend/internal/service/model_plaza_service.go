package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// PlazaOfficialPricing 模型广场展示用的官方参考价（USD per token），与计费同源：
// LiteLLM → 内置兜底价卡 → 模型策略。字段为 nil 表示该项缺失（0 视为未配置）。
type PlazaOfficialPricing struct {
	InputPrice         *float64
	OutputPrice        *float64
	CacheWritePrice    *float64 // 5m 缓存写入（= LiteLLM cache_creation）
	CacheWrite1hPrice  *float64 // 1h 缓存写入，仅计费会区分 5m/1h 时给出
	CacheWrite12hPrice *float64 // OpenAI 12h cache-write price
	CacheReadPrice     *float64
	ImageTokenPricing  *PlazaImageTokenPricing
	// Intervals 官方长上下文阶梯（多档时给出），不受分组开关影响。
	Intervals []PricingInterval
}

// PlazaModel 模型广场中单个模型条目：按实收口径合成的展示定价 + 官方参考价。
type PlazaModel struct {
	Name              string
	Platform          string
	Pricing           *ChannelModelPricing
	ImagePriceTiers   []PlazaImagePriceTier
	ImageTokenPricing *PlazaImageTokenPricing
	OfficialPricing   *PlazaOfficialPricing
	// LongContextBasis 多档时的计价基准（整单 / 仅超出部分），单档为空。
	LongContextBasis ContextPricingBasis
	// TimePricing 计费会生效的分时倍率时段；无分时为 nil。
	TimePricing *TimePricingSchedule
	ShortReply  *ShortReplyPricing
	Metadata    *PlazaModelMetadata
}

type PlazaToolPrice struct {
	Tool      DeepSeekTool `json:"tool"`
	Path      string       `json:"path"`
	Unit      string       `json:"unit"`
	UnitPrice float64      `json:"unit_price"`
}

// PlazaGroup 模型广场中以分组为顶层的条目。
//
// 与 AvailableGroupRef 相比多了 Description 与 Models；Models 来自该分组关联渠道的
// 支持模型（普通分组按分组平台隔离，Composite 分组展开关联渠道已配置的
// 具体平台），与「可用渠道」页口径一致。
type PlazaGroup struct {
	AllowMessagesDispatch   bool
	ClaudeCodeOnly          bool
	AllowClaudeDesktop      bool
	AllowImageGeneration    bool
	ID                      int64
	Name                    string
	Description             string
	I18n                    GroupI18n
	Platform                string
	SubscriptionType        string
	PreviousRateMultiplier  *float64
	RateMultiplierChangedAt *time.Time
	CreatedAt               time.Time
	RateMultiplier          float64
	PeakRateEnabled         bool
	PeakStart               string
	PeakEnd                 string
	PeakRateMultiplier      float64
	IsExclusive             bool
	// 图片按次实付倍率：ImageRateIndependent 为 true 时，图片计费模型的实付
	// = 档位价 × ImageRateMultiplier，不乘分组/用户专属倍率（与计费口径一致）。
	ImageRateIndependent bool
	ImageRateMultiplier  float64
	// 视频独立倍率与图片独立倍率分别配置，开启时覆盖分组/用户专属倍率。
	VideoRateIndependent bool
	VideoRateMultiplier  float64
	// LongContextPricingEnabled 分组是否按上下文长度应用阶梯价；关闭时模型展示的是最低档。
	LongContextPricingEnabled bool
	Models                    []PlazaModel
	ToolPrices                []PlazaToolPrice
}

// ModelPlazaService 聚合模型广场数据。
//
// 模型枚举来自渠道配置；token 模型的展示单价与阶梯由 BillingService 的阶梯表
// 查询给出（与扣费走同一条解析链与计费函数），图片/按次模型沿用渠道/分组档位价。
type ModelPlazaService struct {
	db             *sql.DB
	channelRepo    ChannelRepository
	groupRepo      GroupRepository
	pricingService *PricingService
	billingService *BillingService
	resolver       *ModelPricingResolver
}

// NewModelPlazaService 创建模型广场服务。
func NewModelPlazaService(
	db *sql.DB,
	channelRepo ChannelRepository,
	groupRepo GroupRepository,
	pricingService *PricingService,
	billingService *BillingService,
	resolver *ModelPricingResolver,
) *ModelPlazaService {
	return &ModelPlazaService{
		db:             db,
		channelRepo:    channelRepo,
		groupRepo:      groupRepo,
		pricingService: pricingService,
		billingService: billingService,
		resolver:       resolver,
	}
}

// ListGroups 返回模型广场数据：每个活跃分组附带其可用模型与定价。
//
// 模型枚举口径与 ListAvailable 一致（Active 渠道、SupportedModels ∪ 全局定价回落、
// 平台隔离），仅把顶层从渠道换成分组：
//   - 渠道按 lower(name) 排序后遍历，保证同名模型去重结果确定；
//   - 同分组同名模型「先见者胜」，仅当已存条目无定价而新条目有定价时升级替换；
//   - token 模型的单价与阶梯按实收口径合成（见 ResolveContextPricingSchedule），
//     图片计费模型的档位价按实收口径合成（见 plazaImageDisplayPricing）；
//   - 每个模型附带官方参考价（查不到为 nil）；
//   - 只返回有模型或独立工具的分组；分组按 RateMultiplier 升序（同倍率按名称），
//     组内模型按名称排序。
//
// 可见性过滤（专属分组）不在此层做，由 handler 按登录态裁剪。
func (s *ModelPlazaService) ListGroups(ctx context.Context) ([]PlazaGroup, error) {
	return s.listGroups(ctx, nil)
}

func (s *ModelPlazaService) listGroups(ctx context.Context, listModels func(context.Context, *Group) []string) ([]PlazaGroup, error) {
	groups, err := s.collectPlazaGroups(ctx, listModels, true)
	if err != nil || len(groups) == 0 {
		return groups, err
	}
	// 只为已枚举的模型批量读取展示资料。目录本身不授予任何模型或分组访问权。
	names := make(map[string]struct{})
	for _, group := range groups {
		for _, model := range group.Models {
			names[metadataKey(model.Name)] = struct{}{}
		}
	}
	if len(names) == 0 {
		return groups, nil
	}
	overrides, err := s.loadMetadataOverrides(ctx, names)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		for i := range group.Models {
			m := &group.Models[i]
			m.Metadata = overrides[metadataKey(m.Name)].apply(s.plazaModelMetadata(m.Name))
		}
	}
	return groups, nil
}

// 管理目录沿用广场的分组、渠道和白名单规则，但无需逐模型计算价格。
func (s *ModelPlazaService) collectPlazaGroups(ctx context.Context, listModels func(context.Context, *Group) []string, withPricing bool) ([]PlazaGroup, error) {
	channels, err := s.channelRepo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return strings.ToLower(channels[i].Name) < strings.ToLower(channels[j].Name)
	})

	byGroup := make(map[int64]*PlazaGroup, len(groups))
	groupEnt := make(map[int64]*Group, len(groups))
	order := make([]int64, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		byGroup[g.ID] = plazaGroupMetadata(g)
		groupEnt[g.ID] = g
		order = append(order, g.ID)
	}

	type modelKey struct {
		platform string
		name     string
	}
	// modelIdx[groupID][platform+modelName] = index into byGroup[groupID].Models
	modelIdx := make(map[int64]map[modelKey]int, len(groups))
	for i := range channels {
		ch := &channels[i]
		if ch.Status != StatusActive {
			continue
		}
		ch.normalizeBillingModelSource()
		supported := ch.SupportedModels()
		if withPricing {
			filterSupportedDownstreamPricing(ctx, supported)
			fillGlobalPricingFallback(s.pricingService, supported)
		}

		for _, gid := range ch.GroupIDs {
			pg, ok := byGroup[gid]
			if !ok {
				continue
			}
			idx := modelIdx[gid]
			if idx == nil {
				idx = make(map[modelKey]int, len(supported))
				modelIdx[gid] = idx
			}
			for j := range supported {
				m := supported[j]
				if m.Platform == PlatformDeepseek && isDeepSeekToolBillingLabel(m.Name) {
					continue
				}
				if pg.Platform == PlatformComposite {
					if !isConcreteRequestPlatform(m.Platform) {
						continue
					}
				} else if m.Platform != pg.Platform {
					continue
				}
				key := modelKey{platform: m.Platform, name: m.Name}
				if at, seen := idx[key]; seen {
					// 先见者胜；仅当已存条目无定价而新条目有定价时升级。
					if pg.Models[at].Pricing == nil && m.Pricing != nil {
						pg.Models[at].Pricing = m.Pricing
					}
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, PlazaModel{
					Name:     m.Name,
					Platform: m.Platform,
					Pricing:  m.Pricing,
				})
			}
		}
	}

	officialMemo := make(map[string]*PlazaOfficialPricing)
	out := make([]PlazaGroup, 0, len(order))
	for _, gid := range order {
		pg := byGroup[gid]
		g := groupEnt[gid]
		if len(pg.Models) == 0 && listModels != nil && isConcreteRequestPlatform(g.Platform) {
			pg.Models = plazaWorkspaceModels(ctx, g, listModels)
		} else if listModels != nil && g.ModelAllowlistEnabled() {
			// 渠道可由多个分组共用，按各自的客户端模型名过滤。过滤为空时不能重新补入默认目录。
			pg.Models = slices.DeleteFunc(pg.Models, func(model PlazaModel) bool {
				return !g.ModelAllowlist.Allows(model.Name)
			})
		}
		if enabled, explicit := g.VideoPolicy["enabled"].(bool); explicit && !enabled {
			pg.Models = slices.DeleteFunc(pg.Models, func(m PlazaModel) bool { return m.Pricing != nil && m.Pricing.BillingMode == BillingModeVideo })
		}
		if GroupAllowsVideo(g) {
			for _, rate := range videoDecode[VideoPolicy](g.VideoPolicy).Rates {
				if !g.ModelAllowlist.Allows(rate.Model) || rate.Price == nil && len(rate.Tiers) == 0 {
					continue
				}
				if !slices.ContainsFunc(pg.Models, func(m PlazaModel) bool { return strings.EqualFold(m.Name, rate.Model) }) {
					pg.Models = append(pg.Models, PlazaModel{Name: rate.Model, Platform: g.Platform})
				}
			}
		}
		if !withPricing {
			out = append(out, *pg)
			continue
		}
		pg.ToolPrices = s.plazaDeepSeekToolPrices(ctx, g)
		if len(pg.Models) == 0 && len(pg.ToolPrices) == 0 {
			continue
		}
		sort.SliceStable(pg.Models, func(i, j int) bool {
			if pg.Models[i].Name != pg.Models[j].Name {
				return pg.Models[i].Name < pg.Models[j].Name
			}
			return pg.Models[i].Platform < pg.Models[j].Platform
		})
		for j := range pg.Models {
			s.fillDisplayPricing(ctx, &pg.Models[j], g)
			pg.Models[j].OfficialPricing = s.lookupOfficialPricing(ctx, pg.Models[j].Name, officialMemo)
		}
		out = append(out, *pg)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RateMultiplier != out[j].RateMultiplier {
			return out[i].RateMultiplier < out[j].RateMultiplier
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *ModelPlazaService) plazaDeepSeekToolPrices(ctx context.Context, group *Group) []PlazaToolPrice {
	if group.Platform != PlatformDeepseek || group.AccountCount <= 0 {
		return nil
	}
	var channels *ChannelService
	if s.resolver != nil {
		channels = s.resolver.channelService
	}
	prices := make([]PlazaToolPrice, 0, len(deepSeekTools))
	for _, tool := range deepSeekTools {
		price, _, unit := resolveDeepSeekToolUnitPrice(ctx, channels, group, group.ID, tool)
		prices = append(prices, PlazaToolPrice{Tool: tool, Path: tool.Path(), Unit: unit, UnitPrice: price})
	}
	return prices
}

// fillDisplayPricing 把模型的展示定价换成实收口径：
// token 模型取计费阶梯表（单价与档位均由真实计费函数得出），
// 图片/按次模型（或阶梯表不可用时）沿用渠道定价与分组图片档位价。
func (s *ModelPlazaService) fillDisplayPricing(ctx context.Context, m *PlazaModel, g *Group) {
	if GroupAllowsVideo(g) {
		if rate, found := findVideoRate(videoDecode[VideoPolicy](g.VideoPolicy).Rates, m.Name, "group"); found && (rate.Price != nil || len(rate.Tiers) > 0) {
			m.Pricing = &ChannelModelPricing{BillingMode: BillingModeVideo, PerRequestPrice: rate.Price, Options: &ChannelPricingOptions{Video: &ChannelVideoRate{Unit: rate.Unit, Tiers: rate.Tiers}}}
			for idx, tier := range rate.Tiers {
				label := tier.Resolution
				if tier.Seconds > 0 {
					label += fmt.Sprintf(" %ds", tier.Seconds)
				}
				if tier.Audio != nil {
					if *tier.Audio {
						label += " 音频"
					} else {
						label += " 静音"
					}
				}
				if tier.Reference != nil {
					if *tier.Reference {
						label += " 参考视频"
					} else {
						label += " 无参考视频"
					}
				}
				m.Pricing.Intervals = append(m.Pricing.Intervals, PricingInterval{TierLabel: strings.TrimSpace(label), PerRequestPrice: &tier.Price, SortOrder: idx})
			}
			return
		}
	}
	if groupPricing := matchGroupModelPricing(g, m.Name); groupPricing != nil {
		m.Pricing = groupPricing
		// 分组模型级固定价就是实收价，不能再被分组图片兜底档位覆盖。
		// 否则模型广场会显示 image_price_1k/2k/4k，而实际按 model_pricing 扣费。
		if groupPricing.BillingMode == BillingModeImage {
			m.ImagePriceTiers = s.plazaOpenAIImageQualityPrices(ctx, m, g)
		}
		if groupPricing.BillingMode == BillingModeImage || groupPricing.BillingMode == BillingModePerRequest || groupPricing.BillingMode == BillingModeVideo {
			return
		}
	}
	// 图片端点的按张开关优先于 token 价卡，必须先合成生图价格再解析 token 阶梯。
	m.Pricing = s.plazaImageDisplayPricing(ctx, m, g)
	if m.Pricing != nil && m.Pricing.BillingMode == BillingModeImage {
		m.ImagePriceTiers = s.plazaOpenAIImageQualityPrices(ctx, m, g)
		return
	}
	if s.billingService != nil && s.resolver != nil {
		sched, err := s.billingService.ResolveContextPricingSchedule(ctx, s.resolver, ContextPricingScheduleInput{
			Model:    m.Name,
			Group:    g,
			Platform: m.Platform,
		})
		if err == nil && sched != nil && len(sched.Tiers) > 0 {
			m.Pricing = plazaPricingFromSchedule(m.Pricing, sched)
			if m.Platform == PlatformOpenAI && isOpenAIImageGenerationModel(m.Name) {
				resolved := s.resolver.Resolve(WithResolvedTargetPlatform(ctx, m.Platform), PricingInput{
					Model: m.Name, Group: g, GroupID: &g.ID,
				})
				m.ImageTokenPricing = plazaImageTokenPricing(resolved.BasePricing)
			}
			if len(sched.Tiers) > 1 {
				m.LongContextBasis = sched.Basis
			}
			m.TimePricing = sched.TimePricing
			m.ShortReply = sched.ShortReply
			return
		}
	}
	m.Pricing = s.plazaVideoDisplayPricing(ctx, m.Pricing, g, m.Name)
}

// plazaPricingFromSchedule 把阶梯表压成展示用的 ChannelModelPricing：
// 平价取首档单价，多档时 Intervals 逐档给出绝对单价；图片/按次字段沿用原始定价。
func plazaPricingFromSchedule(raw *ChannelModelPricing, sched *ContextPricingSchedule) *ChannelModelPricing {
	out := &ChannelModelPricing{BillingMode: BillingModeToken}
	if raw != nil {
		out.ImageInputPrice = raw.ImageInputPrice
		out.ImageOutputPrice = raw.ImageOutputPrice
		out.PerRequestPrice = raw.PerRequestPrice
		out.ReasoningEffortMultipliers = reasoningEffortMultipliersFromPricing(raw)
	}
	first := sched.Tiers[0]
	out.InputPrice = first.Input
	out.OutputPrice = first.Output
	out.CacheWritePrice = first.CacheWrite
	out.CacheWrite1hPrice = first.CacheWrite1h
	out.CacheWrite12hPrice = first.CacheWrite12h
	out.CacheReadPrice = first.CacheRead
	if len(sched.Tiers) > 1 {
		out.Intervals = plazaIntervalsFromTiers(sched.Tiers)
	}
	return out
}

func plazaIntervalsFromTiers(tiers []ContextPricingTier) []PricingInterval {
	intervals := make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		intervals = append(intervals, PricingInterval{
			MinTokens:          t.MinTokens,
			MaxTokens:          t.MaxTokens,
			TierLabel:          t.Label,
			InputPrice:         t.Input,
			OutputPrice:        t.Output,
			CacheWritePrice:    t.CacheWrite,
			CacheWrite1hPrice:  t.CacheWrite1h,
			CacheWrite12hPrice: t.CacheWrite12h,
			CacheReadPrice:     t.CacheRead,
			SortOrder:          i,
		})
	}
	return intervals
}

// plazaImageDisplayPricing 与图片端点使用同一计费函数生成各分辨率的单张基价。
// 分组模型级固定价已在调用前处理；其余按分组图片价、渠道按张价、默认图片价依次回落。
// 只识别生图模型，避免按张开关把普通聊天或图片理解模型也改成按张展示。
func (s *ModelPlazaService) plazaImageDisplayPricing(ctx context.Context, m *PlazaModel, g *Group) *ChannelModelPricing {
	p := m.Pricing
	if g == nil {
		return p
	}
	isImageModel := s.isPlazaImageModel(m)
	forcePerImage := g.ImageCountBilling && isImageModel
	if !forcePerImage && isImageModel && s.resolver != nil {
		resolved := s.resolver.Resolve(WithResolvedTargetPlatform(ctx, m.Platform), PricingInput{Model: m.Name, Group: g, GroupID: &g.ID})
		// 未配置分组/渠道 token 价时，图片端点本来就按张结算，不能套用目录的 token 价。
		forcePerImage = resolved.Source != PricingSourceGroup && resolved.Source != PricingSourceChannel
	}
	if !forcePerImage && (p == nil || p.BillingMode != BillingModeImage) {
		return p
	}
	if !forcePerImage && s.billingService == nil && g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil && g.ImagePrice8K == nil {
		return p
	}
	var resolved *ResolvedPricing
	if p != nil && (p.BillingMode == BillingModeImage || p.BillingMode == BillingModePerRequest) && s.resolver != nil {
		resolved = s.resolver.resolveConfiguredPricing(p, m.Name, PricingSourceChannel)
	}
	out := &ChannelModelPricing{BillingMode: BillingModeImage}
	if p != nil {
		out.ReasoningEffortMultipliers = reasoningEffortMultipliersFromPricing(p)
	}
	groupConfig := imagePriceConfigFromAPIKey(&APIKey{Group: g})
	for i, tier := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K, ImageBillingSize8K} {
		if tier == ImageBillingSize8K && g.ImagePrice8K == nil {
			// 8K 仅展示显式定价，不能把普通按次兜底价当成新的分辨率档。
			explicit := false
			if p != nil {
				for _, interval := range p.Intervals {
					if interval.TierLabel == tier && interval.PerRequestPrice != nil {
						explicit = true
						break
					}
				}
			}
			if !explicit {
				continue
			}
		}
		price := g.GetImagePrice(tier)
		if price == nil && resolved != nil && s.billingService != nil {
			cost, err := s.billingService.CalculateCostUnified(CostInput{
				Ctx: ctx, Model: m.Name, Group: g, GroupID: &g.ID,
				RequestCount: 1, SizeTier: tier, RateMultiplier: 1,
				Resolver: s.resolver, Resolved: resolved,
			})
			if err == nil && cost != nil {
				price = &cost.TotalCost
			}
		}
		if price == nil && s.billingService == nil && p != nil && p.BillingMode == BillingModeImage {
			price = p.PerRequestPrice
			for _, interval := range p.Intervals {
				if interval.TierLabel == tier && interval.PerRequestPrice != nil {
					price = interval.PerRequestPrice
					break
				}
			}
		}
		if price == nil && s.billingService != nil {
			price = &s.billingService.CalculateImageCost(m.Name, tier, 1, groupConfig, 1).TotalCost
		}
		if price != nil {
			out.Intervals = append(out.Intervals, PricingInterval{TierLabel: tier, PerRequestPrice: price, SortOrder: i})
		}
	}
	if len(out.Intervals) == 0 {
		return p
	}
	return out
}

func (s *ModelPlazaService) isPlazaImageModel(m *PlazaModel) bool {
	name := strings.ToLower(strings.TrimSpace(m.Name))
	if at := strings.LastIndex(name, "/"); at >= 0 {
		name = name[at+1:]
	}
	if isOpenAIImageGenerationModel(name) || isGeminiImageOutputModel(name) || isImageGenerationModel(name) {
		return true
	}
	if s.pricingService != nil {
		pricing := s.pricingService.GetModelPricing(m.Name)
		return pricing != nil && pricing.Mode == "image_generation"
	}
	return false
}

// plazaVideoDisplayPricing mirrors per-resolution video billing without charging:
// group video prices override channel tiers; uncovered resolutions use the same
// per-unit calculation as real billing. Group model cards returned above win first.
func (s *ModelPlazaService) plazaVideoDisplayPricing(ctx context.Context, p *ChannelModelPricing, g *Group, model string) *ChannelModelPricing {
	if p == nil || p.BillingMode != BillingModeVideo || g == nil || s.billingService == nil || s.resolver == nil {
		return p
	}
	resolutions := []string{VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P}
	hasOverride := false
	for _, resolution := range resolutions {
		if g.GetVideoPriceForModel(model, resolution) != nil {
			hasOverride = true
			break
		}
	}
	if !hasOverride {
		return p
	}

	out := p.Clone()
	out.PerRequestPrice = nil
	out.Intervals = make([]PricingInterval, 0, len(resolutions))
	resolved := s.resolver.resolveConfiguredPricing(p, model, PricingSourceChannel)
	for i, resolution := range resolutions {
		var price float64
		if groupPrice := g.GetVideoPriceForModel(model, resolution); groupPrice != nil {
			price = *groupPrice
		} else {
			cost, err := s.billingService.CalculateCostUnified(CostInput{
				Ctx: ctx, Model: model, Group: g, UsageUnits: 1, SizeTier: resolution,
				RateMultiplier: 1, Resolver: s.resolver, Resolved: resolved,
			})
			if err != nil || cost == nil {
				return p
			}
			price = cost.TotalCost
		}
		out.Intervals = append(out.Intervals, PricingInterval{
			TierLabel: resolution, PerRequestPrice: &price, SortOrder: i,
		})
	}
	return &out
}

// lookupOfficialPricing 查询模型的官方参考价（LiteLLM → 已识别型号的内置价 → 模型策略），
// 带 memo 避免同名模型重复解析。官方阶梯按无分组、无渠道的口径查阶梯表。
// billingService 为 nil（测试场景）或查不到时返回 nil。
func (s *ModelPlazaService) lookupOfficialPricing(ctx context.Context, modelName string, memo map[string]*PlazaOfficialPricing) *PlazaOfficialPricing {
	if s.billingService == nil {
		return nil
	}
	if cached, ok := memo[modelName]; ok {
		return cached
	}
	// 原价必须排除站点手动价，包括图片与阶梯。文件目录整表替换，可只读复用同一快照。
	billing, resolver := s.billingService, s.resolver
	if p := billing.pricingService; p != nil {
		p.mu.RLock()
		if len(p.sitePrices) > 0 {
			catalog := &PricingService{cfg: p.cfg, pricingData: p.pricingData}
			billing = &BillingService{cfg: billing.cfg, pricingService: catalog, fallbackPrices: billing.fallbackPrices}
			if resolver != nil {
				resolver = NewModelPricingResolver(nil, billing)
			}
		}
		p.mu.RUnlock()
	}
	// 计费可按系列回退以兼容未知型号，但这种猜测不能标成模型原价。
	// 明确识别不到的型号留空，让模型卡片沿用渠道价；不改变实际计费。
	identifiedModel := normalizeModelNameForPricing(strings.ToLower(strings.TrimSpace(modelName)))
	if !billing.HasIdentifiedTokenPricing(identifiedModel) {
		memo[modelName] = nil
		return nil
	}
	var result *PlazaOfficialPricing
	if mp, err := billing.GetModelPricing(modelName); err == nil && mp != nil {
		result = &PlazaOfficialPricing{
			InputPrice:      nonZeroPtr(mp.InputPricePerToken),
			OutputPrice:     nonZeroPtr(mp.OutputPricePerToken),
			CacheWritePrice: nonZeroPtr(mp.CacheCreationPricePerToken),
			CacheReadPrice:  nonZeroPtr(mp.CacheReadPricePerToken),
		}
		if isOpenAIImageGenerationModel(modelName) {
			result.ImageTokenPricing = plazaImageTokenPricing(mp)
		}
		// 计费只在支持 5m/1h 分档时使用 1h 价，其余情况 1h 价对用户无意义。
		if mp.SupportsCacheBreakdown {
			result.CacheWrite1hPrice = nonZeroPtr(mp.CacheCreation1hPrice)
		}
		result.CacheWrite12hPrice = mp.CacheCreation12hPricePerToken
		if resolver != nil {
			sched, schedErr := billing.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: modelName})
			if schedErr == nil && sched != nil && len(sched.Tiers) > 1 {
				result.Intervals = plazaIntervalsFromTiers(sched.Tiers)
			}
		}
		if result.InputPrice == nil && result.OutputPrice == nil && result.CacheWritePrice == nil &&
			result.CacheWrite1hPrice == nil && result.CacheWrite12hPrice == nil && result.CacheReadPrice == nil &&
			result.ImageTokenPricing == nil && len(result.Intervals) == 0 {
			result = nil
		}
	}
	memo[modelName] = result
	return result
}
