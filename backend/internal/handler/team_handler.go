package handler

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/handler/dto"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
	"github.com/MACOS-DO/sub4api/internal/pkg/usagestats"
	middleware2 "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

const teamSensitiveBodyMaxBytes = 16 << 10

type TeamHandler struct {
	teamService  *service.TeamService
	usageService *service.UsageService
	totpService  *service.TotpService
	userService  *service.UserService
}

func NewTeamHandler(teamService *service.TeamService) *TeamHandler {
	return &TeamHandler{teamService: teamService}
}

// SetUsageService attaches UsageService for GET /api/v1/teams/:id/usage.
func (h *TeamHandler) SetUsageService(usageService *service.UsageService) {
	if h == nil {
		return
	}
	h.usageService = usageService
}

func (h *TeamHandler) requireInteractiveUser(c *gin.Context) (int64, bool) {
	if c == nil || c.Request == nil {
		return 0, false
	}
	authMethod := strings.TrimSpace(c.GetString("auth_method"))
	if authMethod != "" && authMethod != service.AuditAuthMethodJWT && authMethod != service.AuditAuthMethodPasskey {
		response.ErrorFrom(c, infraerrors.Forbidden(
			"PERSONAL_API_KEY_FORBIDDEN",
			"Personal API key cannot access team endpoints",
		))
		return 0, false
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	if h == nil || h.teamService == nil {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return 0, false
	}
	return subject.UserID, true
}

func parseTeamPathID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid "+param)
		return 0, false
	}
	return id, true
}

type apiKeyVerificationRequest struct {
	Method   string `json:"method"`
	Password string `json:"password"`
	Code     string `json:"code"`
	TotpCode string `json:"totp_code"`
}

func bindTeamMutation(c *gin.Context, req any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, teamSensitiveBodyMaxBytes)
	if err := c.ShouldBindJSON(req); err != nil {
		response.BadRequest(c, "Invalid team request")
		return false
	}
	return true
}

// 金额转出、所有权转移、解散和签发密钥必须二次验证；已启用 TOTP 的账号不能回退到密码。
func (h *TeamHandler) requireSensitiveVerification(c *gin.Context, userID int64, verify *apiKeyVerificationRequest, password string) bool {
	c.Header("Cache-Control", "private, no-store")
	if h.userService == nil || h.totpService == nil {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return false
	}
	ctx := c.Request.Context()
	user, err := h.userService.GetByID(ctx, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return false
	}
	if verify == nil {
		verify = &apiKeyVerificationRequest{}
	}
	if verify.Password != "" {
		password = verify.Password
	}
	switch {
	case user.TotpEnabled:
		code := strings.TrimSpace(verify.Code)
		if code == "" {
			code = strings.TrimSpace(verify.TotpCode)
		}
		if len(code) == 6 && h.totpService.VerifyCode(ctx, userID, code) == nil {
			return true
		}
		if granted, _ := h.totpService.HasStepUpGrant(ctx, userID, middleware2.StepUpSessionKey(c, userID)); granted {
			return true
		}
	case len(password) > 0 && len(password) <= 128 && user.CheckPassword(password):
		return true
	}
	response.ErrorFrom(c, infraerrors.Forbidden("TEAM_VERIFICATION_REQUIRED", "Confirm your account password or authenticator code"))
	return false
}

// ListMyTeams handles GET /api/v1/teams
func (h *TeamHandler) ListMyTeams(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teams, err := h.teamService.ListMyTeams(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": teams})
}

// CreateTeam handles POST /api/v1/teams
func (h *TeamHandler) CreateTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	var req service.CreateTeamRequest
	if !bindTeamMutation(c, &req) {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	detail, err := h.teamService.CreateTeam(c.Request.Context(), userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, detail)
}

// GetTeamDetail handles GET /api/v1/teams/:id
func (h *TeamHandler) GetTeamDetail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	detail, err := h.teamService.GetTeamDetail(c.Request.Context(), teamID, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, detail)
}

// UpdateTeam handles PATCH /api/v1/teams/:id
func (h *TeamHandler) UpdateTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req service.UpdateTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	updated, err := h.teamService.UpdateTeam(c.Request.Context(), teamID, userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

type dissolveTeamRequest struct {
	Password     string                     `json:"password"`
	Verification *apiKeyVerificationRequest `json:"verification"`
}

// DissolveTeam handles DELETE /api/v1/teams/:id
func (h *TeamHandler) DissolveTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req dissolveTeamRequest
	if c.Request != nil && c.Request.Body != nil && c.Request.Body != http.NoBody {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, teamSensitiveBodyMaxBytes)
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			response.BadRequest(c, "Invalid request parameters")
			return
		}
	}
	if !h.requireSensitiveVerification(c, userID, req.Verification, req.Password) {
		return
	}
	res, err := h.teamService.DissolveTeam(c.Request.Context(), teamID, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

type teamWalletTransferRequest struct {
	Amount       float64                    `json:"amount" binding:"required"`
	RefID        string                     `json:"ref_id"`
	Note         string                     `json:"note"`
	Password     string                     `json:"password"`
	Verification *apiKeyVerificationRequest `json:"verification"`
}

// DepositToTeam handles POST /api/v1/teams/:id/wallet/deposit
func (h *TeamHandler) DepositToTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req teamWalletTransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	res, err := h.teamService.DepositToTeam(c.Request.Context(), teamID, userID, req.Amount, req.RefID, req.Note)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// WithdrawFromTeam handles POST /api/v1/teams/:id/wallet/withdraw
func (h *TeamHandler) WithdrawFromTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, teamSensitiveBodyMaxBytes)
	var req teamWalletTransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	if !h.requireSensitiveVerification(c, userID, req.Verification, req.Password) {
		return
	}
	res, err := h.teamService.WithdrawFromTeam(c.Request.Context(), teamID, userID, req.Amount, req.RefID, req.Note)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// ListWalletLedger handles GET /api/v1/teams/:id/wallet/ledger
func (h *TeamHandler) ListWalletLedger(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, pageRes, err := h.teamService.ListWalletLedger(c.Request.Context(), teamID, userID, pagination.PaginationParams{
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, pageRes.Total, pageRes.Page, pageRes.PageSize)
}

// ListMembers handles GET /api/v1/teams/:id/members
func (h *TeamHandler) ListMembers(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	members, err := h.teamService.ListMembers(c.Request.Context(), teamID, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": members})
}

// UpdateMember handles PATCH /api/v1/teams/:id/members/:user_id
func (h *TeamHandler) UpdateMember(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseTeamPathID(c, "user_id")
	if !ok {
		return
	}
	var req service.UpdateTeamMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	updated, err := h.teamService.UpdateMember(c.Request.Context(), teamID, userID, targetUserID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// ResetMemberQuota handles POST /api/v1/teams/:id/members/:user_id/reset-quota
func (h *TeamHandler) ResetMemberQuota(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseTeamPathID(c, "user_id")
	if !ok {
		return
	}
	updated, err := h.teamService.ResetMemberQuota(c.Request.Context(), teamID, userID, targetUserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// RemoveMember handles DELETE /api/v1/teams/:id/members/:user_id
func (h *TeamHandler) RemoveMember(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	targetUserID, ok := parseTeamPathID(c, "user_id")
	if !ok {
		return
	}
	if err := h.teamService.RemoveMember(c.Request.Context(), teamID, userID, targetUserID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Member removed"})
}

// LeaveTeam handles POST /api/v1/teams/:id/leave
func (h *TeamHandler) LeaveTeam(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	if err := h.teamService.LeaveTeam(c.Request.Context(), teamID, userID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Left team successfully"})
}

type transferOwnershipRequest struct {
	TargetUserID int64                      `json:"target_user_id" binding:"required"`
	Password     string                     `json:"password"`
	Verification *apiKeyVerificationRequest `json:"verification"`
}

// TransferOwnership handles POST /api/v1/teams/:id/transfer-ownership
func (h *TeamHandler) TransferOwnership(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, teamSensitiveBodyMaxBytes)
	var req transferOwnershipRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	if !h.requireSensitiveVerification(c, userID, req.Verification, req.Password) {
		return
	}
	updated, err := h.teamService.TransferOwnership(c.Request.Context(), teamID, userID, req.TargetUserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// ListTeamInvitations handles GET /api/v1/teams/:id/invitations
func (h *TeamHandler) ListTeamInvitations(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, pageRes, err := h.teamService.ListTeamInvitations(c.Request.Context(), teamID, userID, pagination.PaginationParams{
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, pageRes.Total, pageRes.Page, pageRes.PageSize)
}

// CreateInvitation handles POST /api/v1/teams/:id/invitations
func (h *TeamHandler) CreateInvitation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req service.CreateTeamInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request parameters")
		return
	}
	created, err := h.teamService.CreateInvitation(c.Request.Context(), teamID, userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, created)
}

// RevokeInvitation handles DELETE /api/v1/teams/:id/invitations/:invite_id
func (h *TeamHandler) RevokeInvitation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	inviteID, ok := parseTeamPathID(c, "invite_id")
	if !ok {
		return
	}
	if err := h.teamService.RevokeInvitation(c.Request.Context(), teamID, userID, inviteID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Invitation revoked"})
}

// ListMyInvitations handles GET /api/v1/teams/invitations/mine
func (h *TeamHandler) ListMyInvitations(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	items, err := h.teamService.ListMyInvitations(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}

// GetInvitationPreview handles GET /api/v1/teams/invitations/preview?token=...
func (h *TeamHandler) GetInvitationPreview(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c == nil || c.Request == nil {
		return
	}
	authMethod := strings.TrimSpace(c.GetString("auth_method"))
	if authMethod != "" && authMethod != service.AuditAuthMethodJWT && authMethod != service.AuditAuthMethodPasskey {
		response.ErrorFrom(c, infraerrors.Forbidden(
			"PERSONAL_API_KEY_FORBIDDEN",
			"Personal API key cannot access team endpoints",
		))
		return
	}
	if h == nil || h.teamService == nil {
		response.ErrorFrom(c, service.ErrServiceUnavailable)
		return
	}
	var viewerUserID int64
	if subject, ok := middleware2.GetAuthSubjectFromContext(c); ok && subject.UserID > 0 {
		viewerUserID = subject.UserID
	}
	c.Header("Referrer-Policy", "no-referrer")
	var req acceptInvitationRequest
	if !bindTeamMutation(c, &req) {
		return
	}
	token := strings.TrimSpace(req.Token)
	if len(token) < 20 || len(token) > 160 {
		response.BadRequest(c, "Invitation token is required")
		return
	}
	preview, err := h.teamService.GetInvitationPreview(c.Request.Context(), token, viewerUserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, preview)
}

type acceptInvitationRequest struct {
	Token string `json:"token" binding:"required"`
}

// AcceptInvitation handles POST /api/v1/teams/invitations/accept
func (h *TeamHandler) AcceptInvitation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	var req acceptInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invitation token is required")
		return
	}
	member, err := h.teamService.AcceptInvitationByToken(c.Request.Context(), req.Token, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, member)
}

// AcceptInvitationByID handles POST /api/v1/teams/invitations/:invite_id/accept
func (h *TeamHandler) AcceptInvitationByID(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	inviteID, ok := parseTeamPathID(c, "invite_id")
	if !ok {
		return
	}
	member, err := h.teamService.AcceptInvitationByID(c.Request.Context(), inviteID, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, member)
}

// DeclineInvitation handles POST /api/v1/teams/invitations/:invite_id/decline
func (h *TeamHandler) DeclineInvitation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	inviteID, ok := parseTeamPathID(c, "invite_id")
	if !ok {
		return
	}
	if err := h.teamService.DeclineInvitation(c.Request.Context(), inviteID, userID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Invitation declined"})
}

func parseTeamUsageDates(c *gin.Context) (time.Time, time.Time, bool) {
	var startDate, endDate time.Time
	if raw := strings.TrimSpace(c.Query("start_date")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			response.BadRequest(c, "Invalid start_date; expected YYYY-MM-DD")
			return time.Time{}, time.Time{}, false
		}
		startDate = parsed
	}
	if raw := strings.TrimSpace(c.Query("end_date")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			response.BadRequest(c, "Invalid end_date; expected YYYY-MM-DD")
			return time.Time{}, time.Time{}, false
		}
		endDate = parsed
	}
	return startDate, endDate, true
}

func parseTeamUsageUser(c *gin.Context) (*int64, bool) {
	raw := strings.TrimSpace(c.Query("user_id"))
	if raw == "" {
		return nil, true
	}
	userID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || userID <= 0 {
		response.BadRequest(c, "Invalid user_id")
		return nil, false
	}
	return &userID, true
}

// GetTeamUsageSummary handles GET /api/v1/teams/:id/usage/summary
func (h *TeamHandler) GetTeamUsageSummary(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	startDate, endDate, ok := parseTeamUsageDates(c)
	if !ok {
		return
	}
	filterUserID, ok := parseTeamUsageUser(c)
	if !ok {
		return
	}
	summary, err := h.teamService.GetTeamUsageSummary(c.Request.Context(), teamID, userID, startDate, endDate, filterUserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summary)
}

// GetTeamMemberUsageBreakdown handles GET /api/v1/teams/:id/usage/members
func (h *TeamHandler) GetTeamMemberUsageBreakdown(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	startDate, endDate, ok := parseTeamUsageDates(c)
	if !ok {
		return
	}
	items, err := h.teamService.GetTeamMemberUsageBreakdown(c.Request.Context(), teamID, userID, startDate, endDate)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}

// GetTeamUsage handles GET /api/v1/teams/:id/usage
func (h *TeamHandler) GetTeamUsage(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	if h.teamService == nil || h.usageService == nil {
		response.InternalError(c, "Usage service unavailable")
		return
	}

	requestedUserID, ok := parseTeamUsageUser(c)
	if !ok {
		return
	}
	onlyUserID, err := h.teamService.ResolveTeamUsageFilter(c.Request.Context(), teamID, userID, requestedUserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	var filterUserID int64
	if onlyUserID != nil {
		filterUserID = *onlyUserID
	}

	var apiKeyID int64
	if rawKeyID := strings.TrimSpace(c.Query("api_key_id")); rawKeyID != "" {
		kid, err := strconv.ParseInt(rawKeyID, 10, 64)
		if err != nil || kid <= 0 {
			response.BadRequest(c, "Invalid api_key_id")
			return
		}
		apiKeyID = kid
	}

	var groupID int64
	if rawGroupID := strings.TrimSpace(c.Query("group_id")); rawGroupID != "" {
		gid, err := strconv.ParseInt(rawGroupID, 10, 64)
		if err != nil || gid <= 0 {
			response.BadRequest(c, "Invalid group_id")
			return
		}
		groupID = gid
	}

	var requestType *int16
	var stream *bool
	if rtStr := strings.TrimSpace(c.Query("request_type")); rtStr != "" {
		parsed, err := service.ParseUsageRequestType(rtStr)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		val := int16(parsed)
		requestType = &val
	} else if streamStr := strings.TrimSpace(c.Query("stream")); streamStr != "" {
		val, err := strconv.ParseBool(streamStr)
		if err != nil {
			response.BadRequest(c, "Invalid stream value, use true or false")
			return
		}
		stream = &val
	}

	userTZ := strings.TrimSpace(c.Query("timezone"))
	var startPtr, endPtr *time.Time
	if s := strings.TrimSpace(c.Query("start_date")); s != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", s, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid start_date format, use YYYY-MM-DD")
			return
		}
		startPtr = &t
	}
	if e := strings.TrimSpace(c.Query("end_date")); e != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", e, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid end_date format, use YYYY-MM-DD")
			return
		}
		end := t.AddDate(0, 0, 1)
		endPtr = &end
	}

	page, pageSize := response.ParsePagination(c)
	sortBy := strings.ToLower(strings.TrimSpace(c.DefaultQuery("sort_by", "created_at")))
	if sortBy != "created_at" && sortBy != "model" {
		sortBy = "created_at"
	}
	params := pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    sortBy,
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}

	filters := usagestats.UsageLogFilters{
		TeamID:            teamID,
		UserID:            filterUserID,
		APIKeyID:          apiKeyID,
		GroupID:           groupID,
		RequestID:         strings.TrimSpace(c.Query("request_id")),
		Model:             strings.TrimSpace(c.Query("model")),
		ModelFilterSource: usagestats.ModelSourceRequested,
		RequestType:       requestType,
		Stream:            stream,
		StartTime:         startPtr,
		EndTime:           endPtr,
	}

	records, result, err := h.usageService.ListWithFilters(c.Request.Context(), params, filters)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]dto.UsageLog, 0, len(records))
	for i := range records {
		out = append(out, *dto.UsageLogFromService(&records[i]))
	}
	response.Paginated(c, out, result.Total, page, pageSize)
}
