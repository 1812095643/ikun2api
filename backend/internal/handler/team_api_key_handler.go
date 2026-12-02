package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/handler/dto"
	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

type TeamAPIKeyHandler struct {
	team *TeamHandler
	keys *service.APIKeyService
}

func (h *TeamAPIKeyHandler) scope(c *gin.Context) (teamID, actor int64, ok bool) {
	c.Header("Cache-Control", "private, no-store")
	if actor, ok = h.team.requireInteractiveUser(c); !ok {
		return
	}
	teamID, ok = parseTeamPathID(c, "id")
	return
}
func teamKeyDTO(k *service.APIKey, reveal bool) *dto.APIKey {
	out := dto.APIKeyFromService(k)
	if reveal {
		out.Key = k.Key
	}
	return out
}

func (h *TeamAPIKeyHandler) List(c *gin.Context) {
	team, actor, ok := h.scope(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 100 {
		search = strings.ToValidUTF8(search[:100], "")
	}
	filters := service.APIKeyListFilters{Search: search, Status: c.Query("status")}
	if groupID, err := strconv.ParseInt(c.Query("group_id"), 10, 64); err == nil && groupID > 0 {
		filters.GroupID = &groupID
	}
	params := pagination.PaginationParams{Page: page, PageSize: size, SortBy: c.DefaultQuery("sort_by", "created_at"), SortOrder: c.DefaultQuery("sort_order", "desc")}
	rows, result, err := h.keys.ListTeamAPIKeys(c.Request.Context(), team, actor, params, filters)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	type listItem struct {
		*dto.APIKey
		KeyPreview string `json:"key_preview,omitempty"`
	}
	out := make([]listItem, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		item := listItem{APIKey: teamKeyDTO(row, false).Localized(c.GetHeader("Accept-Language"))}
		if row.UserID == actor && len(row.Key) >= 24 {
			item.KeyPreview = row.Key[:6] + "…" + row.Key[len(row.Key)-4:]
		}
		out = append(out, item)
	}
	response.Paginated(c, out, result.Total, page, size)
}

func (h *TeamAPIKeyHandler) RevealSecret(c *gin.Context) {
	team, actor, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}
	key, err := h.keys.GetOwnedTeamAPIKeySecret(c.Request.Context(), team, id, actor)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"key": key})
}

func (h *TeamAPIKeyHandler) Create(c *gin.Context) {
	team, actor, ok := h.scope(c)
	if !ok {
		return
	}
	var req struct {
		CreateAPIKeyRequest
		Verification *apiKeyVerificationRequest `json:"verification"`
	}
	if !bindTeamMutation(c, &req) || !h.team.requireSensitiveVerification(c, actor, req.Verification, "") {
		return
	}
	if err := validateAPIKeyCreateRequest(req.CreateAPIKeyRequest); err != nil {
		response.BadRequest(c, "Invalid API key settings")
		return
	}
	one := func(v *float64) float64 {
		if v == nil {
			return 0
		}
		return *v
	}
	input := service.CreateAPIKeyRequest{Name: req.Name, GroupID: req.GroupID, GroupIDs: req.GroupIDs, CustomKey: req.CustomKey,
		IPWhitelist: req.IPWhitelist, IPBlacklist: req.IPBlacklist, ExpiresInDays: req.ExpiresInDays, Quota: one(req.Quota),
		RateLimit5h: one(req.RateLimit5h), RateLimit1d: one(req.RateLimit1d), RateLimit7d: one(req.RateLimit7d)}
	key, err := h.keys.CreateTeamAPIKey(c.Request.Context(), team, actor, input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, teamKeyDTO(key, true))
}
func (h *TeamAPIKeyHandler) Update(c *gin.Context) {
	team, actor, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}
	var req struct {
		UpdateAPIKeyRequest
		RegenerateKey bool                       `json:"regenerate_key"`
		Verification  *apiKeyVerificationRequest `json:"verification"`
	}
	if !bindTeamMutation(c, &req) {
		return
	}
	if err := validateAPIKeyUpdateRequest(req.UpdateAPIKeyRequest); err != nil {
		response.BadRequest(c, "Invalid API key settings")
		return
	}
	if req.RegenerateKey && !h.team.requireSensitiveVerification(c, actor, req.Verification, "") {
		return
	}
	input := service.UpdateAPIKeyRequest{GroupID: req.GroupID, GroupIDs: req.GroupIDs, IPWhitelist: req.IPWhitelist, IPBlacklist: req.IPBlacklist,
		Quota: req.Quota, RateLimit5h: req.RateLimit5h, RateLimit1d: req.RateLimit1d, RateLimit7d: req.RateLimit7d}
	if req.Name != "" {
		input.Name = &req.Name
	}
	if req.Status != "" {
		input.Status = &req.Status
	}
	if req.ResetQuota != nil {
		input.ResetQuota = req.ResetQuota
	}
	if req.ResetRateLimitUsage != nil {
		input.ResetRateLimitUsage = req.ResetRateLimitUsage
	}
	if req.ExpiresAt != nil {
		if strings.TrimSpace(*req.ExpiresAt) == "" {
			input.ClearExpiration = true
		} else {
			expires, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				response.BadRequest(c, "Invalid expiration")
				return
			}
			input.ExpiresAt = &expires
		}
	}
	key, err := h.keys.UpdateTeamAPIKey(c.Request.Context(), team, id, actor, input, req.RegenerateKey)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, teamKeyDTO(key, req.RegenerateKey))
}
func (h *TeamAPIKeyHandler) Delete(c *gin.Context) {
	team, actor, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}
	if err := h.keys.DeleteTeamAPIKey(c.Request.Context(), team, id, actor); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Deleted"})
}
