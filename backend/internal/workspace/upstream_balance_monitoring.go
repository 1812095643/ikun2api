package workspace

import (
	"context"
	"encoding/json"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

type upstreamBalanceMonitoring struct {
	Enabled         bool               `json:"monitor_enabled"`
	IntervalMinutes int                `json:"interval_minutes"`
	Threshold       float64            `json:"threshold"`
	Recipients      []string           `json:"recipients"`
	Thresholds      map[string]float64 `json:"thresholds,omitempty"`
}

func defaultUpstreamBalanceMonitoring() upstreamBalanceMonitoring {
	c := defaultUpstreamBalanceConfig()
	return upstreamBalanceMonitoring{Enabled: true, IntervalMinutes: c.IntervalMinutes, Threshold: c.Threshold, Recipients: c.Recipients}
}

func normalizeUpstreamBalanceMonitoring(m *upstreamBalanceMonitoring) error {
	c := defaultUpstreamBalanceConfig()
	c.Thresholds = m.Thresholds
	c.MonitorEnabled, c.IntervalMinutes, c.Threshold, c.Recipients = m.Enabled, m.IntervalMinutes, m.Threshold, m.Recipients
	if err := normalizeUpstreamBalanceConfig(&c); err != nil {
		return err
	}
	m.Recipients = c.Recipients
	return nil
}

type balanceDefaults struct {
	upstreamBalanceMonitoring
	FirstCheck bool `json:"first_check"`
}

func (h *Handler) upstreamBalanceDefaults(ctx context.Context) (balanceDefaults, error) {
	defaults := balanceDefaults{upstreamBalanceMonitoring: defaultUpstreamBalanceMonitoring()}
	defaults.Enabled = false
	err := h.getRuntime(ctx, "upstream_balance_defaults", &defaults)
	return defaults, err
}

func (h *Handler) saveUpstreamBalanceDefaults(c *gin.Context) {
	var req balanceDefaults
	if err := body(c, &req, 16<<10); err != nil {
		fail(c, err)
		return
	}
	if err := normalizeUpstreamBalanceMonitoring(&req.upstreamBalanceMonitoring); err != nil {
		fail(c, err)
		return
	}
	// 首次配置时先登记已有站点，不能对存量上游追溯应用新规则。
	if _, _, err := h.prepareUpstreamBalances(c.Request.Context()); err != nil {
		fail(c, err)
		return
	}
	if err := h.setRuntime(c.Request.Context(), "upstream_balance_defaults", req); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, req)
}

// 按字段合并，未勾选的字段不参与写入。使用独立入口以免旧服务将缺省字段当作零值。
func (h *Handler) patchUpstreamMonitoring(c *gin.Context) {
	var req struct {
		IDs        []string           `json:"ids"`
		Enabled    *bool              `json:"monitor_enabled"`
		Interval   *int               `json:"interval_minutes"`
		Threshold  *float64           `json:"threshold"`
		Thresholds map[string]float64 `json:"thresholds"`
		Recipients *[]string          `json:"recipients"`
	}
	if err := body(c, &req, 400<<10); err != nil {
		fail(c, err)
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 5000 {
		fail(c, badRequest("请选择 1 至 5000 个上游。"))
		return
	}
	cfg := defaultUpstreamBalanceMonitoring()
	patch := map[string]any{}
	if req.Enabled != nil {
		patch["monitor_enabled"] = *req.Enabled
	}
	if req.Interval != nil {
		cfg.IntervalMinutes = *req.Interval
		patch["interval_minutes"] = *req.Interval
	}
	if req.Threshold != nil {
		cfg.Threshold = *req.Threshold
		patch["threshold"] = *req.Threshold
	}
	if req.Recipients != nil {
		cfg.Recipients = *req.Recipients
	}
	cfg.Thresholds = req.Thresholds
	if err := normalizeUpstreamBalanceMonitoring(&cfg); err != nil {
		fail(c, err)
		return
	}
	if req.Recipients != nil {
		patch["recipients"] = cfg.Recipients
	}
	if len(patch) == 0 && len(req.Thresholds) == 0 {
		fail(c, badRequest("请勾选需要修改的告警设置。"))
		return
	}
	ctx := c.Request.Context()
	ids, err := h.upstreamRefreshTargets(ctx, req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	raw, _ := json.Marshal(patch)
	thresholds, _ := json.Marshal(req.Thresholds)
	result, err := h.db.ExecContext(ctx, `UPDATE workspace_upstream_balances SET
	 config=config || $2::jsonb || CASE WHEN $4 THEN jsonb_build_object('thresholds',COALESCE(config->'thresholds','{}'::jsonb) || $3::jsonb) ELSE '{}'::jsonb END,
	 revision=revision+1, alert='{}', next_check_at=NOW(),updated_at=NOW()
	 WHERE id=ANY($1) AND (config IS DISTINCT FROM (config || $2::jsonb) OR ($4 AND NOT COALESCE(config->'thresholds','{}'::jsonb) @> $3::jsonb))`, pq.Array(ids), string(raw), string(thresholds), len(req.Thresholds) > 0)
	if err != nil {
		fail(c, err)
		return
	}
	affected, _ := result.RowsAffected()
	h.wakeUpstreamBalances()
	response.Success(c, gin.H{"saved": true, "affected": affected})
}

func (h *Handler) saveUpstreamBalanceMonitoring(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		upstreamBalanceMonitoring
		All bool     `json:"all"`
		IDs []string `json:"ids"`
	}
	if err := body(c, &req, 400<<10); err != nil {
		fail(c, err)
		return
	}
	if err := normalizeUpstreamBalanceMonitoring(&req.upstreamBalanceMonitoring); err != nil {
		fail(c, err)
		return
	}
	if (!req.All && len(req.IDs) == 0) || len(req.IDs) > 5000 || (req.All && len(req.IDs) > 0) {
		fail(c, badRequest("请选择全部上游或需要设置的上游。"))
		return
	}
	ctx := c.Request.Context()
	_, records, err := h.prepareUpstreamBalances(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	ids := req.IDs
	if req.All {
		for _, record := range records {
			ids = append(ids, record.ID)
		}
	} else {
		for _, id := range ids {
			if _, err = findUpstreamBalanceRecord(records, id); err != nil {
				fail(c, err)
				return
			}
		}
	}
	raw, err := json.Marshal(req.upstreamBalanceMonitoring)
	if err != nil {
		fail(c, err)
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		fail(c, err)
		return
	}
	defer tx.Rollback()
	// 仅合并监控字段，不覆盖钱包凭据、监控 Key、供应商设置或正在展示的余额。
	result, err := tx.ExecContext(ctx, `UPDATE workspace_upstream_balances
	 SET config=config || $2::jsonb,revision=revision+1,alert='{}',next_check_at=NOW(),updated_at=NOW()
	 WHERE id=ANY($1) AND NOT config @> $2::jsonb`, pq.Array(ids), string(raw))
	if err != nil {
		fail(c, err)
		return
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO workspace_runtime(key,value) VALUES('upstream_balance_monitoring',$1::jsonb)
	 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value,updated_at=NOW()`, string(raw)); err != nil {
		fail(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(c, err)
		return
	}
	affected, _ := result.RowsAffected()
	h.wakeUpstreamBalances()
	response.Success(c, gin.H{"saved": true, "affected": affected})
}

// 行内开关只调整当前上游的启用状态，保留读数、收件人和批量告警预设。
func (h *Handler) toggleUpstreamBalanceMonitoring(c *gin.Context) {
	var req struct {
		Enabled *bool `json:"monitor_enabled"`
	}
	if err := body(c, &req, 1024); err != nil {
		fail(c, err)
		return
	}
	if req.Enabled == nil {
		fail(c, badRequest("请选择是否启用余额监控。"))
		return
	}
	ctx := c.Request.Context()
	ids, err := h.upstreamRefreshTargets(ctx, []string{c.Param("id")})
	if err != nil {
		fail(c, err)
		return
	}
	_, err = h.db.ExecContext(ctx, `UPDATE workspace_upstream_balances
	 SET config=config || jsonb_build_object('monitor_enabled', $2::boolean),revision=revision+1,
	 alert='{}',next_check_at=NOW(),updated_at=NOW()
	 WHERE id=$1 AND (config->>'monitor_enabled')::boolean IS DISTINCT FROM $2::boolean`, ids[0], *req.Enabled)
	if err != nil {
		fail(c, err)
		return
	}
	h.wakeUpstreamBalances()
	response.Success(c, gin.H{"saved": true})
}
