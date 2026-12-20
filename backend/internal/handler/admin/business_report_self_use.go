package admin

import (
	"database/sql"
	"fmt"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

type businessSelfUseKey struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	SelfUse     bool       `json:"self_use"`
	EffectiveAt *time.Time `json:"effective_at"`
}

func (h *BusinessReportHandler) SelfUseKeys(c *gin.Context) {
	actor, _ := businessReportAdminID(c)
	rows, err := h.db.QueryContext(c.Request.Context(), `
		SELECT k.id, k.name, k.status, k.created_at, (marked.id IS NOT NULL), marked.effective_from
		FROM api_keys k
		LEFT JOIN business_self_use_api_keys marked ON marked.api_key_id=k.id
			AND marked.owner_user_id=k.user_id AND marked.effective_until IS NULL
		WHERE k.user_id=$1 AND k.team_id IS NULL AND k.deleted_at IS NULL
		ORDER BY (marked.id IS NOT NULL) DESC, k.created_at DESC, k.id DESC`, actor)
	if err != nil {
		businessReportError(c, err)
		return
	}
	defer rows.Close()
	items := make([]businessSelfUseKey, 0)
	for rows.Next() {
		var key businessSelfUseKey
		if err := rows.Scan(&key.ID, &key.Name, &key.Status, &key.CreatedAt, &key.SelfUse, &key.EffectiveAt); err != nil {
			businessReportError(c, err)
			return
		}
		items = append(items, key)
	}
	if err := rows.Err(); err != nil {
		businessReportError(c, err)
		return
	}
	response.Success(c, items)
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
	ids := normalizeInt64IDList(input.KeyIDs)
	if len(ids) == 0 {
		response.BadRequest(c, "Key 编号不正确")
		return
	}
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
	// 先锁定整批 Key 并校验归属；混入一个他人或团队 Key 时整批不写入。
	rows, err := tx.QueryContext(ctx, `SELECT id FROM api_keys WHERE id=ANY($1) AND user_id=$2
		AND team_id IS NULL AND deleted_at IS NULL ORDER BY id FOR UPDATE`, pq.Array(ids), actor)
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
		response.ErrorFrom(c, infraerrors.Forbidden("BUSINESS_KEY_NOT_OWNED", "只能标记自己拥有的个人 Key"))
		return
	}
	var result sql.Result
	if *input.SelfUse {
		// 重复开启不重写历史。恢复时不抹去之前主动解除自用的期间。
		result, err = tx.ExecContext(ctx, `INSERT INTO business_self_use_api_keys
			(api_key_id, owner_user_id, key_name, effective_from, changed_by)
			SELECT k.id, $2, k.name, GREATEST($3::timestamptz, k.created_at, (
				SELECT MAX(effective_until) FROM business_self_use_api_keys WHERE api_key_id=k.id
			)), $2 FROM api_keys k WHERE k.id=ANY($1)
			AND NOT EXISTS (
				SELECT 1 FROM business_self_use_api_keys WHERE api_key_id=k.id AND effective_until IS NULL
			)`, pq.Array(ids), actor, from)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE business_self_use_api_keys
			SET effective_until=GREATEST($3::timestamptz, effective_from), changed_by=$2
			WHERE api_key_id=ANY($1) AND owner_user_id=$2 AND effective_until IS NULL`, pq.Array(ids), actor, now)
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
