package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func (w *worker) workTicket(agent string) {
	r := w.r
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Second)
	// 单机唯一协调器，领取与代次校验在一次 SQLite 语句内完成。
	j, err := readJob(r.store.db.QueryRowContext(ctx, `UPDATE ticket_jobs SET state='working'
  WHERE id=(SELECT id FROM ticket_jobs WHERE state='queued' AND (?='' OR agent=?)
    AND NOT EXISTS(SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',ticket_jobs.agent))
    ORDER BY updated LIMIT 1) AND state='queued' RETURNING `+ticketFields, agent, agent))
	cancel()
	if err != nil {
		return
	}
	defer func() {
		if recover() != nil {
			r.markManual(j, ErrWorker.Error())
		}
	}()
	if nowMS()-j.updated > 120000 {
		r.markManual(j, "等待时间过长，请人工核对")
		return
	}
	parent, stop := context.WithTimeout(r.ctx, 90*time.Second)
	defer stop()
	jobCtx, interrupt := context.WithCancelCause(parent)
	w.mu.Lock()
	w.current, w.cancel = lease{agent: j.Agent, task: j.ID}, interrupt
	w.mu.Unlock()
	defer func() {
		interrupt(nil)
		w.mu.Lock()
		w.current, w.cancel = lease{}, nil
		w.mu.Unlock()
	}()
	if err = w.prepareTicket(jobCtx, &j); err != nil {
		r.markManual(j, publicError(err).Error())
	}
}

func (w *worker) prepareTicket(ctx context.Context, j *ticketJob) error {
	r := w.r
	cfg, rev, err := r.supportConfig(ctx, j.owner, j.Agent)
	if err != nil {
		return err
	}
	if rev != j.configRev {
		return ErrConflict
	}
	if cfg.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
		defer cancel()
	}
	q, err := j.question(ctx, r.db, false)
	if err != nil {
		return err
	}
	if reason := q.manualReason(); reason != "" {
		r.markManual(*j, reason)
		return nil
	}
	items, err := supportMatches(ctx, r.db, q.Text)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return ErrNoKnowledge
	}
	if len(items) > 1 && items[0].score == items[1].score && items[0].Content != items[1].Content {
		r.markManual(*j, "匹配到多条不同答复，请人工核对")
		return nil
	}
	j.Name = supportName(j.Agent, cfg)
	for _, item := range items {
		j.Sources = append(j.Sources, item.TicketSource)
	}
	if j.allowAuto {
		j.Content = q.autoAnswer(items)
	}
	automatic := j.Content != ""
	if !automatic {
		req, e := ticketPrompt(cfg, q, items)
		if e != nil {
			return e
		}
		conn, e := w.dial(ctx)
		if e != nil {
			return ErrWorker
		}
		answer, e := exchange(ctx, conn, w.gateway, req, func(c context.Context) (string, error) {
			if !r.CanRun() {
				return "", ErrUnavailable
			}
			if _, e := j.question(c, r.db, false); e != nil {
				return "", e
			}
			if e := j.verifySources(c, r.db); e != nil {
				return "", e
			}
			key, e := r.key(c, j.owner, cfg)
			if e != nil {
				return "", e
			}
			e = r.store.tx(c, func(tx *sql.Tx) error {
				var current bool
				if e := tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM ticket_jobs j JOIN agent_settings a ON a.owner=j.owner
       AND a.agent=j.agent AND a.revision=j.config_rev WHERE j.id=? AND j.state='working')`, j.ID).Scan(&current); e != nil {
					return e
				}
				if !current {
					return ErrConflict
				}
				return r.store.reserveRound(c, tx, j.owner, j.Agent, cfg)
			})
			if e != nil {
				return "", e
			}
			return key.Key, nil
		}, func(context.Context, string) error { return nil })
		if e != nil {
			return e
		}
		if answer.Kind != "done" || answer.Call != nil {
			return ErrTool
		}
		j.Content = strings.TrimSpace(answer.Text)
		if !validText(j.Content, maxReply, false) || strings.Contains(j.Content, "NEED_HUMAN") || redactQuestion(j.Content) != j.Content {
			return ErrNoKnowledge
		}
	}
	if _, err = j.question(ctx, r.db, false); err != nil {
		return err
	}
	if err = j.verifySources(ctx, r.db); err != nil {
		return err
	}
	if _, rev, err = r.supportConfig(ctx, j.owner, j.Agent); err != nil || rev != j.configRev {
		return ErrConflict
	}
	data, err := json.Marshal(j.ticketDraft)
	if err != nil {
		return err
	}
	state := "draft"
	if automatic {
		state = "sending"
	}
	res, err := r.store.db.ExecContext(ctx, "UPDATE ticket_jobs SET state=?,result=?,updated=? WHERE id=? AND state='working'", state, string(data), nowMS(), j.ID)
	if err != nil {
		return err
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return ErrLease
	}
	if automatic {
		sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err = r.sendTicket(sendCtx, j.Ticket, j.Source, j.ID, nil, "", false); err != nil {
			if errors.Is(err, ErrBusy) {
				r.markManual(*j, "其他操作正在执行，请人工核对")
				return nil
			}
			return err
		}
	}
	return nil
}
