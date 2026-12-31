package handler

import (
	"context"
	"log/slog"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"

	"github.com/gin-gonic/gin"
)

// ModelPlazaHandler 处理「模型广场」查询。
//
// 广场路由挂 OptionalJWT 中间件：匿名可访问（除非 require_auth 开启），带 token 则
// 识别用户。可见性规则（橱窗语义，与「可用渠道」的可绑定语义不同）：
//   - 匿名：仅非专属分组（订阅型照常展示）；
//   - 登录：非专属分组 + user_allowed_groups 明确授权的专属分组；旧分组订阅不再授予可见性；
//     若该用户开启了公开分组限制，则公开分组同样需要落在授权集合内。
type ModelPlazaHandler struct {
	plazaService   *service.ModelPlazaService
	apiKeyService  *service.APIKeyService
	settingService *service.SettingService
	gatewayService *service.GatewayService
}

// NewModelPlazaHandler 创建模型广场 handler。
func NewModelPlazaHandler(
	plazaService *service.ModelPlazaService,
	apiKeyService *service.APIKeyService,
	settingService *service.SettingService,
	gatewayService *service.GatewayService,
) *ModelPlazaHandler {
	return &ModelPlazaHandler{
		plazaService:   plazaService,
		apiKeyService:  apiKeyService,
		settingService: settingService,
		gatewayService: gatewayService,
	}
}

// modelPlazaOfficialPricing 官方参考价（USD per token，与计费目录同源）。
type modelPlazaOfficialPricing struct {
	InputPrice         *float64                        `json:"input_price"`
	OutputPrice        *float64                        `json:"output_price"`
	CacheWritePrice    *float64                        `json:"cache_write_price"`
	CacheWrite1hPrice  *float64                        `json:"cache_write_1h_price,omitempty"`
	CacheWrite12hPrice *float64                        `json:"cache_write_12h_price,omitempty"`
	CacheReadPrice     *float64                        `json:"cache_read_price"`
	ImageTokenPricing  *service.PlazaImageTokenPricing `json:"image_token_pricing,omitempty"`
	// Intervals 官方长上下文阶梯，仅多档模型给出。
	Intervals []userPricingIntervalDTO `json:"intervals,omitempty"`
}

// modelPlazaTimePricingPeriod 分时倍率时段（配置时区当天 [start, end)）。
type modelPlazaTimePricingPeriod struct {
	StartTime  string  `json:"start_time"`
	EndTime    string  `json:"end_time"`
	Multiplier float64 `json:"multiplier"`
}

// modelPlazaTimePricing 计费会生效的分时倍率（仅倍率 ≠ 1 的时段）。
// WeekdaysOnly 为 true 时时段仅周一至周五生效，周末整天按标准价计费。
type modelPlazaTimePricing struct {
	ExcludeChinaHolidays bool                          `json:"exclude_china_holidays,omitempty"`
	Timezone             string                        `json:"timezone"`
	WeekdaysOnly         bool                          `json:"weekdays_only,omitempty"`
	Periods              []modelPlazaTimePricingPeriod `json:"periods"`
}

// modelPlazaModel 广场模型条目：展示基价（白名单形态）+ 官方参考价。
type modelPlazaModel struct {
	Name              string                          `json:"name"`
	Platform          string                          `json:"platform"`
	Pricing           *userSupportedModelPricing      `json:"pricing"`
	VideoTiers        []service.ChannelVideoRateTier  `json:"video_tiers,omitempty"`
	VideoUnit         string                          `json:"video_unit,omitempty"`
	ImagePriceTiers   []service.PlazaImagePriceTier   `json:"image_price_tiers,omitempty"`
	ImageTokenPricing *service.PlazaImageTokenPricing `json:"image_token_pricing,omitempty"`
	OfficialPricing   *modelPlazaOfficialPricing      `json:"official_pricing"`
	// LongContextBasis 多档时的计价基准："whole_request"（整单按档）| "marginal"（仅超出部分）。
	LongContextBasis string `json:"long_context_basis,omitempty"`
	// TimePricing 分时倍率时段，落在时段内的请求整单乘倍率；无分时省略。
	TimePricing *modelPlazaTimePricing      `json:"time_pricing,omitempty"`
	ShortReply  *service.ShortReplyPricing  `json:"short_context_reply,omitempty"`
	Metadata    *service.PlazaModelMetadata `json:"metadata,omitempty"`
}

// modelPlazaGroup 广场分组条目（白名单字段）。
type modelPlazaGroup struct {
	AllowMessagesDispatch   bool       `json:"allow_messages_dispatch"`
	ClaudeCodeOnly          bool       `json:"claude_code_only"`
	AllowClaudeDesktop      bool       `json:"allow_claude_desktop"`
	AllowImageGeneration    bool       `json:"allow_image_generation"`
	ID                      int64      `json:"id"`
	Name                    string     `json:"name"`
	Description             string     `json:"description"`
	Platform                string     `json:"platform"`
	SubscriptionType        string     `json:"subscription_type"`
	RateMultiplier          float64    `json:"rate_multiplier"`
	PreviousRateMultiplier  *float64   `json:"previous_rate_multiplier,omitempty"`
	RateMultiplierChangedAt *time.Time `json:"rate_multiplier_changed_at,omitempty"`
	CreatedAt               time.Time  `json:"created_at"`
	UserRateMultiplier      *float64   `json:"user_rate_multiplier,omitempty"`
	PeakRateEnabled         bool       `json:"peak_rate_enabled"`
	PeakStart               string     `json:"peak_start"`
	PeakEnd                 string     `json:"peak_end"`
	PeakRateMultiplier      float64    `json:"peak_rate_multiplier"`
	IsExclusive             bool       `json:"is_exclusive"`
	// 生图独立倍率：为 true 时图片计费模型的实付倍率取 ImageRateMultiplier，
	// 不取分组/用户专属倍率。
	ImageRateIndependent bool    `json:"image_rate_independent"`
	ImageRateMultiplier  float64 `json:"image_rate_multiplier"`
	VideoRateIndependent bool    `json:"video_rate_independent"`
	VideoRateMultiplier  float64 `json:"video_rate_multiplier"`
	// 分组是否启用长上下文阶梯计费；关闭时模型实付列只展示最低档/基础价。
	LongContextPricingEnabled bool                     `json:"long_context_pricing_enabled"`
	Models                    []modelPlazaModel        `json:"models"`
	ToolPrices                []service.PlazaToolPrice `json:"tool_prices,omitempty"`
}

// modelPlazaResponse 广场页响应。
type modelPlazaResponse struct {
	Description   string            `json:"description"`
	CreditsPerCNY float64           `json:"credits_per_cny"`
	Groups        []modelPlazaGroup `json:"groups"`
}

// Get 返回模型广场数据。
// GET /api/v1/model-plaza
func (h *ModelPlazaHandler) Get(c *gin.Context) {
	h.get(c, false)
}

// GetWorkspace 复用分组可见性和计价，仅向已登录用户提供原生模型广场。
func (h *ModelPlazaHandler) GetWorkspace(c *gin.Context) {
	if subject, ok := middleware.GetAuthSubjectFromContext(c); !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Authentication required")
		return
	}
	h.get(c, true)
}

func (h *ModelPlazaHandler) get(c *gin.Context, workspace bool) {
	if h.settingService == nil {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}
	rt := h.settingService.GetModelPlazaRuntime(c.Request.Context())
	if !workspace && !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}

	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return
	}

	pricingCtx := c.Request.Context()
	if authed {
		var pricingErr error
		pricingCtx, pricingErr = h.apiKeyService.UserPricingContext(pricingCtx, subject.UserID)
		if pricingErr != nil {
			response.ErrorFrom(c, pricingErr)
			return
		}
		c.Header("Cache-Control", "private, no-store")
	}
	var groups []service.PlazaGroup
	var err error
	if workspace {
		groups, err = h.plazaService.ListWorkspaceGroups(pricingCtx, h.workspaceModelIDs)
	} else {
		groups, err = h.plazaService.ListGroups(pricingCtx)
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// allowedGroups == nil 表示匿名；登录用户恒为非 nil（可能为空集合）。
	var allowedGroups map[int64]struct{}
	var restrictPublicGroups bool
	var userRates map[int64]float64
	if authed {
		allowedGroups, restrictPublicGroups, err = h.apiKeyService.GetUserGroupVisibility(c.Request.Context(), subject.UserID)
		if err != nil {
			// 可见性数据拿不到时不能静默降级成匿名视图（会错漏专属分组），直接报错。
			response.ErrorFrom(c, err)
			return
		}
		userRates, err = h.apiKeyService.GetUserGroupRates(c.Request.Context(), subject.UserID)
		if err != nil {
			// 专属倍率仅是展示增强，失败降级为分组默认倍率。
			slog.Warn("model_plaza_user_rates_failed", "error", err, "user_id", subject.UserID)
			userRates = nil
		}
	}

	visible := filterPlazaVisibleGroups(groups, allowedGroups, restrictPublicGroups)

	// 广场可匿名访问，分组文案随请求语言变化，提示中间缓存按语言区分。
	// 追加而非覆盖：CORS 中间件已为具体来源写入 Vary: Origin。
	c.Writer.Header().Add("Vary", "Accept-Language")
	out := toLocalizedModelPlazaGroups(visible, userRates, c.GetHeader("Accept-Language"))
	response.Success(c, modelPlazaResponse{
		Description:   rt.Description,
		CreditsPerCNY: rt.CreditsPerCNY,
		Groups:        out,
	})
}

// workspaceModelIDs 沿用网关模型列表的映射、默认目录与白名单，不调用模型上游。
func (h *ModelPlazaHandler) workspaceModelIDs(ctx context.Context, group *service.Group) []string {
	if models, restricted := h.gatewayService.AccountAllowlistedModels(ctx, &group.ID, group.Platform); restricted {
		return group.ModelAllowlist.FilterForListing(models)
	}
	available := h.gatewayService.GetAvailableModels(ctx, &group.ID, group.Platform)
	if group.Platform == service.PlatformAnthropic && h.gatewayService.ClaudeWebOnlyGroup(ctx, &group.ID) {
		return group.ModelAllowlist.FilterForListing(available)
	}
	// 未映射的多协议厂商只使用本厂商的目录，避免回落到 Claude 默认列表。
	var defaults []string
	switch group.Platform {
	case service.PlatformDeepseek, service.PlatformMiniMax, service.PlatformQwen:
		defaults = defaultCodexModelIDsForPlatform(group.Platform)
	default:
		if !service.IsMultiProtocolAPIKeyProvider(group.Platform) || group.Platform == service.PlatformOpenCodeGo {
			defaults = defaultModelIDsForPlatform(group.Platform)
		}
	}
	if group.ModelAllowlistEnabled() {
		return group.ModelAllowlist.FilterForListing(modelListingSource(group.Platform, available, defaults))
	}
	if len(available) > 0 || (group.Platform == service.PlatformOpenAI && available != nil) {
		return available
	}
	return defaults
}

// filterPlazaVisibleGroups 按登录态裁剪分组可见性。
// allowedGroups == nil 表示匿名（仅非专属）；非 nil 包含 user_allowed_groups 明确授权分组。
// restrictPublicGroups 为 true 时，公开分组也必须落在 allowedGroups 内，否则用户会
// 在广场看到自己实际绑定不了的分组。
func filterPlazaVisibleGroups(
	groups []service.PlazaGroup,
	allowedGroups map[int64]struct{},
	restrictPublicGroups bool,
) []service.PlazaGroup {
	visible := make([]service.PlazaGroup, 0, len(groups))
	for _, g := range groups {
		if g.IsExclusive || (restrictPublicGroups && allowedGroups != nil) {
			if allowedGroups == nil {
				continue
			}
			if _, ok := allowedGroups[g.ID]; !ok {
				continue
			}
		}
		visible = append(visible, g)
	}
	return visible
}

// toLocalizedModelPlazaGroups 转换可见分组，并把名称与描述换成请求首选语言的版本。
func toLocalizedModelPlazaGroups(visible []service.PlazaGroup, userRates map[int64]float64, acceptLanguage string) []modelPlazaGroup {
	out := make([]modelPlazaGroup, 0, len(visible))
	for i := range visible {
		group := toModelPlazaGroupDTO(&visible[i], userRates)
		group.Name, group.Description = visible[i].I18n.Localize(acceptLanguage, group.Name, group.Description)
		out = append(out, group)
	}
	return out
}

// toModelPlazaGroupDTO 将 service 层广场分组映射为白名单 DTO,并合并用户专属倍率。
func toModelPlazaGroupDTO(g *service.PlazaGroup, userRates map[int64]float64) modelPlazaGroup {
	models := make([]modelPlazaModel, 0, len(g.Models))
	for i := range g.Models {
		m := g.Models[i]
		var videoUnit string
		var videoTiers []service.ChannelVideoRateTier
		if m.Pricing != nil && m.Pricing.Options != nil && m.Pricing.Options.Video != nil {
			videoUnit = m.Pricing.Options.Video.Unit
			if videoUnit == "second" && (m.Platform == service.PlatformMiniMax || g.Platform == service.PlatformMiniMax) {
				videoTiers = m.Pricing.Options.Video.Tiers
			}
		}
		models = append(models, modelPlazaModel{VideoUnit: videoUnit, VideoTiers: videoTiers,
			Name:              m.Name,
			Platform:          m.Platform,
			Pricing:           toUserPricing(m.Pricing),
			ImagePriceTiers:   m.ImagePriceTiers,
			ImageTokenPricing: m.ImageTokenPricing,
			OfficialPricing:   toModelPlazaOfficialPricing(m.OfficialPricing),
			LongContextBasis:  string(m.LongContextBasis),
			TimePricing:       toModelPlazaTimePricing(m.TimePricing),
			ShortReply:        m.ShortReply,
			Metadata:          m.Metadata,
		})
	}
	dto := modelPlazaGroup{
		AllowMessagesDispatch:  g.AllowMessagesDispatch,
		ClaudeCodeOnly:         g.ClaudeCodeOnly,
		AllowClaudeDesktop:     g.AllowClaudeDesktop,
		AllowImageGeneration:   g.AllowImageGeneration,
		ID:                     g.ID,
		Name:                   g.Name,
		Description:            g.Description,
		Platform:               g.Platform,
		SubscriptionType:       g.SubscriptionType,
		RateMultiplier:         g.RateMultiplier,
		PreviousRateMultiplier: g.PreviousRateMultiplier, RateMultiplierChangedAt: g.RateMultiplierChangedAt, CreatedAt: g.CreatedAt,
		PeakRateEnabled:           g.PeakRateEnabled,
		PeakStart:                 g.PeakStart,
		PeakEnd:                   g.PeakEnd,
		PeakRateMultiplier:        g.PeakRateMultiplier,
		IsExclusive:               g.IsExclusive,
		ImageRateIndependent:      g.ImageRateIndependent,
		ImageRateMultiplier:       g.ImageRateMultiplier,
		VideoRateIndependent:      g.VideoRateIndependent,
		VideoRateMultiplier:       g.VideoRateMultiplier,
		LongContextPricingEnabled: g.LongContextPricingEnabled,
		Models:                    models,
		ToolPrices:                g.ToolPrices,
	}
	if rate, ok := userRates[g.ID]; ok {
		dto.UserRateMultiplier = &rate
	}
	return dto
}

// toModelPlazaTimePricing 转换分时倍率；nil 透传（JSON 省略）。
func toModelPlazaTimePricing(p *service.TimePricingSchedule) *modelPlazaTimePricing {
	if p == nil || len(p.Periods) == 0 {
		return nil
	}
	periods := make([]modelPlazaTimePricingPeriod, 0, len(p.Periods))
	for _, period := range p.Periods {
		periods = append(periods, modelPlazaTimePricingPeriod{
			StartTime:  period.StartTime,
			EndTime:    period.EndTime,
			Multiplier: period.Multiplier,
		})
	}
	return &modelPlazaTimePricing{Timezone: p.Timezone, WeekdaysOnly: p.WeekdaysOnly, ExcludeChinaHolidays: p.ExcludeChinaHolidays, Periods: periods}
}

// toModelPlazaOfficialPricing 转换官方参考价；nil 透传（前端显示 "-"）。
func toModelPlazaOfficialPricing(p *service.PlazaOfficialPricing) *modelPlazaOfficialPricing {
	if p == nil {
		return nil
	}
	return &modelPlazaOfficialPricing{
		InputPrice:         p.InputPrice,
		OutputPrice:        p.OutputPrice,
		CacheWritePrice:    p.CacheWritePrice,
		CacheWrite1hPrice:  p.CacheWrite1hPrice,
		CacheWrite12hPrice: p.CacheWrite12hPrice,
		CacheReadPrice:     p.CacheReadPrice,
		ImageTokenPricing:  p.ImageTokenPricing,
		Intervals:          toUserPricingIntervals(p.Intervals),
	}
}
