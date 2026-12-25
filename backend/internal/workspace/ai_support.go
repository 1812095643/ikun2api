package workspace

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type seatSettings struct {
	Enabled  bool   `json:"enabled"`
	Agent    string `json:"agent_id"`
	Auto     bool   `json:"auto_reply_enabled"`
	Mode     string `json:"admin_identity_mode"`
	Team     string `json:"team_name"`
	Revision int64  `json:"revision"`
}
type seatProfile struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

func (h *Handler) ConfigureAISupport(r *adminassistant.Runtime) {
	h.assistant = r
	if r != nil {
		r.ConfigureTicketSender(h.sendAssistantTicket)
		r.ConfigureLotteryReview(h.reviewAssistantLottery)
	}
}

func (h *Handler) supportAdmin(c *gin.Context) (actor, bool) {
	if !c.GetBool("workspace_admin") {
		fail(c, notFound())
		return actor{}, false
	}
	a, err := h.identity(c)
	if err != nil {
		fail(c, err)
		return actor{}, false
	}
	return a, true
}

func (h *Handler) GetAISupportSettings(c *gin.Context) {
	a, ok := h.supportAdmin(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var v seatSettings
	var owner int64
	err := h.db.QueryRowContext(ctx, `SELECT enabled,agent_id,auto_reply_enabled,admin_identity_mode,team_name,revision,COALESCE(config_owner_id,0)
 FROM workspace_ai_support_settings WHERE singleton`).Scan(&v.Enabled, &v.Agent, &v.Auto, &v.Mode, &v.Team, &v.Revision, &owner)
	if err != nil {
		fail(c, err)
		return
	}
	profiles := map[string]seatProfile{}
	for _, id := range []string{adminassistant.Meijiaoyang, adminassistant.Zhengxiatou} {
		name, ready := h.assistant.SupportProfile(ctx, a.ID, id)
		profiles[id] = seatProfile{name, ready}
	}
	assigned := profiles[v.Agent]
	if v.Enabled && owner != a.ID {
		assigned.Name, assigned.Ready = h.assistant.SupportProfile(ctx, owner, v.Agent)
	}
	response.Success(c, struct {
		seatSettings
		Profiles   map[string]seatProfile `json:"profiles"`
		Assigned   seatProfile            `json:"assigned"`
		OtherOwner bool                   `json:"other_owner"`
		Ready      bool                   `json:"runtime_ready"`
	}{v, profiles, assigned, v.Enabled && owner != a.ID, h.assistant.CanRun()})
}

func (h *Handler) SaveAISupportSettings(c *gin.Context) {
	a, ok := h.supportAdmin(c)
	if !ok {
		return
	}
	var v seatSettings
	if err := body(c, &v, 4096); err != nil {
		fail(c, err)
		return
	}
	v.Team = strings.TrimSpace(v.Team)
	if v.Agent != adminassistant.Meijiaoyang && v.Agent != adminassistant.Zhengxiatou ||
		!supportText(v.Team, 96, false) || (v.Mode != "team" && v.Mode != "account") || v.Auto && !v.Enabled || v.Revision < 1 {
		fail(c, badRequest("请核对坐席、回复方式和客服名称。"))
		return
	}
	ctx := c.Request.Context()
	if v.Enabled {
		if _, valid := h.assistant.SupportProfile(ctx, a.ID, v.Agent); !valid {
			fail(c, &requestError{409, "请先启用 AI 助理，并为所选坐席配置可用模型。"})
			return
		}
	}
	res, err := h.db.ExecContext(ctx, `UPDATE workspace_ai_support_settings SET enabled=$1,agent_id=$2,auto_reply_enabled=$3,
 admin_identity_mode=$4,team_name=$5,config_owner_id=CASE WHEN $1 THEN $6::bigint ELSE NULL END,
 revision=revision+1,updated_by=$6,updated_at=NOW() WHERE singleton AND revision=$7`,
		v.Enabled, v.Agent, v.Auto, v.Mode, v.Team, a.ID, v.Revision)
	supportChanged(c, res, err)
}

func (h *Handler) SetTicketTakeover(c *gin.Context) {
	if _, ok := h.supportAdmin(c); !ok {
		return
	}
	id, err := positiveID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var input struct {
		Human    *bool `json:"human_takeover"`
		Revision int64 `json:"support_revision"`
	}
	if err = body(c, &input, 1024); err != nil {
		fail(c, err)
		return
	}
	if input.Human == nil || input.Revision < 1 {
		fail(c, badRequest("请刷新工单再选择接待方式。"))
		return
	}
	res, err := h.db.ExecContext(c.Request.Context(), `UPDATE workspace_tickets SET human_takeover=$2,support_revision=support_revision+1,
 updated_at=clock_timestamp() WHERE id=$1 AND support_revision=$3 AND status NOT IN ('resolved','closed')`, id, *input.Human, input.Revision)
	if err == nil {
		if n, _ := res.RowsAffected(); n == 1 {
			h.assistant.ForgetTicket(c.Request.Context(), id, input.Revision+1)
		}
	}
	supportChanged(c, res, err)
}

func supportChanged(c *gin.Context, res sql.Result, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		fail(c, err)
		return
	}
	if n != 1 {
		fail(c, &requestError{409, "内容或状态已变化，请刷新后重新核对。"})
		return
	}
	response.Success(c, gin.H{"saved": true})
}

type knowledgeEdit struct {
	Title    string `json:"title"`
	Keywords string `json:"keywords"`
	Content  string `json:"content"`
	Revision int64  `json:"revision"`
	Auto     bool   `json:"auto_reply_allowed"`
}
type knowledgeEntry struct {
	knowledgeEdit
	ID      string    `json:"id"`
	Status  string    `json:"status"`
	Updated time.Time `json:"updated_at"`
}

func supportText(s string, limit int, empty bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0) && (empty || strings.TrimSpace(s) != "")
}

func (h *Handler) ListAISupportKnowledge(c *gin.Context) {
	if _, ok := h.supportAdmin(c); !ok {
		return
	}
	search := strings.TrimSpace(c.Query("search"))
	if !supportText(search, 160, true) {
		fail(c, badRequest("搜索内容最多 160 字。"))
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT id,title,keywords,content,status,auto_reply_allowed,revision,updated_at FROM workspace_ai_support_knowledge
 WHERE $1='' OR strpos(lower(title||' '||keywords||' '||content),lower($1))>0 ORDER BY updated_at DESC,id LIMIT 200`, search)
	if err != nil {
		fail(c, err)
		return
	}
	defer rows.Close()
	items := []knowledgeEntry{}
	for rows.Next() {
		var v knowledgeEntry
		if err = rows.Scan(&v.ID, &v.Title, &v.Keywords, &v.Content, &v.Status, &v.Auto, &v.Revision, &v.Updated); err != nil {
			fail(c, err)
			return
		}
		items = append(items, v)
	}
	if err = rows.Err(); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}

func (h *Handler) SaveAISupportKnowledge(c *gin.Context) {
	a, ok := h.supportAdmin(c)
	if !ok {
		return
	}
	var v knowledgeEdit
	if err := body(c, &v, 24<<10); err != nil {
		fail(c, err)
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	v.Keywords = adminassistant.NormalizeKeywords(v.Keywords)
	v.Content = strings.TrimSpace(v.Content)
	if !supportText(v.Title, 160, false) || !supportText(v.Keywords, 512, true) || !supportText(v.Content, 3000, false) || v.Auto {
		fail(c, badRequest("请检查标题、关键词和正文。新内容须先保存为草稿。"))
		return
	}
	ctx := c.Request.Context()
	if id := c.Param("knowledge"); id != "" {
		if _, err := uuid.Parse(id); err != nil || v.Revision < 1 {
			fail(c, badRequest("请刷新知识条目后重新编辑。"))
			return
		}
		result, err := h.db.ExecContext(ctx, `UPDATE workspace_ai_support_knowledge SET title=$2,keywords=$3,content=$4,status='draft',
    auto_reply_allowed=FALSE,revision=revision+1,updated_by=$5,updated_at=NOW() WHERE id=$1 AND revision=$6`,
			id, v.Title, v.Keywords, v.Content, a.ID, v.Revision)
		supportChanged(c, result, err)
		return
	}
	// 固定槽位约束总量；串行分配并重用已删除的空位。
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		fail(c, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE workspace_ai_support_knowledge IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		fail(c, err)
		return
	}
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO workspace_ai_support_knowledge(slot,title,keywords,content,created_by,updated_by)
 SELECT i,$1,$2,$3,$4,$4 FROM generate_series(1,200) AS i WHERE NOT EXISTS
 (SELECT 1 FROM workspace_ai_support_knowledge WHERE slot=i) ORDER BY i LIMIT 1 RETURNING id`,
		v.Title, v.Keywords, v.Content, a.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, &requestError{409, "知识库已满 200 条，请先整理不再需要的草稿。"})
		return
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"id": id, "status": "draft"})
}

func (h *Handler) PublishAISupportKnowledge(c *gin.Context) { h.changeKnowledge(c, "published") }
func (h *Handler) RetractAISupportKnowledge(c *gin.Context) { h.changeKnowledge(c, "draft") }
func (h *Handler) DeleteAISupportKnowledge(c *gin.Context)  { h.changeKnowledge(c, "delete") }

func (h *Handler) changeKnowledge(c *gin.Context, status string) {
	a, ok := h.supportAdmin(c)
	if !ok {
		return
	}
	id := c.Param("knowledge")
	if _, err := uuid.Parse(id); err != nil {
		fail(c, badRequest("请检查知识编号。"))
		return
	}
	var input struct {
		Revision int64 `json:"revision"`
		Auto     bool  `json:"auto_reply_allowed"`
	}
	if err := body(c, &input, 1024); err != nil {
		fail(c, err)
		return
	}
	if input.Revision < 1 || input.Auto && status != "published" {
		fail(c, badRequest("请刷新知识后重新核对。"))
		return
	}
	ctx := c.Request.Context()
	if status == "delete" {
		res, err := h.db.ExecContext(ctx, "DELETE FROM workspace_ai_support_knowledge WHERE id=$1 AND revision=$2 AND status='draft'", id, input.Revision)
		supportChanged(c, res, err)
		return
	}
	if input.Auto {
		var title, keywords, content string
		err := h.db.QueryRowContext(ctx, "SELECT title,keywords,content FROM workspace_ai_support_knowledge WHERE id=$1 AND revision=$2", id, input.Revision).Scan(&title, &keywords, &content)
		if err != nil {
			fail(c, err)
			return
		}
		if !adminassistant.SafeAutomaticKnowledge(title, keywords, content) {
			fail(c, badRequest("每个关键词或问法至少需要两个字。含资金争议、账号操作、凭据、链接或个人信息的内容请改为仅供审稿。"))
			return
		}
	}
	previous := "draft"
	if status == "draft" {
		previous = "published"
	}
	res, err := h.db.ExecContext(ctx, `UPDATE workspace_ai_support_knowledge SET status=$2,auto_reply_allowed=$3,
 revision=revision+1,updated_by=$4,updated_at=NOW() WHERE id=$1 AND revision=$5 AND status=$6`, id, status, input.Auto, a.ID, input.Revision, previous)
	supportChanged(c, res, err)
}

func (h *Handler) queueTicket(ctx context.Context, ticket, source int64) {
	if !h.assistant.CanRun() {
		return
	}
	// 仅在用户消息事务提交后尝试入队。队列/存储不可用时原工单仍由管理员处理。
	c, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_ = h.assistant.QueueTicket(c, ticket, source, true)
}
