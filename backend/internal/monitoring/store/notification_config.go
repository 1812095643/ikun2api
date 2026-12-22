package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

func rateChanged(a, b domain.RuleConfig) bool {
	return a.MinRequests != b.MinRequests || a.ErrorPercent != b.ErrorPercent || a.HoldMinutes != b.HoldMinutes || a.WindowMinutes != b.WindowMinutes
}

// 规则和渠道共用配置锁，不能在检查引用后被另一个管理员并发移除。
func referenced(c domain.Config, id string) bool {
	for _, p := range c.Policies {
		if slices.Contains(p.TargetIDs, id) || slices.Contains(p.FallbackTargetIDs, id) {
			return true
		}
	}
	for _, r := range c.Rules {
		if r.Report != nil && slices.Contains(r.Report.Targets, id) {
			return true
		}
	}
	return false
}

func protectRecipients(ctx context.Context, tx *sql.Tx, channel string, kept string) error {
	var raw []byte
	err := tx.QueryRowContext(ctx, "SELECT body FROM ops_monitor_config WHERE id=1").Scan(&raw)
	var c domain.Config
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT t.id,EXISTS(SELECT 1 FROM ops_monitor_notification_outbox o WHERE o.target=t.id AND o.channel=$1 AND o.state IN ('pending','leased','report_pending','report_leased'))
 FROM ops_monitor_targets t WHERE t.channel_id=$1 AND t.id NOT IN(SELECT jsonb_array_elements_text($2::jsonb))`, channel, kept)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var pending bool
		if err = rows.Scan(&id, &pending); err != nil {
			return err
		}
		if pending || referenced(c, id) {
			return errors.New("接收对象仍有关联规则或待投递通知，请先调整规则，待投递结束后再更换或移除")
		}
	}
	return rows.Err()
}

func checkDestinations(ctx context.Context, tx *sql.Tx, c *domain.Config, old domain.Config) error {
	for _, p := range c.Policies {
		for _, id := range append(slices.Clone(p.TargetIDs), p.FallbackTargetIDs...) {
			if referenced(old, id) {
				continue
			}
			var ok bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ops_monitor_targets WHERE id=$1)", id).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errors.New("接收对象已变更，请刷新后重选")
			}
		}
	}
	for id, r := range c.Rules {
		if !r.Reporting() {
			r.Report = nil
			c.Rules[id] = r
			continue
		}
		if r.Report == nil {
			return errors.New("请先设置汇报方式")
		}
		// 不能指定另一位管理员的模型、预算或群聊。没有修改汇报配置时保留原负责人。
		previous := old.Rule(id)
		owner, err := strconv.ParseInt(c.Actor, 10, 64)
		if err != nil || owner <= 0 {
			return errors.New("请使用管理员会话配置汇报")
		}
		r.Report.Owner = owner
		if p := previous.Report; p != nil && previous.Reporting() {
			r.Report.Owner = p.Owner
			if p.Digest() == r.Report.Digest() && previous.Enabled == r.Enabled && previous.Mode == r.Mode && !rateChanged(previous, r) {
				continue
			}
			if r.Report.Room != "" && p.Owner != owner && p.Room == r.Report.Room {
				return errors.New("请重新选择本人名下的汇报群聊")
			}
			r.Report.Owner = owner
		}
		for _, tid := range r.Report.Targets {
			var ok bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ops_monitor_targets t JOIN ops_monitor_channels c ON c.id=t.channel_id WHERE t.id=$1 AND t.enabled AND c.enabled AND c.settings->>'allow_reports'='true')`, tid).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errors.New("请在系统设置启用接收对象并允许该渠道发送助理汇报")
			}
		}
	}
	return nil
}
