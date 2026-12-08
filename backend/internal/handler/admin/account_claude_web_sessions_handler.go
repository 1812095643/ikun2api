package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/adminaccess"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *AccountHandler) SetClaudeWebSessions(sessions *service.ClaudeWebService) {
	h.claudeWebSessions = sessions
}

func (h *AccountHandler) claudeWebSessionAccount(c *gin.Context) (*service.Account, bool) {
	// 会话可能跨账号所属的多个分组，不向仅能访问其中一组的密钥开放。
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "当前密钥无权管理 Web 会话")
		return nil, false
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "请选择有效的 Web 账号")
		return nil, false
	}
	account, err := h.adminService.GetAccount(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return nil, false
	}
	return account, true
}

func (h *AccountHandler) ListClaudeWebSessions(c *gin.Context) {
	account, ok := h.claudeWebSessionAccount(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	items, total, err := h.claudeWebSessions.ListAccountSessions(c.Request.Context(), account, c.Query("search"), c.Query("state"), size, (page-1)*size)
	if response.ErrorFrom(c, err) {
		return
	}
	data := struct {
		response.PaginatedData
		IdleCleanup *service.ClaudeWebIdlePolicy `json:"idle_cleanup,omitempty"`
	}{PaginatedData: response.NewPaginatedData(items, total, page, size)}
	// 策略读取失败时仍可管理会话，但不把未知状态显示成“已启用”。
	if policy, err := h.claudeWebSessions.IdleSessionPolicy(c.Request.Context()); err == nil {
		data.IdleCleanup = &policy
	}
	response.Success(c, data)
}

func (h *AccountHandler) ListClaudeWebSessionTurns(c *gin.Context) {
	account, ok := h.claudeWebSessionAccount(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("session_id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "请从列表选择一条 Web 会话")
		return
	}
	page, size := response.ParsePagination(c)
	items, total, err := h.claudeWebSessions.ListAccountSessionTurns(c.Request.Context(), account, id, size, (page-1)*size)
	if !response.ErrorFrom(c, err) {
		response.Paginated(c, items, total, page, size)
	}
}

func (h *AccountHandler) UpdateClaudeWebSessions(c *gin.Context) {
	account, ok := h.claudeWebSessionAccount(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12*1024)
	var req struct {
		Action string   `json:"action" binding:"required,oneof=verify close"`
		IDs    []string `json:"ids" binding:"required,min=1"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.IDs) > service.ClaudeWebSessionBatchLimit {
		response.BadRequest(c, "请选择会话和操作，每批最多 100 条")
		return
	}
	ids := make([]uuid.UUID, len(req.IDs))
	for i, raw := range req.IDs {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			response.BadRequest(c, "会话编号有误，请刷新列表后重试")
			return
		}
		ids[i] = id
	}
	results, err := h.claudeWebSessions.UpdateAccountSessions(c.Request.Context(), account, req.Action, ids)
	if response.ErrorFrom(c, err) {
		return
	}
	if req.Action == "close" && h.sessionLimitCache != nil {
		// 结束会话后立即让出会话槽；缓存故障时仍可由原空闲超时回收。
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 2*time.Second)
		defer cancel()
		for _, result := range results {
			if result.Status == "updated" || result.Status == "closed" {
				_ = h.sessionLimitCache.UnregisterSession(ctx, account.ID, "claude-web:"+result.ID)
			}
		}
	}
	response.Success(c, results)
}
