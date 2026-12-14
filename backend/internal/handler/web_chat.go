package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/pkg/usagestats"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// 开放范围由后台实时控制，关闭时所有网页对话接口均停止受理。
type WebChatHandler struct {
	h             *Handlers
	subscriptions *service.SubscriptionService
	redis         *redis.Client
	settings      *service.SettingService
	maxBody       int64
}

func NewWebChatHandler(h *Handlers, subs *service.SubscriptionService, r *redis.Client, cfg *config.Config, settings *service.SettingService) *WebChatHandler {
	w := &WebChatHandler{h: h, subscriptions: subs, redis: r, settings: settings, maxBody: 16 << 20}
	if cfg != nil {
		if limit := cfg.Server.MaxRequestBodySize; limit > 0 {
			w.maxBody = min(w.maxBody, limit)
		}
		if limit := cfg.Gateway.MaxBodySize; limit > 0 {
			w.maxBody = min(limit, w.maxBody)
		}
	}
	return w
}

type webChatOffer struct {
	ID       string          `json:"offer_id"`
	Version  string          `json:"pricing_version"`
	Funding  string          `json:"funding_source"`
	Model    modelPlazaModel `json:"model"`
	Group    modelPlazaGroup `json:"group"`
	Efforts  []string        `json:"efforts,omitempty"`
	Rate     float64         `json:"rate"`
	Sampling bool            `json:"sampling"`
}

func chatHash(value any) string {
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

func webChatTextModel(m modelPlazaModel) bool {
	if m.Pricing == nil || m.ImageTokenPricing != nil || len(m.ImagePriceTiers) > 0 || m.Metadata == nil || max(m.Metadata.ContextWindow, m.Metadata.CatalogContext) <= 0 {
		return false
	}
	switch m.Pricing.BillingMode {
	case "token", "":
		if m.Pricing.InputPrice == nil || m.Pricing.OutputPrice == nil {
			return false
		}
	case "per_request":
		if m.Pricing.PerRequestPrice == nil {
			return false
		}
	default:
		return false
	}
	name := strings.ToLower(strings.TrimSpace(m.Name))
	if name == "" || strings.ContainsAny(name, "*?\r\n") || service.IsGPTImageGenerationModel(name) {
		return false
	}
	for _, v := range []string{"embedding", "image", "video", "tts", "realtime", "audio", "transcrib", "whisper", "rerank", "moderation", "computer-use", "dall-e", "sora", "veo-", "deep-research", "search-preview"} {
		if strings.Contains(name, v) {
			return false
		}
	}
	// 仅按已支持的文本协议族开放，未知映射不能仅凭计价条目获得准入。
	for _, prefix := range []string{"gpt-", "o1", "o3", "o4", "deepseek-", "claude-", "gemini-", "minimax-m"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func currentChatRate(g *service.Group, rates map[int64]float64, m *service.PlazaModel, at time.Time) float64 {
	rate, ok := rates[g.ID]
	if !ok {
		rate = g.RateMultiplier
	}
	rate *= g.PeakMultiplierAt(at)
	if t := m.TimePricing; t != nil {
		periods := &service.ChannelTimePricing{Timezone: t.Timezone, WeekdaysOnly: t.WeekdaysOnly}
		for _, p := range t.Periods {
			periods.Periods = append(periods.Periods, service.ChannelTimePricingPeriod{StartTime: p.StartTime, EndTime: p.EndTime, Multiplier: p.Multiplier})
		}
		rate *= periods.MultiplierAt(at)
	}
	return rate
}

func (w *WebChatHandler) offers(ctx context.Context, uid int64, lang string, policy *service.WebChatSettings) ([]webChatOffer, error) {
	offers := []webChatOffer{}
	if !policy.Enabled || w.redis == nil {
		return offers, nil
	}
	h := w.h.ModelPlaza
	gateway := w.h.Gateway
	if gateway.securityAuditCoordinator.RequiresPromptStorage() {
		return offers, nil
	}
	blocked, err := gateway.userRequestAuditService.WebChatBlockedGroups(ctx)
	if err != nil {
		return nil, err
	}
	compatible, err := gateway.contentModerationService.WebChatPrivacyFilter(ctx)
	if err != nil {
		return nil, err
	}
	u, err := h.apiKeyService.WebChatUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	groups, err := h.apiKeyService.GetAvailableGroups(ctx, uid)
	if err != nil {
		return nil, err
	}
	allowed := map[int64]*service.Group{}
	for i := range groups {
		g := &groups[i]
		if !policy.Allows(g.ID) || !service.WebChatGroupAllowed(g) || slices.Contains(blocked, g.ID) {
			continue
		}
		allowed[g.ID] = g
	}
	if len(allowed) == 0 {
		return offers, nil
	}
	rates, err := h.apiKeyService.GetUserGroupRates(ctx, uid)
	if err != nil {
		return nil, err
	}
	catalog, err := h.plazaService.ListWorkspaceGroups(service.WithDownstreamPricing(ctx, u.IsDownstream), h.workspaceModelIDs)
	if err != nil {
		return nil, err
	}
	var funds []string
	if sub := w.subscriptions.Universal(); sub != nil {
		held, err := sub.HasWebChatReservation(ctx, uid)
		if err != nil {
			return nil, err
		}
		if !held {
			_, err = sub.Check(ctx, uid)
		}
		if err == nil {
			funds = append(funds, service.FundingSourceUniversal)
		}
	}
	if u.Balance > 0 && gateway.billingCacheService.InflightReservationEnabled() {
		funds = append(funds, service.FundingSourceBalance)
	}
	now := time.Now()
	for i := range catalog {
		pg := &catalog[i]
		g := allowed[pg.ID]
		if g == nil {
			continue
		}
		supports, err := h.gatewayService.WebChatSupport(ctx, g)
		if err != nil {
			return nil, err
		}
		group := toModelPlazaGroupDTO(pg, rates)
		models := group.Models
		group.Models = nil
		group.ToolPrices = nil
		group.Description = ""
		group.Name, _ = pg.I18n.Localize(lang, pg.Name, pg.Description)
		for j, m := range models {
			if m.Platform != g.Platform || !g.ModelAllowlist.Allows(m.Name) || !webChatTextModel(m) || !compatible(g.ID, m.Name) || !supports(m.Name) {
				continue
			}
			m.OfficialPricing = nil
			rate := currentChatRate(g, rates, &pg.Models[j], now)
			for _, source := range funds {
				offer := webChatOffer{
					ID:      chatHash([]any{uid, g.ID, g.Platform, m.Name, source}),
					Funding: source, Group: group, Model: m, Rate: rate,
					Efforts:  service.WebChatEfforts(g, m.Metadata),
					Sampling: !slices.Contains(m.Metadata.Capabilities, "reasoning"),
				}
				offer.Version = chatHash([]any{offer.ID, rate, m.Pricing, m.TimePricing, m.LongContextBasis, group.LongContextPricingEnabled, offer.Efforts, m.Metadata})
				offers = append(offers, offer)
			}
		}
	}
	return offers, nil
}

// 在读取消息正文、发放报价或查询回执之前检查开关。与模型或额度不足区分开。
func (w *WebChatHandler) requireEnabled(c *gin.Context) *service.WebChatSettings {
	c.Header("Cache-Control", "private, no-store")
	policy, err := w.settings.GetWebChatSettings(c.Request.Context())
	if err != nil {
		chatReject(c, http.StatusServiceUnavailable, "UNAVAILABLE")
		return nil
	}
	if !policy.Enabled {
		chatReject(c, http.StatusNotFound, "CHAT_DISABLED")
		return nil
	}
	return policy
}

func (w *WebChatHandler) Options(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "AUTH_REQUIRED")
		return
	}
	policy := w.requireEnabled(c)
	if policy == nil {
		return
	}
	offers, err := w.offers(c.Request.Context(), subject.UserID, c.GetHeader("Accept-Language"), policy)
	if err != nil {
		response.Error(c, 503, "CHAT_UNAVAILABLE")
		return
	}
	response.Success(c, gin.H{"offers": offers, "enabled": true, "max_bytes": w.maxBody})
}

func (w *WebChatHandler) Receipt(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "AUTH_REQUIRED")
		return
	}
	if w.requireEnabled(c) == nil {
		return
	}
	id := c.Param("id")
	parsed, err := uuid.Parse(strings.TrimPrefix(id, "client:"))
	if err != nil || id != "client:"+parsed.String() {
		response.NotFound(c, "UNKNOWN_REQUEST")
		return
	}
	logs, _, err := w.h.Usage.usageService.ListWithFilters(c.Request.Context(), pagination.PaginationParams{Page: 1, PageSize: 1}, usagestats.UsageLogFilters{UserID: subject.UserID, RequestID: id, APIKeyID: usagestats.WebChatKeyFilter})
	if err != nil {
		response.Error(c, 503, "RECEIPT_UNAVAILABLE")
		return
	}
	if len(logs) == 0 {
		if w.redis != nil && w.redis.Exists(c.Request.Context(), fmt.Sprintf("chat:{%d}:receipt:%s", subject.UserID, id)).Val() == 1 {
			response.Success(c, gin.H{"status": "pending"})
			return
		}
		response.NotFound(c, "UNKNOWN_REQUEST")
		return
	}
	l := logs[0]
	if l.UserID != subject.UserID || !l.APIKey.IsWebChat() {
		response.NotFound(c, "UNKNOWN_REQUEST")
		return
	}
	model := l.RequestedModel
	if model == "" {
		model = l.Model
	}
	response.Success(c, gin.H{
		"status": "settled", "request_id": id, "model": model, "group_id": l.GroupID,
		"funding_source": l.APIKey.FundingSource, "actual_cost": l.ActualCost,
		"input_tokens": l.InputTokens, "output_tokens": l.OutputTokens,
		"cache_read_tokens": l.CacheReadTokens, "cache_creation_tokens": l.CacheCreationTokens,
		"first_token_ms": l.FirstTokenMs, "duration_ms": l.DurationMs, "created_at": l.CreatedAt,
	})
}

func (w *WebChatHandler) resolve(ctx context.Context, uid int64, in *chatInput, policy *service.WebChatSettings) (webChatOffer, int) {
	offers, err := w.offers(ctx, uid, "", policy)
	if err != nil {
		return webChatOffer{}, http.StatusServiceUnavailable
	}
	for _, offer := range offers {
		if offer.ID == in.OfferID && offer.Funding == in.Funding {
			if offer.Version != in.Version {
				return offer, http.StatusConflict
			}
			return offer, 0
		}
	}
	return webChatOffer{}, http.StatusForbidden
}
