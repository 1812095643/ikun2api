package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

// 以下接口只挂载在受管理员认证、合规和审计中间件保护的渠道管理路由。
func (h *ModelPlazaHandler) ListMetadata(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	items, err := h.plazaService.ListModelMetadata(c.Request.Context(), h.workspaceModelIDs)
	if response.ErrorFrom(c, err) {
		return
	}
	if model := strings.TrimSpace(c.Query("model")); model != "" {
		for _, item := range items {
			if strings.EqualFold(item.Name, model) {
				response.Success(c, []service.ModelMetadataItem{item})
				return
			}
		}
		response.Success(c, []service.ModelMetadataItem{})
		return
	}
	// 页面仍取原列表；工具在进入限长的内部响应之前筛选、分页，避免截断模型目录。
	if c.GetString("auth_method") == "ai_assistant" {
		page, size := response.ParsePagination(c)
		size = min(size, 10)
		keyword := strings.ToLower(strings.TrimSpace(c.Query("search")))
		source, priceSource := c.Query("source"), c.Query("pricing_source")
		selected := items[:0]
		for _, item := range items {
			if (source == "" || source == item.Source) && (priceSource == "" || priceSource == item.Pricing.Source) && strings.Contains(strings.ToLower(item.Name), keyword) {
				item.Groups = nil
				item.Metadata = nil
				selected = append(selected, item)
			}
		}
		start := min((page-1)*size, len(selected))
		response.Paginated(c, selected[start:min(start+size, len(selected))], int64(len(selected)), page, size)
		return
	}
	response.Success(c, items)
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

func (h *ModelPlazaHandler) SaveCatalogPrice(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	method := c.GetString("auth_method")
	agentStepUp := adminassistant.ApprovedCatalogPrice(c)
	if !ok || subject.UserID <= 0 || method != "jwt" && !agentStepUp {
		response.Forbidden(c, "请使用管理员账号登录后修改系统默认定价")
		return
	}
	var req service.CatalogPriceChange
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "请检查模型价格和资料的数值格式")
		return
	}
	if err := h.plazaService.SaveCatalogPrice(c.Request.Context(), subject.UserID, req); !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"saved": true})
	}
}
