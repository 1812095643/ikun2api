package admin

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

type businessSelfUseKey struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	OwnerUserID   int64      `json:"owner_user_id"`
	OwnerEmail    string     `json:"owner_email"`
	OwnerUsername string     `json:"owner_username"`
	SelfUse       bool       `json:"self_use"`
	EffectiveAt   *time.Time `json:"effective_at"`
}

func (h *BusinessReportHandler) SelfUseKeys(c *gin.Context) {
	page, size := response.ParsePagination(c)
	size = min(size, 100)
	search, state := strings.TrimSpace(c.Query("search")), c.Query("state")
	if utf8.RuneCountInString(search) > 320 || (state != "" && state != "self_use" && state != "revenue") {
		response.BadRequest(c, "请检查搜索词或收入状态")
		return
	}
	const source = `
		FROM api_keys k
		JOIN users u ON u.id=k.user_id AND u.deleted_at IS NULL
		LEFT JOIN business_self_use_api_keys marked ON marked.api_key_id=k.id
			AND marked.owner_user_id=k.user_id AND marked.effective_until IS NULL
		WHERE k.team_id IS NULL AND k.deleted_at IS NULL
			AND ($1 = '' OR STRPOS(LOWER(CONCAT_WS(' ', u.email, u.username, k.name)), LOWER($1)) > 0)
			AND CASE $2 WHEN 'self_use' THEN marked.id IS NOT NULL WHEN 'revenue' THEN marked.id IS NULL ELSE TRUE END`
	ctx := c.Request.Context()
	var total int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*)`+source, search, state).Scan(&total); err != nil {
		businessReportError(c, err)
		return
	}
	rows, err := h.db.QueryContext(ctx, `
		SELECT k.id, k.name, k.status, k.created_at, u.id, u.email, COALESCE(u.username, ''), (marked.id IS NOT NULL), marked.effective_from`+source+`
		ORDER BY (marked.id IS NOT NULL) DESC, k.created_at DESC, k.id DESC LIMIT $3 OFFSET $4`, search, state, size, int64(page-1)*int64(size))
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()
	items := make([]businessSelfUseKey, 0)
	for rows.Next() {
		var key businessSelfUseKey
		if err := rows.Scan(&key.ID, &key.Name, &key.Status, &key.CreatedAt, &key.OwnerUserID,
			&key.OwnerEmail, &key.OwnerUsername, &key.SelfUse, &key.EffectiveAt); err != nil {
			businessReportError(c, err)
			return
		}
		items = append(items, key)
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	response.Paginated(c, items, total, page, size)
}

func (h *BusinessReportHandler) UpdateSelfUseKeys(c *gin.Context) {
	var input struct {
		KeyIDs      []int64 `json:"key_ids"`
		SelfUse     *bool   `json:"self_use"`
		EffectiveAt string  `json:"effective_at"`
		Timezone    string  `json:"timezone"`
	}
	if c.ShouldBindJSON(&input) != nil || input.SelfUse == nil || len(input.KeyIDs) == 0 || len(input.KeyIDs) > 500 {
		response.BadRequest(c, "请选择 1 到 500 个 Key")
		return
	}
	if slices.ContainsFunc(input.KeyIDs, func(id int64) bool { return id <= 0 }) {
		response.BadRequest(c, "Key 编号不正确")
		return
	}
	ids := normalizeInt64IDList(input.KeyIDs)
	actor, _ := businessReportAdminID(c)
	now := time.Now().Truncate(time.Microsecond)
	from := now
	if *input.SelfUse {
		loc, err := businessLocation(input.Timezone)
		if err != nil {
			response.BadRequest(c, "时区不正确")
			return
		}
		day := input.EffectiveAt
		if day == "" {
			day = now.In(loc).Format(businessDateLayout)
		}
		from, err = time.ParseInLocation(businessDateLayout, day, loc)
		if err != nil || from.After(now) || from.Year() < 1900 {
			response.BadRequest(c, "生效日期不能晚于今天")
			return
		}
	}
	ctx := c.Request.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer tx.Rollback()
	// 锁住整批个人 Key；任一 Key 不可管理时整批不写入。归属由数据库读取，操作人单独记录。
	rows, err := tx.QueryContext(ctx, `SELECT k.id FROM api_keys k JOIN users u ON u.id=k.user_id AND u.deleted_at IS NULL
		WHERE k.id=ANY($1) AND k.team_id IS NULL AND k.deleted_at IS NULL ORDER BY k.id FOR UPDATE OF k`, pq.Array(ids))
	if err != nil {
		businessReportError(c, err)
		return
	}
	found := 0
	for rows.Next() {
		found++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	if found != len(ids) {
		response.ErrorFrom(c, infraerrors.Forbidden("BUSINESS_KEY_NOT_ELIGIBLE", "选择中包含团队 Key、已删除或不存在的 Key，请刷新后重试"))
		return
	}
	var result sql.Result
	if *input.SelfUse {
		// 重复开启不重写历史。恢复时不抹去之前主动解除自用的期间。
		result, err = tx.ExecContext(ctx, `INSERT INTO business_self_use_api_keys
			(api_key_id, owner_user_id, key_name, effective_from, changed_by)
			SELECT k.id, k.user_id, k.name, GREATEST($3::timestamptz, k.created_at, (
				SELECT MAX(effective_until) FROM business_self_use_api_keys WHERE api_key_id=k.id
			)), $2 FROM api_keys k WHERE k.id=ANY($1)
			AND NOT EXISTS (
				SELECT 1 FROM business_self_use_api_keys WHERE api_key_id=k.id AND effective_until IS NULL
			)`, pq.Array(ids), actor, from)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE business_self_use_api_keys marked
			SET effective_until=GREATEST($3::timestamptz, marked.effective_from), changed_by=$2
			FROM api_keys k WHERE k.id=ANY($1) AND marked.api_key_id=k.id
			AND marked.owner_user_id=k.user_id AND marked.effective_until IS NULL`, pq.Array(ids), actor, now)
	}
	if err != nil {
		businessReportError(c, fmt.Errorf("write self-use key history: %w", err))
		return
	}
	updated, err := result.RowsAffected()
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		businessReportError(c, err)
		return
	}
	response.Success(c, gin.H{"updated": updated})
}
