package admin

import (
	"strconv"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) SetClaudeCodeFlagsService(s *service.ClaudeCodeFlagsService) {
	h.claudeCodeFlags = s
}

func (h *AccountHandler) ClaudeCodeFlags(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	if h.claudeCodeFlags == nil {
		response.Error(c, 503, "Claude Code flags service unavailable")
		return
	}
	result, err := h.claudeCodeFlags.Query(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// UpdateClaudeCodeMonitor 只修改这个账号的观察开关，不改变调度和授权。
func (h *AccountHandler) UpdateClaudeCodeMonitor(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err != nil || id <= 0 || c.ShouldBindJSON(&input) != nil || input.Enabled == nil {
		response.BadRequest(c, "请指定账号及观察开关")
		return
	}
	if err := h.claudeCodeFlags.SetMonitoring(c.Request.Context(), id, *input.Enabled); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"enabled": *input.Enabled})
}
