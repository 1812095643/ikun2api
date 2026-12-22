package workspace

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

func validDownstreamRate(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 100000 {
		return false
	}
	value, err := decimal.NewFromString(strconv.FormatFloat(v, 'f', -1, 64))
	return err == nil && value.Exponent() >= -4
}

func validateDownstreamGroups(ctx context.Context, tx *sql.Tx, ids map[int64]bool) error {
	if len(ids) == 0 {
		return nil
	}
	keys := make([]int64, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	var count int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM groups WHERE id=ANY($1) AND deleted_at IS NULL`, pq.Array(keys)).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(keys) {
		return badRequest("部分分组已删除，请刷新后重试")
	}
	return nil
}

type downstreamApply struct {
	UserIDs      []int64            `json:"user_ids"`
	IsDownstream *bool              `json:"is_downstream"`
	RechargeOnly *bool              `json:"downstream_recharge_only,omitempty"`
	GroupRates   map[int64]*float64 `json:"group_rates"`
	// -1 恢复自动升级，0 固定为普通下游，正数为指定等级。省略表示不修改。
	TierID     *int64 `json:"tier_id,omitempty"`
	BaseSource string `json:"base_source,omitempty"`
	Key        string `json:"operation_key"`
}

func normalizeDownstreamApply(req *downstreamApply) error {
	if len(req.UserIDs) == 0 || len(req.UserIDs) > 200 {
		return badRequest("每次选择 1–200 个用户")
	}
	seen := map[int64]bool{}
	for _, id := range req.UserIDs {
		if id <= 0 || seen[id] {
			return badRequest("用户列表无效")
		}
		seen[id] = true
	}
	sort.Slice(req.UserIDs, func(i, j int) bool { return req.UserIDs[i] < req.UserIDs[j] })
	key, err := uuid.Parse(req.Key)
	if err != nil || key == uuid.Nil || key.String() != req.Key {
		return badRequest("请刷新后重试")
	}
	if req.TierID != nil && *req.TierID < -1 {
		return badRequest("请选择有效的下游等级")
	}
	if req.BaseSource != "" && ((req.BaseSource != "group" && req.BaseSource != "default") || req.IsDownstream == nil || !*req.IsDownstream) {
		return badRequest("仅可在设为下游时选择基准倍率")
	}
	if req.IsDownstream == nil && req.RechargeOnly == nil && req.TierID == nil && len(req.GroupRates) == 0 {
		return badRequest("请选择操作")
	}
	if len(req.GroupRates) > 1000 {
		return badRequest("分组过多")
	}
	for id, rate := range req.GroupRates {
		if id <= 0 || (rate != nil && !validDownstreamRate(*rate)) {
			return badRequest("分组倍率无效")
		}
	}
	if req.IsDownstream != nil && !*req.IsDownstream && (len(req.GroupRates) > 0 || req.RechargeOnly != nil || req.TierID != nil) {
		return badRequest("移出下游时不能同时修改价格或购买限制")
	}
	return nil
}
func (h *Handler) applyDownstreamChanges(c *gin.Context) {
	var req downstreamApply
	if err := body(c, &req, 128<<10); err != nil {
		fail(c, err)
		return
	}
	if err := normalizeDownstreamApply(&req); err != nil {
		fail(c, err)
		return
	}
	actor, err := h.identity(c)
	if err != nil {
		fail(c, err)
		return
	}
	ctx := c.Request.Context()
	affected, err := h.applyDownstream(ctx, actor.ID, req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"affected": affected})
}
func (h *Handler) applyDownstream(ctx context.Context, actorID int64, req downstreamApply) (int, error) {
	raw, _ := json.Marshal(req)
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	expected, assistant := agenttools.ExpectedDiscount(ctx)
	var opts *sql.TxOptions
	if assistant {
		opts = &sql.TxOptions{Isolation: sql.LevelSerializable}
	}
	tx, err := h.db.BeginTx(ctx, opts)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// The advisory transaction lock also serializes retries with different target users.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,73))`, req.Key); err != nil {
		return 0, err
	}
	var previousDigest string
	var previousActor int64
	var affected int
	err = tx.QueryRowContext(ctx, `SELECT actor_id,payload_digest,affected FROM admin_downstream_operations WHERE operation_key=$1`, req.Key).Scan(&previousActor, &previousDigest, &affected)
	if err == nil {
		if previousActor != actorID || previousDigest != digest {
			return 0, &requestError{409, "操作内容已变化，请刷新后重试"}
		}
		return affected, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	rates := req.GroupRates

	ids := map[int64]bool{}
	for id := range rates {
		ids[id] = true
	}
	if err = validateDownstreamGroups(ctx, tx, ids); err != nil {
		return 0, err
	}
	if req.TierID != nil && *req.TierID > 0 {
		var tier int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM downstream_rate_tiers WHERE id=$1 FOR KEY SHARE`, *req.TierID).Scan(&tier)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, badRequest("所选等级已变更，请刷新后重试")
		}
		if err != nil {
			return 0, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,is_downstream FROM users WHERE id=ANY($1) AND deleted_at IS NULL AND (NOT $2 OR role='user') ORDER BY id FOR UPDATE`, pq.Array(req.UserIDs), req.IsDownstream != nil && *req.IsDownstream)
	if err != nil {
		return 0, err
	}
	count := 0
	eligible := true
	for rows.Next() {
		var id int64
		var downstream bool
		if err = rows.Scan(&id, &downstream); err != nil {
			break
		}
		count++
		// 过期的批量名单不能重新覆盖已入驻用户的设置。
		if downstream == (req.IsDownstream != nil && *req.IsDownstream) {
			eligible = false
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return 0, err
	}
	if count != len(req.UserIDs) || !eligible {
		return 0, badRequest("部分用户身份已变化，请刷新后重新选择")
	}
	if assistant && !expected.Matches(ctx, tx, req.UserIDs, req.GroupRates) {
		return 0, &requestError{409, "专属倍率已变化，请重新预览"}
	}
	users := pq.Array(req.UserIDs)
	if _, err = tx.ExecContext(ctx, `UPDATE users SET is_downstream=COALESCE($2,is_downstream),downstream_recharge_only=COALESCE($3,downstream_recharge_only),updated_at=NOW() WHERE id=ANY($1)`, users, req.IsDownstream, req.RechargeOnly); err != nil {
		return 0, err
	}
	// 触发器先写入默认快照。选择公开倍率时仅替换本次新入驻用户的基准，不动专属价和 RPM。
	if req.BaseSource == "group" {
		if _, err = tx.ExecContext(ctx, `UPDATE downstream_user_group_rate_snapshots s SET base_rate_multiplier=g.rate_multiplier FROM groups g WHERE s.user_id=ANY($1) AND s.group_id=g.id`, users); err != nil {
			return 0, err
		}
	}
	if req.TierID != nil {
		if *req.TierID < 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM downstream_user_tier_overrides WHERE user_id=ANY($1)`, users)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO downstream_user_tier_overrides(user_id,tier_id)
				SELECT unnest($1::bigint[]),NULLIF($2::bigint,0) ON CONFLICT(user_id) DO UPDATE SET tier_id=EXCLUDED.tier_id`, users, *req.TierID)
		}
		if err != nil {
			return 0, err
		}
	}
	for groupID, rate := range rates {
		if rate == nil {
			if _, err = tx.ExecContext(ctx, `UPDATE user_group_rate_multipliers SET rate_multiplier=NULL,updated_at=NOW() WHERE user_id=ANY($1) AND group_id=$2`, users, groupID); err != nil {
				return 0, err
			}
			if _, err = tx.ExecContext(ctx, `DELETE FROM user_group_rate_multipliers WHERE user_id=ANY($1) AND group_id=$2 AND rate_multiplier IS NULL AND rpm_override IS NULL`, users, groupID); err != nil {
				return 0, err
			}
		} else {
			if _, err = tx.ExecContext(ctx, `INSERT INTO user_group_rate_multipliers(user_id,group_id,rate_multiplier,created_at,updated_at) SELECT unnest($1::bigint[]),$2,$3,NOW(),NOW() ON CONFLICT(user_id,group_id) DO UPDATE SET rate_multiplier=EXCLUDED.rate_multiplier,updated_at=NOW()`, users, groupID, *rate); err != nil {
				return 0, err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO admin_downstream_operations(operation_key,actor_id,payload_digest,affected) VALUES($1,$2,$3,$4)`, req.Key, actorID, digest, count); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	service.InvalidateUserGroupRateCache()
	if invalidator, ok := h.admin.(interface{ InvalidateBalanceAfterCredit(context.Context, int64) }); ok {
		cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		for _, id := range req.UserIDs {
			invalidator.InvalidateBalanceAfterCredit(cacheCtx, id)
		}
	}
	return count, nil
}
func downstreamRange(c *gin.Context) (time.Time, time.Time, error) {
	end := time.Now()
	start := end.AddDate(0, 0, -30)
	var err error
	if raw := c.Query("from"); raw != "" {
		start, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return start, end, badRequest("开始时间无效")
		}
	}
	if raw := c.Query("to"); raw != "" {
		end, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return start, end, badRequest("结束时间无效")
		}
	}
	if !start.Before(end) || end.Sub(start) > 366*24*time.Hour {
		return start, end, badRequest("请选择一年以内的统计区间")
	}
	return start, end, nil
}

type downstreamGroupRate struct {
	Platform        string  `json:"platform"`
	GroupID         int64   `json:"group_id"`
	GroupName       string  `json:"group_name"`
	Rate            float64 `json:"rate"`
	BaseRate        float64 `json:"base_rate"`
	PublicRate      float64 `json:"public_rate"`
	InheritedRate   float64 `json:"inherited_rate"`
	BaseSource      string  `json:"base_source"`
	DiscountPercent float64 `json:"discount_percent"`
	ManualOverride  bool    `json:"manual_override"`
}

type downstreamUser struct {
	GroupRates          []downstreamGroupRate `json:"group_rates"`
	ID                  int64                 `json:"id"`
	Email               string                `json:"email"`
	Username            string                `json:"username"`
	Status              string                `json:"status"`
	RechargeOnly        bool                  `json:"downstream_recharge_only"`
	Balance             string                `json:"balance"`
	Outstanding         string                `json:"outstanding"`
	Requests            int64                 `json:"requests"`
	Tokens              int64                 `json:"tokens"`
	Cost                string                `json:"cost"`
	LifetimeSpend       string                `json:"lifetime_spend"`
	TierID              int64                 `json:"tier_id"`
	TierFixed           bool                  `json:"tier_fixed"`
	TierName            string                `json:"tier_name"`
	TierDiscountPercent float64               `json:"tier_discount_percent"`
	LastUsed            *time.Time            `json:"last_used_at"`
}

func downstreamOrderClause(key, direction string) (string, bool, error) {
	if key == "" {
		key = "id"
	}
	columns := map[string]string{
		"id": "s.id", "user": "LOWER(COALESCE(NULLIF(s.username,''),s.email))",
		"balance": "s.balance", "outstanding": "s.outstanding", "requests": "s.requests",
		"tokens": "s.tokens", "cost": "s.cost", "last_used_at": "s.last_used",
		"downstream_recharge_only": "s.downstream_recharge_only", "lifetime_spend": "s.lifetime_spend",
	}
	column, ok := columns[key]
	if !ok {
		return "", false, badRequest("请选择可排序的用户、金额、用量或时间列")
	}
	if direction == "" {
		direction = "desc"
	}
	if direction != "asc" && direction != "desc" {
		return "", false, badRequest("排序方向应为 asc 或 desc")
	}
	clause := column + " " + strings.ToUpper(direction) + " NULLS LAST"
	if key != "id" {
		clause += ", s.id DESC"
	}
	return clause, key == "id" || key == "user" || key == "balance" || key == "downstream_recharge_only", nil
}

func (h *Handler) listDownstreams(c *gin.Context) {
	from, to, err := downstreamRange(c)
	if err != nil {
		fail(c, err)
		return
	}
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 300 {
		fail(c, badRequest("搜索内容过长"))
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	if status != "" && status != "active" && status != "disabled" {
		fail(c, badRequest("状态筛选无效"))
		return
	}
	orderBy, paginateEarly, err := downstreamOrderClause(c.Query("sort_by"), c.Query("sort_order"))
	if err != nil {
		fail(c, err)
		return
	}

	spend := c.Query("spend")
	if spend != "" && spend != "paid" && spend != "unpaid" && spend != "unused" {
		fail(c, badRequest("请选择有效的消费状态"))
		return
	}
	tierID := int64(-1)
	if raw := c.Query("tier_id"); raw != "" {
		tierID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || tierID < 0 {
			fail(c, badRequest("请选择有效的下游等级"))
			return
		}
	}
	var ids []int64
	if raw := c.Query("user_ids"); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			id, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil || id <= 0 || len(ids) >= 200 {
				fail(c, badRequest("请选择 1 至 200 位用户"))
				return
			}
			ids = append(ids, id)
		}
	}
	page, size := pageNumber(c.Query("page"), 1, 100000), pageNumber(c.Query("page_size"), 20, 100)
	if len(ids) > 0 {
		page, size = 1, len(ids)
	}
	// 基础列先分页，仅聚合当前页用量。按消费/等级筛选或按统计排序时，先在完整结果集上算出匹配名单。
	selectedPage, resultPage, summary := "", " LIMIT $3 OFFSET $4", "matched"
	if paginateEarly && spend == "" && tierID < 0 {
		selectedPage = " ORDER BY " + orderBy + resultPage
		resultPage, summary = "", "candidates"
	}
	const query = `WITH candidates AS (
 SELECT u.id,u.email,u.username,u.status,u.balance,u.downstream_recharge_only
 FROM users u WHERE u.is_downstream AND u.deleted_at IS NULL
 AND ($1='' OR u.email ILIKE '%'||$1||'%' OR u.username ILIKE '%'||$1||'%' OR u.id::text=$1)
 AND ($2='' OR u.status=$2) AND ($7::bigint[] IS NULL OR u.id=ANY($7))
 ), selected AS (SELECT * FROM candidates s`
	const metrics = `), measured AS (
 SELECT s.*,x.requests,x.tokens,x.cost,x.last_used,x.lifetime_spend,
 COALESCE((SELECT SUM(CASE WHEN kind IN ('credit','manual_credit') THEN amount ELSE -amount END) FROM admin_receivable_entries WHERE user_id=s.id),0) outstanding,
 pinned.user_id IS NOT NULL tier_fixed,COALESCE(tier.id,0) tier_id,COALESCE(tier.name,'') tier_name,COALESCE(tier.discount_percent,100)::numeric tier_discount_percent
 FROM selected s CROSS JOIN LATERAL(
 SELECT COUNT(*) requests,COALESCE(SUM(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens),0)::bigint tokens,
 COALESCE(SUM(actual_cost),0) cost,MAX(created_at) last_used,
 (SELECT COALESCE(SUM(actual_cost),0) FROM usage_logs WHERE user_id=s.id) lifetime_spend
 FROM usage_logs WHERE user_id=s.id AND created_at >=$5 AND created_at <$6) x
 LEFT JOIN downstream_user_tier_overrides pinned ON pinned.user_id=s.id
 LEFT JOIN LATERAL(
 SELECT id,name,discount_percent FROM downstream_rate_tiers
 WHERE CASE WHEN pinned.user_id IS NOT NULL THEN id=pinned.tier_id ELSE spend_threshold<=x.lifetime_spend END
 ORDER BY spend_threshold DESC LIMIT 1) tier ON TRUE),
 matched AS (SELECT * FROM measured WHERE ($8::bigint<0 OR tier_id=$8)
 AND ($9='' OR ($9='paid' AND cost>0) OR ($9='unpaid' AND cost=0) OR ($9='unused' AND requests=0))),
 paged AS (SELECT * FROM matched s ORDER BY `
	const results = `), items AS (
 SELECT s.id,s.email,s.username,s.status,s.balance::text,s.downstream_recharge_only,
 s.outstanding::text,s.requests,s.tokens,s.cost::text,s.last_used AS last_used_at,s.lifetime_spend::text,s.tier_id,s.tier_fixed,s.tier_name,s.tier_discount_percent,
 COALESCE((SELECT jsonb_agg(jsonb_build_object(
   'platform',g.platform,'group_id',g.id,'group_name',g.name,'public_rate',g.rate_multiplier,
   'rate',COALESCE(manual.rate_multiplier,b.base_rate*s.tier_discount_percent/100),
   'inherited_rate',b.base_rate*s.tier_discount_percent/100,'base_rate',b.base_rate,
   'base_source',CASE WHEN snapshot.user_id IS NOT NULL THEN 'snapshot' WHEN d.group_id IS NOT NULL THEN 'default' ELSE 'group' END,
   'discount_percent',s.tier_discount_percent,'manual_override',manual.rate_multiplier IS NOT NULL)
   ORDER BY gu.requests DESC NULLS LAST,manual.rate_multiplier IS NOT NULL DESC,g.name,g.id)
 FROM groups g
 LEFT JOIN user_group_rate_multipliers manual ON manual.user_id=s.id AND manual.group_id=g.id
 LEFT JOIN downstream_user_group_rate_snapshots snapshot ON snapshot.user_id=s.id AND snapshot.group_id=g.id
 LEFT JOIN downstream_group_rate_defaults d ON d.group_id=g.id
 CROSS JOIN LATERAL (SELECT COALESCE(snapshot.base_rate_multiplier,d.rate_multiplier,g.rate_multiplier) base_rate) b
 LEFT JOIN (SELECT group_id,COUNT(*) requests FROM usage_logs WHERE user_id=s.id AND created_at >=$5 AND created_at <$6 GROUP BY group_id) gu ON gu.group_id=g.id
 WHERE g.deleted_at IS NULL),'[]'::jsonb) AS group_rates
 FROM paged s ORDER BY `
	statement := query + selectedPage + metrics + orderBy + resultPage + results + orderBy + `)
 SELECT COUNT(*),COALESCE(SUM(balance),0)::text,COALESCE((SELECT json_agg(items) FROM items),'[]'::json) FROM ` + summary
	var total int
	var balance string
	var items json.RawMessage
	err = h.db.QueryRowContext(c.Request.Context(), statement, search, status, size, (page-1)*size, from, to, pq.Array(ids), tierID, spend).Scan(&total, &balance, &items)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": size, "summary": gin.H{"balance": balance}, "from": from, "to": to})
}
func (h *Handler) downstreamUsage(c *gin.Context) {
	id, err := positiveID(c)
	if err != nil {
		fail(c, err)
		return
	}
	from, to, err := downstreamRange(c)
	if err != nil {
		fail(c, err)
		return
	}
	var exists bool
	if err = h.db.QueryRowContext(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND is_downstream AND deleted_at IS NULL)`, id).Scan(&exists); err != nil {
		fail(c, err)
		return
	}
	if !exists {
		fail(c, notFound())
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT COALESCE(g.id,0),COALESCE(g.name,'未分组'),l.model,COUNT(*),COALESCE(SUM(l.input_tokens::bigint+l.output_tokens+l.cache_creation_tokens+l.cache_read_tokens),0)::bigint,COALESCE(SUM(l.actual_cost),0)::text FROM usage_logs l LEFT JOIN groups g ON g.id=l.group_id WHERE l.user_id=$1 AND l.created_at >=$2 AND l.created_at <$3 GROUP BY g.id,g.name,l.model ORDER BY SUM(l.actual_cost) DESC,l.model LIMIT 500`, id, from, to)
	if err != nil {
		fail(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var group int64
		var groupName, model, cost string
		var requests, tokens int64
		if err = rows.Scan(&group, &groupName, &model, &requests, &tokens, &cost); err != nil {
			fail(c, err)
			return
		}
		items = append(items, gin.H{"group_id": group, "group_name": groupName, "model": model, "requests": requests, "tokens": tokens, "cost": cost})
	}
	if err = rows.Err(); err != nil {
		fail(c, err)
		return
	}
	// 按请求量独立统计，避免按费用截取的分组明细漏掉高频模型和端点。
	var models, endpoints json.RawMessage
	err = h.db.QueryRowContext(c.Request.Context(), `WITH hits AS (
	 SELECT CASE WHEN GROUPING(model)=0 THEN 'model' ELSE 'endpoint' END kind,
	 COALESCE(model,inbound_endpoint) name,COUNT(*) requests FROM usage_logs
	 WHERE user_id=$1 AND created_at >=$2 AND created_at <$3 GROUP BY GROUPING SETS ((model),(inbound_endpoint))
	), top AS (SELECT name,requests,kind,row_number() OVER (PARTITION BY kind ORDER BY requests DESC,name) n FROM hits WHERE name IS NOT NULL AND name<>'')
	SELECT COALESCE(json_agg(name ORDER BY n) FILTER (WHERE kind='model'),'[]'),COALESCE(json_agg(name ORDER BY n) FILTER (WHERE kind='endpoint'),'[]') FROM top WHERE n<=3`, id, from, to).Scan(&models, &endpoints)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "models": models, "endpoints": endpoints, "from": from, "to": to, "user_id": strconv.FormatInt(id, 10)})
}
