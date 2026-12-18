package workspace

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

func (h *Handler) listUpstreamBalances(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	key, err := upstreamBalanceDisplayKey(c)
	if err != nil {
		fail(c, err)
		return
	}
	display := defaultUpstreamBalanceDisplay()
	if err = h.getRuntime(c.Request.Context(), key, &display); err != nil {
		fail(c, err)
		return
	}
	_, records, err := h.prepareUpstreamBalances(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	monitoring := defaultUpstreamBalanceMonitoring()
	if err = h.getRuntime(c.Request.Context(), "upstream_balance_monitoring", &monitoring); err != nil {
		fail(c, err)
		return
	}
	defaults, err := h.upstreamBalanceDefaults(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": records, "total": len(records), "display": display, "monitoring": monitoring, "defaults": defaults})
}
func findUpstreamBalanceRecord(records []upstreamBalanceRecord, id string) (upstreamBalanceRecord, error) {
	for _, r := range records {
		if r.ID == id {
			return r, nil
		}
	}
	return upstreamBalanceRecord{}, notFound()
}
func (h *Handler) saveUpstreamBalance(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Name             string                `json:"name"`
		Config           upstreamBalanceConfig `json:"config"`
		WalletToken      *string               `json:"wallet_token"`
		ClearWalletToken bool                  `json:"clear_wallet_token"`
	}
	if err := body(c, &req, 32<<10); err != nil {
		fail(c, err)
		return
	}
	name, err := trimText(req.Name, 100)
	if err != nil || name == "" || strings.ContainsAny(name, "\r\n\x00") {
		fail(c, badRequest("供应商名称不能为空，最多 100 字。"))
		return
	}
	if err = normalizeUpstreamBalanceConfig(&req.Config); err != nil {
		fail(c, err)
		return
	}
	_, records, err := h.prepareUpstreamBalances(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	r, err := findUpstreamBalanceRecord(records, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	if req.Config.PreferredAccountID != 0 {
		found := false
		for _, a := range r.Accounts {
			if a.ID == req.Config.PreferredAccountID {
				found = true
			}
		}
		if !found {
			fail(c, badRequest("监控 Key 必须属于当前上游。"))
			return
		}
	}
	for id := range req.Config.WalletLabels {
		if !slices.ContainsFunc(r.Accounts, func(a upstreamBalanceAccount) bool { return a.ID == id }) {
			fail(c, badRequest("钱包分组中包含不属于当前上游的账号，请刷新。"))
			return
		}
	}
	secret := r.secret
	if req.ClearWalletToken {
		secret = ""
	}
	if req.WalletToken != nil && strings.TrimSpace(*req.WalletToken) != "" {
		token := strings.TrimSpace(*req.WalletToken)
		if err = validateWalletToken(token); err != nil {
			fail(c, err)
			return
		}
		if h.encryptor == nil {
			fail(c, badRequest("服务器未配置凭据加密。"))
			return
		}
		secret, err = h.encryptor.Encrypt(token)
		if err != nil {
			fail(c, err)
			return
		}
	}
	config, _ := json.Marshal(req.Config)
	old := r.Config
	sourceChanged := secret != r.secret || req.Config.Kind != old.Kind || req.Config.AuthMode != old.AuthMode ||
		req.Config.NewAPIUserID != old.NewAPIUserID || req.Config.PreferredAccountID != old.PreferredAccountID
	monitorChanged := req.Config.MonitorEnabled != old.MonitorEnabled || req.Config.IntervalMinutes != old.IntervalMinutes ||
		req.Config.Threshold != old.Threshold || !maps.Equal(req.Config.Thresholds, old.Thresholds) || !slices.Equal(req.Config.Recipients, old.Recipients)
	// 只有查询来源变更才作废旧读数。改名或调整提醒时，继续显示上次查询结果。
	result, err := h.db.ExecContext(c.Request.Context(), `UPDATE workspace_upstream_balances SET name=$2,config=$3,secret_blob=$4,revision=revision+1,
  snapshot=CASE WHEN $6 THEN '{}'::jsonb ELSE snapshot END,
  last_checked_at=CASE WHEN $6 THEN NULL ELSE last_checked_at END,
  alert=CASE WHEN $7 THEN '{}'::jsonb ELSE alert END,
  next_check_at=CASE WHEN $7 THEN NOW() ELSE next_check_at END,updated_at=NOW() WHERE id=$1 AND revision=$5`,
		r.ID, name, string(config), secret, r.revision, sourceChanged, sourceChanged || monitorChanged)
	if err != nil {
		fail(c, err)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		fail(c, &requestError{409, "配置已发生变化，请刷新后重新保存。"})
		return
	}
	response.Success(c, gin.H{"saved": true})
	h.wakeUpstreamBalances()
}

// nil 表示既有的全量入口。先校验完整范围，再同步目标站点，避免读取全站的余额快照。
func (h *Handler) upstreamRefreshTargets(ctx context.Context, selection []string) ([]string, error) {
	groups, err := h.discoverUpstreamBalances(ctx)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]bool, len(selection))
	for _, id := range selection {
		selected[id] = true
	}
	ids := make([]string, 0, len(groups))
	targets := make([]upstreamBalanceGroup, 0, len(groups))
	for _, group := range groups {
		if selection == nil || selected[group.ID] {
			ids = append(ids, group.ID)
			targets = append(targets, group)
		}
	}
	if selection != nil && len(ids) != len(selected) {
		return nil, notFound()
	}
	return ids, h.syncUpstreamBalances(ctx, targets)
}

func (h *Handler) queueUpstreamBalances(ctx context.Context, selection []string) ([]string, error) {
	ids, err := h.upstreamRefreshTargets(ctx, selection)
	if err != nil {
		return nil, err
	}
	rows, err := h.db.QueryContext(ctx, `UPDATE workspace_upstream_balances SET refresh_requested=TRUE,requested_at=NOW() WHERE id=ANY($1) AND refresh_requested=FALSE
   AND (lease_until IS NULL OR lease_until<=NOW()) AND (requested_at IS NULL OR requested_at<NOW()-INTERVAL '30 seconds') RETURNING id`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	queued := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		queued = append(queued, id)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	h.wakeUpstreamBalances()
	return queued, nil
}

func (h *Handler) refreshUpstreamBalances(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		IDs *[]string `json:"ids"`
	}
	if c.Request.ContentLength != 0 {
		if err := body(c, &req, 400<<10); err != nil {
			fail(c, err)
			return
		}
	}
	var selected []string
	if req.IDs != nil {
		selected = *req.IDs
		if len(selected) == 0 {
			response.Accepted(c, gin.H{"queued": 0})
			return
		}
	}
	if len(selected) > 5000 {
		fail(c, badRequest("单次最多查询 5000 个上游。"))
		return
	}
	if id := c.Param("id"); id != "" {
		if selected != nil {
			fail(c, badRequest("单个上游查询不能同时指定批量范围。"))
			return
		}
		selected = []string{id}
	}
	queued, err := h.queueUpstreamBalances(c.Request.Context(), selected)
	if err != nil {
		fail(c, err)
		return
	}
	response.Accepted(c, gin.H{"queued": len(queued), "ids": queued})
}
func (h *Handler) wakeUpstreamBalances() {
	if h.balanceWake != nil {
		select {
		case h.balanceWake <- struct{}{}:
		default:
		}
	}
}
