package admin

import (
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/MACOS-DO/sub4api/internal/service"

	"github.com/gin-gonic/gin"
)

// AffiliateHandler handles admin affiliate (邀请返利) management:
// listing users with custom settings, updating per-user invite codes
// and exclusive rebate rates, and batch operations.
type AffiliateHandler struct {
	affiliateService *service.AffiliateService
	adminService     service.AdminService
}

// NewAffiliateHandler creates a new admin affiliate handler.
func NewAffiliateHandler(affiliateService *service.AffiliateService, adminService service.AdminService) *AffiliateHandler {
	return &AffiliateHandler{
		affiliateService: affiliateService,
		adminService:     adminService,
	}
}

// ListUsers returns paginated users with custom affiliate settings.
// GET /api/v1/admin/affiliates/users
func (h *AffiliateHandler) ListUsers(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	search := c.Query("search")

	entries, total, err := h.affiliateService.AdminListCustomUsers(c.Request.Context(), service.AffiliateAdminFilter{
		Search:   search,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, entries, total, page, pageSize)
}

// UpdateUserSettings updates a user's affiliate settings.
// PUT /api/v1/admin/affiliates/users/:user_id
type UpdateAffiliateUserRequest struct {
	service.AffiliateSettingsChange
	AffCode *string `json:"aff_code"`
}

func (h *AffiliateHandler) UpdateUserSettings(c *gin.Context) {
	id, ok := parseIDParam(c, "user_id")
	if !ok {
		return
	}
	var req UpdateAffiliateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid affiliate settings")
		return
	}
	req.Code = req.AffCode
	if err := h.affiliateService.AdminChangeAffiliateSettings(c.Request.Context(), []int64{id}, req.AffiliateSettingsChange); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"user_id": id})
}
func (h *AffiliateHandler) ClearUserSettings(c *gin.Context) {
	id, ok := parseIDParam(c, "user_id")
	if !ok {
		return
	}
	if err := h.affiliateService.AdminChangeAffiliateSettings(c.Request.Context(), []int64{id}, service.AffiliateSettingsChange{ClearFirst: true, ClearRepeat: true, ResetCode: true}); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"user_id": id})
}

type BatchSetRateRequest struct {
	service.AffiliateSettingsChange
	UserIDs []int64 `json:"user_ids" binding:"required,min=1"`
}

func (h *AffiliateHandler) BatchSetRate(c *gin.Context) {
	var req BatchSetRateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid affiliate settings")
		return
	}
	if err := h.affiliateService.AdminChangeAffiliateSettings(c.Request.Context(), req.UserIDs, req.AffiliateSettingsChange); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"affected": len(req.UserIDs)})
}

// AffiliateUserSummary is the minimal user shape returned by LookupUsers,
// shared with the frontend's add-custom-user picker.
type AffiliateUserSummary struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
}

// LookupUsers searches users by email/username for the "add custom user" modal.
// GET /api/v1/admin/affiliates/users/lookup?q=
func (h *AffiliateHandler) LookupUsers(c *gin.Context) {
	keyword := c.Query("q")
	if keyword == "" {
		response.Success(c, []AffiliateUserSummary{})
		return
	}
	users, _, err := h.adminService.ListUsers(c.Request.Context(), 1, 20, service.UserListFilters{Search: keyword}, "email", "asc")
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result := make([]AffiliateUserSummary, len(users))
	for i, u := range users {
		result[i] = AffiliateUserSummary{ID: u.ID, Email: u.Email, Username: u.Username}
	}
	response.Success(c, result)
}

// GetUserOverview returns one user's affiliate overview.
// GET /api/v1/admin/affiliates/users/:user_id/overview
func (h *AffiliateHandler) GetUserOverview(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		response.BadRequest(c, "Invalid user_id")
		return
	}
	overview, err := h.affiliateService.AdminGetUserOverview(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if c.GetString("auth_method") == "ai_assistant" && overview != nil {
		response.Success(c, struct {
			*service.AffiliateUserOverview
			service.AffiliateOverrides
		}{overview, overview.Overrides})
		return
	}
	response.Success(c, overview)
}

// WithdrawQuotaRequest 是登记线下提现的请求体。Amount 是已在站外打款给
// 用户的金额，由 AffiliateService 校验。
type WithdrawQuotaRequest struct {
	Amount float64 `json:"amount"`
}

// WithdrawQuota records an offline withdrawal paid outside the site and
// deducts it from the user's available affiliate quota. The required
// Idempotency-Key header identifies one registration: a repeated request with
// the same key deducts nothing and returns the first result with
// X-Idempotency-Replayed: true.
// POST /api/v1/admin/affiliates/users/:user_id/withdraw
func (h *AffiliateHandler) WithdrawQuota(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		response.BadRequest(c, "Invalid user_id")
		return
	}

	var req WithdrawQuotaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	result, err := h.affiliateService.AdminWithdrawQuota(c.Request.Context(), userID, req.Amount, c.GetHeader("Idempotency-Key"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if result != nil && result.Replayed {
		c.Header("X-Idempotency-Replayed", "true")
	}
	response.Success(c, result)
}

// ListInviteRecords returns all inviter-invitee relationships.
// GET /api/v1/admin/affiliates/invites
func (h *AffiliateHandler) ListInviteRecords(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := parseAffiliateRecordFilter(c, page, pageSize)
	items, total, err := h.affiliateService.AdminListInviteRecords(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, filter.Page, filter.PageSize)
}

// ListRebateRecords returns every affiliate rebate accrual, with order details
// when the rebate came from a payment order.
// GET /api/v1/admin/affiliates/rebates
func (h *AffiliateHandler) ListRebateRecords(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := parseAffiliateRecordFilter(c, page, pageSize)
	items, total, err := h.affiliateService.AdminListRebateRecords(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, filter.Page, filter.PageSize)
}

// ListTransferRecords returns affiliate quota outflows: user transfers into
// balance and admin-recorded offline withdrawals.
// GET /api/v1/admin/affiliates/transfers
func (h *AffiliateHandler) ListTransferRecords(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := parseAffiliateRecordFilter(c, page, pageSize)
	items, total, err := h.affiliateService.AdminListTransferRecords(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, filter.Page, filter.PageSize)
}

// GetRecordsSummary 只按时间和所选用户聚合，列表的关键词与流出类型不改变汇总口径。
func (h *AffiliateHandler) GetRecordsSummary(c *gin.Context) {
	filter := parseAffiliateRecordFilter(c, 1, 20)
	summary, err := h.affiliateService.AdminGetRecordsSummary(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summary)
}

func (h *AffiliateHandler) GetTrends(c *gin.Context) {
	trends, err := h.affiliateService.AdminGetTrends(c.Request.Context(), parseAffiliateRecordFilter(c, 1, 20), c.Query("timezone"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, trends)
}

func (h *AffiliateHandler) GetFirstRechargeCampaign(c *gin.Context) {
	if c.GetString("auth_method") == "ai_assistant" {
		cfg, err := h.affiliateService.RechargeSnapshot(c.Request.Context())
		if !response.ErrorFrom(c, err) {
			response.Success(c, cfg)
		}
		return
	}
	cfg, err := h.affiliateService.AdminGetFirstRechargeCampaign(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *AffiliateHandler) GetPolicy(c *gin.Context) {
	if c.GetString("auth_method") == "ai_assistant" {
		cfg, err := h.affiliateService.PolicySnapshot(c.Request.Context())
		if !response.ErrorFrom(c, err) {
			response.Success(c, cfg)
		}
		return
	}
	cfg, err := h.affiliateService.GetPolicy(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *AffiliateHandler) UpdatePolicy(c *gin.Context) {
	var req struct {
		RebateRate        *float64 `json:"rebate_rate" binding:"required"`
		FreezeHours       *int     `json:"freeze_hours" binding:"required"`
		DurationDays      *int     `json:"duration_days" binding:"required"`
		PerInviteeCap     *float64 `json:"per_invitee_cap" binding:"required"`
		AdminRecharge     *bool    `json:"admin_recharge" binding:"required"`
		PromotionTemplate *string  `json:"promotion_template" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请检查邀请返利规则后再保存。")
		return
	}
	cfg := service.AffiliatePolicy{
		RebateRate: *req.RebateRate, FreezeHours: *req.FreezeHours, DurationDays: *req.DurationDays,
		PerInviteeCap: *req.PerInviteeCap, AdminRecharge: *req.AdminRecharge, PromotionTemplate: *req.PromotionTemplate,
	}
	ctx := c.Request.Context()
	if c.GetString("auth_method") == "ai_assistant" {
		ctx = service.WithAffiliateRevision(ctx, c.GetHeader("If-Match"))
	}
	if err := h.affiliateService.UpdatePolicy(ctx, cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.GetPolicy(c)
}

func (h *AffiliateHandler) UpdateFirstRechargeCampaign(c *gin.Context) {
	var req struct {
		Enabled        *bool    `json:"enabled" binding:"required"`
		PayPercent     *int     `json:"pay_percent" binding:"required"`
		MaxDiscountUSD *float64 `json:"max_discount_usd" binding:"required"`
		AllInviters    *bool    `json:"all_inviters" binding:"required"`
		InviterIDs     []int64  `json:"inviter_ids" binding:"max=100"`
		FirstRebate    *float64 `json:"first_rebate_percent" binding:"required"`
		RepeatRebate   *float64 `json:"repeat_rebate_percent" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请检查首充活动设置后再保存。")
		return
	}
	cfg := service.AffiliateFirstRechargeCampaign{
		AffiliateFirstRechargeOffer: service.AffiliateFirstRechargeOffer{PayPercent: *req.PayPercent, MaxDiscountUSD: *req.MaxDiscountUSD, FirstRebatePercent: *req.FirstRebate, RepeatRebatePercent: *req.RepeatRebate},
		Enabled:                     *req.Enabled, AllInviters: *req.AllInviters, InviterIDs: req.InviterIDs, RebateAfterFirst: *req.RepeatRebate > 0,
	}
	ctx := c.Request.Context()
	if c.GetString("auth_method") == "ai_assistant" {
		ctx = service.WithAffiliateRevision(ctx, c.GetHeader("If-Match"))
	}
	if err := h.affiliateService.UpdateFirstRechargeCampaign(ctx, cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.GetFirstRechargeCampaign(c)
}

func (h *AffiliateHandler) GetFirstRechargeStats(c *gin.Context) {
	stats, err := h.affiliateService.GetFirstRechargeStats(c.Request.Context(), parseAffiliateRecordFilter(c, 1, 20))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, stats)
}

func parseAffiliateRecordFilter(c *gin.Context, page, pageSize int) service.AffiliateRecordFilter {
	userID, err := strconv.ParseInt(c.Query("user_id"), 10, 64)
	if err != nil || userID < 0 {
		userID = 0
	}
	filter := service.AffiliateRecordFilter{
		Search:   c.Query("search"),
		UserID:   userID,
		Action:   c.Query("action"),
		Page:     page,
		PageSize: pageSize,
		SortBy:   c.Query("sort_by"),
		SortDesc: c.Query("sort_order") != "asc",
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	userTZ := c.Query("timezone")
	if t := parseAffiliateRecordStartTime(c.Query("start_at"), userTZ); t != nil {
		filter.StartAt = t
	}
	if t := parseAffiliateRecordEndTime(c.Query("end_at"), userTZ); t != nil {
		filter.EndAt = t
	}
	return filter
}

func parseAffiliateRecordStartTime(raw string, userTZ string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed
	}
	if parsed, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ); err == nil {
		return &parsed
	}
	return nil
}

func parseAffiliateRecordEndTime(raw string, userTZ string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed
	}
	if parsed, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ); err == nil {
		end := parsed.AddDate(0, 0, 1).Add(-time.Nanosecond)
		return &end
	}
	return nil
}
