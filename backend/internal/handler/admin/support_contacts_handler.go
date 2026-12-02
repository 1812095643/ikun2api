package admin

import (
	"errors"
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) UpdateSupportContacts(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 3*1024*1024)
	var req struct {
		Contacts *[]service.SupportContact `json:"contacts"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			response.Error(c, http.StatusRequestEntityTooLarge, "二维码总大小不能超过 2 MB")
		} else {
			response.BadRequest(c, "无法读取联系方式，请检查后再保存")
		}
		return
	}
	if req.Contacts == nil {
		response.BadRequest(c, "请提供联系方式列表")
		return
	}
	contacts, err := h.settingService.SetSupportContacts(c.Request.Context(), *req.Contacts)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, contacts)
}
