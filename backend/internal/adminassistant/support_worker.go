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
	parent := r.ctx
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
	if reason := q.riskReason(); reason != "" {
		r.markManual(*j, reason)
		return nil
	}
	if q.HasImage {
		q.ImageIssue, err = w.readSupportImages(ctx, j, cfg)
		if err != nil {
			return err
		}
	}
	items, err := q.matches(ctx, r.db)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return ErrNoKnowledge
	}
	if len(items) > 1 && (q.HasImage || items[0].exact && items[1].exact) && items[0].score == items[1].score && items[0].Content != items[1].Content {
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
		// 审稿模式和管理员手动重试都只生成草稿，公开指引不额外消耗模型额度。
		j.Content = guideAnswer(items)
	}
	if automatic && q.HasImage {
		// 仅在整句命中获准问法时留存匹配依据，供发送事务重新检索；图中原文不入库。
		j.ImageMatch = normalizedQuestion(q.ImageIssue)
	} else if !automatic && q.HasImage && len(items) == 1 && items[0].exact {
		// 仅审稿模式直接提供已发布答案，无需为了改写再请求一次模型。
		j.Content = items[0].Content
	} else if j.Content == "" {
		var allowed []int
		if j.allowAuto && !q.HasImage {
			allowed = q.approvedAnswers(items)
		}
		req, e := ticketPrompt(cfg, q, items, allowed)
		if e != nil {
			return e
		}
		j.Content, e = w.supportRound(ctx, j, cfg, req)
		if e != nil {
			return e
		}
		if len(allowed) > 0 && strings.HasPrefix(j.Content, "{") {
			var selection struct {
				Answers []int `json:"answers"`
			}
			if decodeStrict([]byte(j.Content), &selection) != nil || len(selection.Answers) == 0 {
				return ErrNoKnowledge
			}
			j.Choices = selection.Answers
			j.Content = q.autoAnswer(items, j.Choices...)
			automatic = j.Content != ""
		}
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

// 识图与起草走同一条受限通道。每一轮在转发前复核消息、配置、工作状态和预算，不授予管理工具。
func (w *worker) supportRound(ctx context.Context, j *ticketJob, cfg ModelConfig, req roundRequest) (string, error) {
	r := w.r
	if len(req.Tools) != 0 {
		return "", ErrTool
	}
	vision := len(req.visual) > 0
	if vision && (req.Prompt != supportImagePrompt || len(req.visual) != len(j.ImageIDs)) {
		return "", ErrTool
	}
	conn, err := w.dial(ctx)
	if err != nil {
		return "", ErrWorker
	}
	answer, err := exchange(ctx, conn, w.gateway, req, func(c context.Context) (string, error) {
		if !r.CanRun() {
			return "", ErrUnavailable
		}
		question, e := j.question(c, r.db, false)
		if e != nil {
			return "", e
		}
		if question.riskReason() != "" || vision && !question.HasImage {
			return "", ErrConflict
		}
		if !vision {
			if e = j.verifySources(c, r.db); e != nil {
				return "", e
			}
		}
		key, e := r.key(c, j.owner, cfg)
		if e != nil {
			return "", e
		}
		e = r.store.tx(c, func(tx *sql.Tx) error {
			var current bool
			if e := tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM ticket_jobs j JOIN agent_settings a ON a.owner=j.owner
				AND a.agent=j.agent AND a.revision=j.config_rev WHERE j.id=? AND j.state='working'
				AND NOT EXISTS(SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',j.agent)))`, j.ID).Scan(&current); e != nil {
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
	if err != nil {
		return "", err
	}
	if answer.Kind != "done" || answer.Call != nil {
		return "", ErrTool
	}
	return strings.TrimSpace(answer.Text), nil
}
