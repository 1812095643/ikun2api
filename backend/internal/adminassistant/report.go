package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
)

type ReportReference struct {
	Incident string `json:"incident_id"`
	Revision int    `json:"revision"`
	Account  int64  `json:"account_id,omitempty"`
}

func (r *Runtime) ConfigureReports(center *notify.Center, enabled func() bool) {
	r.reports, r.monitoring = center, enabled
}

func reportCutoff(ctx context.Context, tx *sql.Tx, scope string) error {
	_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO report_cutoffs VALUES(?,?)", scope, nowMS())
	return err
}

// 汇报只复用任务卡和事件流，绝不插入普通 runs，不存在可恢复或审批的管理员授权。
func loadReportCard(ctx context.Context, tx *sql.Tx, t *Task) error {
	var ref ReportReference
	var run RunStatus
	err := tx.QueryRowContext(ctx, "SELECT incident,revision,account,agent,name,avatar,state,detail,updated FROM report_cards WHERE task=?", t.ID).
		Scan(&ref.Incident, &ref.Revision, &ref.Account, &run.Agent, &run.Name, &run.Avatar, &run.State, &run.Draft, &run.Updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	run.Phase = run.State
	if run.State == "running" {
		run.Phase = "report"
	}
	t.Report = &ref
	t.Runs = []RunStatus{run}
	return nil
}

func (s *store) startReport(ctx context.Context, d domain.Delivery, p *domain.ReportPolicy, cfg ModelConfig) error {
	if p.Room == "" {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.admit(ctx, tx); err != nil {
			return err
		}
		if _, err := conversation(ctx, tx, p.Owner, p.Room); err != nil {
			return err
		}
		var account int64
		if d.Payload.Sample != nil {
			account = d.Payload.Sample.AccountID
		}
		if d.Payload.Rate != nil {
			account = d.Payload.Rate.Account
		}
		now := nowMS()
		_, err := tx.ExecContext(ctx, "INSERT INTO tasks(id,conversation,request_id,allow_handoff,created,fingerprint) VALUES(?,?,?,0,?,?)", d.ID, p.Room, "report:"+d.ID, now, []byte(d.ID))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO report_cards VALUES(?,?,?,?,?,?,?,'running','',?)", d.ID, d.IncidentID, d.Revision, account, p.Agent, supportName(p.Agent, cfg), cfg.Avatar, now)
		if err != nil {
			return err
		}
		return emitTask(ctx, tx, d.ID)
	})
}
func (s *store) endReport(ctx context.Context, id, state, detail string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE report_cards SET state=?,detail=?,updated=? WHERE task=? AND state='running'", state, detail, nowMS(), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return emitTask(ctx, tx, id)
	})
}

func (r *Runtime) reportConfig(ctx context.Context, d domain.Delivery, owner int64) (ModelConfig, int64, error) {
	if d.Report == nil || !r.CanRun() || !r.monitoring() {
		return ModelConfig{}, 0, ErrUnavailable
	}
	var allowed bool
	err := r.store.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM controls WHERE agent='reports' AND paused=1)
 AND NOT EXISTS(SELECT 1 FROM report_cutoffs WHERE scope IN ('all','reports',?) AND changed>=?)`, d.Report.Agent, d.Report.Created.UnixMilli()).Scan(&allowed)
	if err != nil || !allowed {
		return ModelConfig{}, 0, ErrPaused
	}
	cfg, rev, err := r.supportConfig(ctx, owner, d.Report.Agent)
	if err != nil {
		return ModelConfig{}, 0, err
	}
	if d.Report.ProfileVersion != 0 && rev != d.Report.ProfileVersion {
		return ModelConfig{}, 0, ErrConflict
	}
	if _, err = r.key(ctx, owner, cfg); err != nil {
		return ModelConfig{}, 0, err
	}
	return cfg, rev, nil
}

func (w *worker) workReport(agent string) bool {
	r := w.r
	ctx, stop := context.WithTimeout(r.ctx, 2*time.Second)
	d, err := r.reports.Store.LeaseReport(ctx, agent)
	stop()
	if err != nil || d == nil {
		return false
	}
	parent, cancel := context.WithTimeout(r.ctx, 60*time.Second)
	defer cancel()
	ctx, interrupt := context.WithCancelCause(parent)
	w.mu.Lock()
	w.current, w.cancel = lease{task: d.ID, agent: d.Target}, interrupt
	w.mu.Unlock()
	defer func() {
		interrupt(nil)
		w.mu.Lock()
		w.current, w.cancel = lease{}, nil
		w.mu.Unlock()
		if recover() != nil {
			err = ErrWorker
		}
		if err != nil {
			finish, release := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer release()
			d.State, d.ErrorClass = "suppressed", "report_unavailable"
			if errors.Is(err, ErrPaused) || errors.Is(err, ErrUnavailable) {
				d.ErrorClass = "report_paused"
			}
			if errors.Is(err, ErrBudget) {
				d.ErrorClass = "report_budget"
			}
			if errors.Is(err, ErrConflict) {
				d.ErrorClass = "stale"
			}
			_ = r.reports.Store.CompleteDelivery(finish, *d)
			_ = r.store.endReport(finish, d.ID, "failed", "未生成汇报，请查看运维投递记录。")
		}
	}()
	err = w.generateReport(ctx, d)
	return true
}

func (w *worker) generateReport(ctx context.Context, d *domain.Delivery) error {
	r := w.r
	center := r.reports
	// 已开始模型请求的过期租约不再生成，防止停机重试重复计费。
	if d.RecoveredLease {
		return ErrConflict
	}
	p, err := center.Store.ReportPolicy(ctx, *d)
	if err != nil || p.Agent != d.Target {
		return ErrConflict
	}
	cfg, rev, err := r.reportConfig(ctx, *d, p.Owner)
	if err != nil {
		return err
	}
	d.Report.ProfileVersion = rev
	if cfg.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	if err = r.store.startReport(ctx, *d, p, cfg); err != nil {
		return err
	}
	facts, _ := json.Marshal(d.Payload)
	req := roundRequest{Model: cfg.Model, Context: cfg.ContextTokens, Output: 128, Tools: []Tool{},
		Prompt:   "你是只读运维汇报员。只核对给定监控统计，选择最适合的下一步建议。只输出一个英文单词：rule（按监控规则核查）、records（核对关联记录）或 compare（比较前后窗口）。不能执行操作、编造事实或指定接收人。",
		Messages: []transcriptLine{{Role: "user", Text: string(facts)}}}
	conn, err := w.dial(ctx)
	if err != nil {
		return ErrWorker
	}
	result, err := exchange(ctx, conn, w.gateway, req, func(c context.Context) (string, error) {
		if _, e := center.Store.ReportPolicy(c, *d); e != nil {
			return "", ErrConflict
		}
		if _, _, e := r.reportConfig(c, *d, p.Owner); e != nil {
			return "", e
		}
		key, e := r.key(c, p.Owner, cfg)
		if e != nil {
			return "", e
		}
		if e = center.Store.MarkDeliverySending(c, *d, time.Now()); e != nil {
			return "", e
		}
		if e = r.store.tx(c, func(tx *sql.Tx) error { return r.store.reserveRound(c, tx, p.Owner, p.Agent, cfg) }); e != nil {
			return "", e
		}
		return key.Key, nil
	}, func(context.Context, string) error { return nil })
	if err != nil {
		return err
	}
	if result.Kind != "done" || result.Call != nil {
		return ErrTool
	}
	switch word := strings.TrimSpace(result.Text); word {
	case "rule", "records", "compare":
		d.Report.Advice = word
	default:
		return ErrWorker
	}
	if _, err = center.Store.ReportPolicy(ctx, *d); err != nil {
		return ErrConflict
	}
	if _, _, err = r.reportConfig(ctx, *d, p.Owner); err != nil {
		return err
	}
	if p.Room != "" {
		msg := notify.ReportMessage(*d, supportName(p.Agent, cfg), cfg.Address)
		if err = r.store.endReport(ctx, d.ID, "completed", msg.Text); err != nil {
			return err
		}
	}
	return center.FinishReport(ctx, *d, p)
}

// 仅独立投递协程，不新增模型执行槽；普通告警不经过此队列。
func (r *Runtime) sendReports() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-tick.C:
		}
		if !r.CanRun() {
			continue
		}
		ctx, cancel := context.WithTimeout(r.ctx, 35*time.Second)
		_ = r.reports.SendSummary(ctx, func(c context.Context, d domain.Delivery, owner int64) (string, string, bool) {
			cfg, _, err := r.reportConfig(c, d, owner)
			if err != nil {
				return "", "", false
			}
			return supportName(d.Report.Agent, cfg), cfg.Address, true
		})
		cancel()
	}
}
