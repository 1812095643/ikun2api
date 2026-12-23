package admin

import (
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GroupHandler) GetKeyRecommendations(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.rejectUnsupportedSimpleModeOperation(c, "advanced") {
			return
		}
		items, err := settings.GetKeyGroupRecommendations(c.Request.Context())
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		response.Success(c, items)
	}
}

func (h *GroupHandler) UpdateKeyRecommendations(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.rejectUnsupportedSimpleModeOperation(c, "advanced") {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var input struct {
			Items []service.KeyGroupRecommendation `json:"items" binding:"required"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			response.BadRequest(c, "请检查推荐标签内容和分组选择")
			return
		}
		ctx := c.Request.Context()
		groups, err := h.adminService.GetAllGroupsIncludingInactive(ctx)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if err = settings.SetKeyGroupRecommendations(ctx, input.Items, groups); err != nil {
			response.ErrorFrom(c, err)
			return
		}
		response.Success(c, input.Items)
	}
}
