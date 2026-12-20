package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
)

type InvoiceHandler struct{ service *service.InvoiceService }

func NewInvoiceHandler(s *service.InvoiceService) *InvoiceHandler { return &InvoiceHandler{service: s} }

func requireInvoiceUser(c *gin.Context) (int64, bool) {
	u, ok := requireAuth(c)
	if !ok {
		return 0, false
	}
	method := c.GetString("auth_method")
	if method != "" && method != service.AuditAuthMethodJWT && method != service.AuditAuthMethodPasskey {
		response.ErrorFrom(c, infraerrors.Forbidden("PERSONAL_API_KEY_FORBIDDEN", "请登录后管理发票信息"))
		return 0, false
	}
	return u.UserID, u.UserID > 0
}

func invoiceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "发票记录编号不正确")
		return 0, false
	}
	return id, true
}

func bindInvoiceInput(c *gin.Context, input any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24<<10)
	if err := c.ShouldBindJSON(input); err != nil {
		response.BadRequest(c, "请检查表单内容")
		return false
	}
	return true
}

func invoiceReply(c *gin.Context, value any, err error) {
	if !response.ErrorFrom(c, err) {
		response.Success(c, value)
	}
}

func (h *InvoiceHandler) Headers(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	v, err := h.service.Headers(c.Request.Context(), user)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) SaveHeader(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	var id int64
	if c.Param("id") != "" {
		id, ok = invoiceID(c)
		if !ok {
			return
		}
	}
	var input service.InvoiceSavedHeader
	if !bindInvoiceInput(c, &input) {
		return
	}
	invoiceReply(c, nil, h.service.SaveHeader(c.Request.Context(), user, id, input))
}

func (h *InvoiceHandler) DeleteHeader(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	invoiceReply(c, nil, h.service.DeleteHeader(c.Request.Context(), user, id))
}

func (h *InvoiceHandler) Create(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	var input service.InvoiceApplication
	if !bindInvoiceInput(c, &input) {
		return
	}
	v, err := h.service.Create(c.Request.Context(), user, input)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) List(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var user int64
		if !admin {
			var ok bool
			user, ok = requireInvoiceUser(c)
			if !ok {
				return
			}
		}
		p, size := response.ParsePagination(c)
		order, _ := strconv.ParseInt(c.Query("order_id"), 10, 64)
		feeOrder, _ := strconv.ParseInt(c.Query("fee_order"), 10, 64)
		list, total, err := h.service.List(c.Request.Context(), user, c.Query("status"), order, feeOrder, (p-1)*size, size, service.InvoiceListFilter{Search: c.Query("search"), From: c.Query("from"), To: c.Query("to")})
		if !response.ErrorFrom(c, err) {
			response.Paginated(c, list, int64(total), p, size)
		}
	}
}

func (h *InvoiceHandler) Detail(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var user int64
		if !admin {
			var ok bool
			user, ok = requireInvoiceUser(c)
			if !ok {
				return
			}
		}
		id, ok := invoiceID(c)
		if !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		if admin {
			v, err := h.service.GetAdminDetail(c.Request.Context(), id)
			invoiceReply(c, v, err)
			return
		}
		v, err := h.service.Get(c.Request.Context(), user, id)
		invoiceReply(c, v, err)
	}
}

type invoiceRevisionRequest struct {
	Version int    `json:"version"`
	Note    string `json:"note"`
	Email   string `json:"email"`
	Amount  string `json:"amount"`
}

func (h *InvoiceHandler) Revision(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var b invoiceRevisionRequest
	if !bindInvoiceInput(c, &b) {
		return
	}
	v, err := h.service.RequestRevision(c.Request.Context(), user, id, b.Version, b.Note, b.Email, b.Amount)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) Confirm(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var b invoiceRevisionRequest
	if !bindInvoiceInput(c, &b) {
		return
	}
	v, err := h.service.Confirm(c.Request.Context(), user, id, b.Version)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) PayBalance(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var input service.InvoiceBalancePaymentInput
	if !bindInvoiceInput(c, &input) {
		return
	}
	v, err := h.service.PayBalance(c.Request.Context(), user, id, input)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) Resend(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	v, err := h.service.Resend(c.Request.Context(), user, id)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) GetTemplate(c *gin.Context) {
	v, err := h.service.Template(c.Request.Context())
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) SaveTemplate(c *gin.Context) {
	var input service.InvoiceTemplate
	if !bindInvoiceInput(c, &input) {
		return
	}
	invoiceReply(c, nil, h.service.SaveTemplate(c.Request.Context(), input))
}

func (h *InvoiceHandler) Review(c *gin.Context) {
	actor, ok := requireAuth(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var input service.InvoiceApproval
	if !bindInvoiceInput(c, &input) {
		return
	}
	v, err := h.service.Review(c.Request.Context(), actor.UserID, id, input)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) Reject(c *gin.Context) {
	actor, ok := requireAuth(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var input invoiceRevisionRequest
	if !bindInvoiceInput(c, &input) {
		return
	}
	v, err := h.service.Reject(c.Request.Context(), actor.UserID, id, input.Version, input.Note)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) Upload(c *gin.Context) {
	actor, ok := requireAuth(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.InvoiceMaxFileSize+(16<<10))
	kind, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if kind != "multipart/form-data" {
		response.BadRequest(c, "请选择要上传的发票附件")
		return
	}
	multipart, err := c.Request.MultipartReader()
	if err != nil {
		response.BadRequest(c, "请检查附件格式")
		return
	}
	var data []byte
	var number string
	for i := 0; i < 3; i++ {
		p, err := multipart.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			response.BadRequest(c, "请检查附件大小及格式")
			return
		}
		switch p.FormName() {
		case "number":
			if number != "" {
				response.BadRequest(c, "请填写一个发票号码")
				return
			}
			value, e := io.ReadAll(io.LimitReader(p, 257))
			if e != nil || len(value) > 256 {
				response.BadRequest(c, "请检查发票号码")
				return
			}
			number = string(value)
		case "file":
			if data != nil {
				response.BadRequest(c, "每次上传一个发票附件")
				return
			}
			data, err = io.ReadAll(io.LimitReader(p, service.InvoiceMaxFileSize+1))
			if err != nil || len(data) > service.InvoiceMaxFileSize {
				response.BadRequest(c, "请选择不超过 8 MB 的发票附件")
				return
			}
		default:
			response.BadRequest(c, "请检查发票附件表单")
			return
		}
		_ = p.Close()
	}
	v, err := h.service.Upload(c.Request.Context(), actor.UserID, id, number, data)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) EligibleOrders(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	only, _ := strconv.ParseInt(c.Query("order_id"), 10, 64)
	v, err := h.service.EligibleOrders(c.Request.Context(), user, c.Query("currency"), before, only)
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) BillingOrders(c *gin.Context) {
	user, ok := requireInvoiceUser(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	result, err := h.service.BillingOrders(c.Request.Context(), user, service.BillingOrderQuery{
		Source: c.Query("source"), Status: c.Query("status"), Search: c.Query("search"), Page: page, PageSize: pageSize,
	})
	invoiceReply(c, result, err)
}
func (h *InvoiceHandler) Stats(c *gin.Context) {
	v, err := h.service.Stats(c.Request.Context())
	invoiceReply(c, v, err)
}

func (h *InvoiceHandler) RemoveRejected(c *gin.Context) {
	actor, ok := requireAuth(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var b invoiceRevisionRequest
	if !bindInvoiceInput(c, &b) {
		return
	}
	invoiceReply(c, nil, h.service.RemoveRejected(c.Request.Context(), actor.UserID, id, b.Version))
}
