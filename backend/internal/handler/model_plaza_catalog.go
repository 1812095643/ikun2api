package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

// 以下接口只挂载在受管理员认证、合规和审计中间件保护的渠道管理路由。
func (h *ModelPlazaHandler) ListMetadata(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	items, err := h.plazaService.ListModelMetadata(c.Request.Context(), h.workspaceModelIDs)
	if !response.ErrorFrom(c, err) {
		response.Success(c, items)
	}
}

func (h *ModelPlazaHandler) SaveMetadata(c *gin.Context) {
	var req struct {
		Name     string                     `json:"name"`
		Revision string                     `json:"revision"`
		Metadata service.PlazaModelMetadata `json:"metadata"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "请检查模型资料的字段和数值格式")
		return
	}
	if err := h.plazaService.SaveModelMetadata(c.Request.Context(), req.Name, req.Revision, req.Metadata); !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"saved": true})
	}
}

func (h *ModelPlazaHandler) ResetMetadata(c *gin.Context) {
	err := h.plazaService.ResetModelMetadata(c.Request.Context(), c.Query("name"), c.Query("revision"))
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"deleted": true})
	}
}
