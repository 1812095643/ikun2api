package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const liveStates = "'queued','running','waiting_input','paused_auth'"

func (s *store) claim(ctx context.Context, agent string, slots int) (l lease, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		now := nowMS()
		var running, blocked int
		if err := tx.QueryRowContext(ctx, `SELECT count(*),COALESCE(sum(agent=?),0) FROM runs WHERE state='running'`, agent).Scan(&running, &blocked); err != nil {
			return err
		}
		if running >= slots || blocked > 0 {
			return ErrNotFound
		}
		var expiry, activeSince, elapsed int64
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT r.task,t.conversation,r.agent,c.owner,r.session_id,r.token_version,r.session_exp,
			r.revision,r.config,r.generation,t.active_since,t.elapsed,COALESCE(o.binding,''),COALESCE(o.platform='feishu_group',0),
			t.allow_handoff AND (SELECT count(*) FROM runs WHERE task=r.task)=1
			FROM runs r JOIN tasks t ON t.id=r.task JOIN conversations c ON c.id=t.conversation
			LEFT JOIN im_origins o ON o.task=r.task
			WHERE r.state='queued' AND (?='' OR r.agent=?) AND NOT EXISTS (
				SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',r.agent))
			ORDER BY r.enqueued,r.task,r.agent LIMIT 1`, agent, agent).Scan(&l.task, &l.conversation, &l.agent, &l.session.UserID, &l.session.ID,
			&l.session.Version, &expiry, &l.revision, &raw, &l.generation, &activeSince, &elapsed, &l.session.binding, &l.group, &l.handoff)
		if err != nil {
			return lookup(err)
		}
		if err = json.Unmarshal([]byte(raw), &l.cfg); err != nil {
			return err
		}
		l.session.ExpiresAt = time.UnixMilli(expiry)
		l.generation++
		if activeSince == 0 {
			activeSince = now
		}
		if l.cfg.TimeoutSeconds > 0 {
			limit := int64(^uint64(0) >> 1)
			seconds := int64(l.cfg.TimeoutSeconds)
			if seconds > limit/1000 {
				l.deadline = limit
			} else {
				duration := seconds * 1000
				if elapsed >= duration {
					l.deadline = now
				} else if activeSince > limit-(duration-elapsed) {
					l.deadline = limit
				} else {
					l.deadline = activeSince + duration - elapsed
				}
			}
		}
		if l.deadline > 0 && l.deadline <= now {
			l.terminal = true
			return recordFinish(ctx, tx, l, "failed", "任务处理时间已用完", "", now)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE tasks SET active_since=? WHERE id=?", activeSince, l.task); err != nil {
			return err
		}
		leaseUntil := now + leaseMS
		if l.deadline > 0 {
			leaseUntil = min(leaseUntil, l.deadline)
		}
		_, err = tx.ExecContext(ctx, `UPDATE runs SET state='running',phase='preparing',draft='',detail='',updated=?,generation=?,
			lease_until=?,deadline=?,starts=starts+1 WHERE task=? AND agent=?`, now, l.generation, leaseUntil, l.deadline, l.task, l.agent)
		if err != nil {
			return err
		}
		if l.generation == 1 {
			if err = saveStep(ctx, tx, l, "phase", "开始处理"); err != nil {
				return err
			}
		}
		return emitTask(ctx, tx, l.task)
	})
	return
}

// 旧执行者、停用后回包和到期租约都不能更新状态；检查与写入在同一事务。
func fence(ctx context.Context, tx *sql.Tx, l lease) error {
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runs WHERE task=? AND agent=? AND
		generation=? AND state='running' AND lease_until>?)`, l.task, l.agent, l.generation, nowMS()).Scan(&active); err != nil {
		return err
	}
	if !active {
		return ErrLease
	}
	return nil
}

func (s *store) live(ctx context.Context, l lease) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return activeLease(ctx, tx, l) })
}

func activeLease(ctx context.Context, tx *sql.Tx, l lease) error {
	if err := fence(ctx, tx, l); err != nil {
		return err
	}
	if !l.session.ExpiresAt.After(time.Now()) {
		return ErrSession
	}
	var matches bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM agent_settings WHERE owner=? AND agent=? AND revision=?)",
		l.session.UserID, l.agent, l.revision).Scan(&matches); err != nil {
		return err
	}
	if !matches {
		return ErrConflict
	}
	return nil
}

func (s *store) renew(ctx context.Context, l lease) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := fence(ctx, tx, l); err != nil {
			return err
		}
		until := nowMS() + leaseMS
		if l.deadline > 0 {
			until = min(until, l.deadline)
		}
		_, err := tx.ExecContext(ctx, "UPDATE runs SET lease_until=? WHERE task=? AND agent=?", until, l.task, l.agent)
		return err
	})
}

func (s *store) phase(ctx context.Context, l lease, phase string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(sum(steps),0) FROM runs WHERE task=?", l.task).Scan(&count); err != nil {
			return err
		}
		if l.cfg.MaxSteps > 0 && count >= l.cfg.MaxSteps {
			return ErrSteps
		}
		if err := archiveDraft(ctx, tx, l); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET phase=?,draft='',updated=?,steps=steps+1 WHERE task=? AND agent=?`,
			phase, nowMS(), l.task, l.agent); err != nil {
			return err
		}
		return emitTask(ctx, tx, l.task)
	})
}

func (s *store) delta(ctx context.Context, l lease, text string) error {
	if !validText(text, maxReply, true) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE runs SET draft=draft||? WHERE task=? AND agent=?
			AND length(CAST(draft AS BLOB))+?<=?`, text, l.task, l.agent, len(text), maxReply)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return ErrInput
		}
		return emit(ctx, tx, l.conversation, "reply_delta", map[string]string{"task_id": l.task, "agent": l.agent, "text": text})
	})
}

func settleClock(ctx context.Context, tx *sql.Tx, task string, stoppedAt int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE tasks SET elapsed=elapsed+max(0,?-active_since),active_since=0
		WHERE id=? AND active_since>0 AND NOT EXISTS(SELECT 1 FROM runs WHERE task=tasks.id AND state='running')`,
		stoppedAt, task)
	return err
}

func (s *store) finish(ctx context.Context, l lease, state, detail, result string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		check := activeLease
		if state == "paused_auth" || state == "failed" {
			check = fence
		}
		if err := check(ctx, tx, l); err != nil {
			return err
		}
		return recordFinish(ctx, tx, l, state, detail, result, nowMS())
	})
}

func recordFinish(ctx context.Context, tx *sql.Tx, l lease, state, detail, result string, now int64) error {
	question := ""
	phase := ""
	if state == "failed" || state == "paused_auth" || state == "review_required" {
		if err := archiveDraft(ctx, tx, l); err != nil {
			return err
		}
		if state == "paused_auth" {
			if err := saveStep(ctx, tx, l, "phase", detail); err != nil {
				return err
			}
		}
	}
	if state == "waiting_input" {
		question = result
		if err := saveStep(ctx, tx, l, "question", question); err != nil {
			return err
		}
		if len(l.questionOptions) > 0 {
			options, err := json.Marshal(l.questionOptions)
			if err != nil {
				return err
			}
			phase = "options"
			if l.creditChoice {
				phase = "credit_choice"
			}
			question = string(options) + "\n" + result
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE runs SET state=?,phase=?,detail=?,question=?,draft='',lease_until=0,updated=? WHERE task=? AND agent=?`,
		state, phase, detail, question, now, l.task, l.agent); err != nil {
		return err
	}
	if (state == "completed" || state == "waiting_input") && result != "" {
		if err := addMessage(ctx, tx, l.conversation, l.task, l.agent, result); err != nil {
			return err
		}
	}
	if err := settleClock(ctx, tx, l.task, now); err != nil {
		return err
	}
	return emitTask(ctx, tx, l.task)
}

func (s *store) handoff(ctx context.Context, l lease, agent, brief string, calls ...*toolCall) error {
	if !isAgent(agent) || l.agent == agent || !validText(brief, 2048, false) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		var allow bool
		var count, outstanding int
		if err := tx.QueryRowContext(ctx, `SELECT allow_handoff,(SELECT count(*) FROM runs WHERE task=tasks.id),
			(SELECT count(*) FROM runs WHERE state IN (`+liveStates+`)) FROM tasks WHERE id=?`, l.task).Scan(&allow, &count, &outstanding); err != nil {
			return err
		}
		if !allow || count != 1 {
			return ErrConflict
		}
		if outstanding > maxQueue {
			return ErrQueue
		}
		if err := s.admit(ctx, tx); err != nil {
			return err
		}
		now := nowMS()
		if err := insertRun(ctx, tx, l.session, l.task, agent, now); err != nil {
			return err
		}
		// 交接是模型发起的，不继承另一位助理的免确认权限。
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET config=json_set(config,'$.permission','confirm')
			WHERE task=? AND agent=? AND json_extract(config,'$.permission')='full'`, l.task, agent); err != nil {
			return err
		}
		if len(calls) > 0 {
			value, _ := json.Marshal(map[string]string{"agent": agent})
			if err := saveReceipt(ctx, tx, l, toolEvent{TaskID: l.task, Agent: l.agent, Actor: l.session.UserID, Invocation: calls[0].ID, Name: "handoff", Success: true, Result: value}); err != nil {
				return err
			}
		}
		var name string
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(json_extract(config,'$.name'),'') FROM runs WHERE task=? AND agent=?", l.task, agent).Scan(&name); err != nil {
			return err
		}
		notice := "交接给 " + supportName(agent, ModelConfig{Name: name}) + "：" + brief
		if err := addMessage(ctx, tx, l.conversation, l.task, l.agent, notice); err != nil {
			return err
		}
		if err := saveStep(ctx, tx, l, "handoff", notice); err != nil {
			return err
		}
		return recordFinish(ctx, tx, l, "completed", "已交接", "", now)
	})
}

func (s *store) resume(ctx context.Context, session Session, task, agent, text string, expected int64) error {
	if !validID(task) || !isAgent(agent) || !validText(text, maxText, true) || expected <= 0 {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var cid, state, initialPermission string
		var updated int64
		var paused bool
		err := tx.QueryRowContext(ctx, `SELECT t.conversation,r.state,r.updated,COALESCE(json_extract(r.config,'$.permission'),''),
			EXISTS(SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',r.agent))
			FROM runs r JOIN tasks t ON t.id=r.task JOIN conversations c ON c.id=t.conversation
			WHERE r.task=? AND r.agent=? AND c.owner=? AND r.phase NOT IN ('approval','confirming')`, task, agent, session.UserID).Scan(&cid, &state, &updated, &initialPermission, &paused)
		if err != nil {
			return lookup(err)
		}
		if paused {
			return ErrPaused
		}
		// 网页补充原私聊任务时仍沿用原来的限时授权；不能用新会话绕过撤销或延长有效期。
		var binding string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT binding FROM im_origins WHERE task=?),'')`, task).Scan(&binding); err != nil {
			return err
		}
		if binding != "" {
			b, e := readBinding(ctx, tx, binding)
			if e != nil || !b.live() || b.Owner != session.UserID || (session.binding != "" && session.binding != binding) {
				return ErrSession
			}
			session = b.session()
		} else if session.binding != "" {
			return ErrSession
		}
		if expected != updated || (state != "waiting_input" && state != "paused_auth") {
			return ErrConflict
		}
		if state == "waiting_input" && !validText(text, maxText, false) {
			return ErrInput
		}
		if err = s.admit(ctx, tx); err != nil {
			return err
		}
		cfg, rev, err := loadConfig(ctx, tx, session.UserID, agent)
		if err != nil {
			return err
		}
		if cfg.Permission == "full" && initialPermission != "full" {
			cfg.Permission = "confirm"
		}
		if state == "waiting_input" {
			if err := chooseCreditMethod(ctx, tx, session, task, agent, text, cfg.Permission); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		now := max(nowMS(), updated+1)
		if text != "" {
			if err = saveStep(ctx, tx, lease{conversation: cid, task: task, agent: agent}, "supplement", text); err != nil {
				return err
			}
			if err = addMessage(ctx, tx, cid, task, "", text); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE runs SET state='queued',phase='',draft='',detail='',question='',updated=?,enqueued=?,
			session_id=?,token_version=?,session_exp=?,revision=?,config=? WHERE task=? AND agent=?`,
			now, now, session.ID, session.Version, session.ExpiresAt.UnixMilli(), rev, string(raw), task, agent)
		if err != nil {
			return err
		}
		return emitTask(ctx, tx, task)
	})
}

func (s *store) stop(ctx context.Context, owner int64, task, agent string) error {
	if !validID(task) || agent != "" && !isAgent(agent) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var cid string
		if err := tx.QueryRowContext(ctx, `SELECT t.conversation FROM tasks t JOIN conversations c ON c.id=t.conversation
			WHERE t.id=? AND c.owner=?`, task, owner).Scan(&cid); err != nil {
			return lookup(err)
		}
		return stopWhere(ctx, tx, "task=? AND (?='' OR agent=?)", task, agent, agent)
	})
}

func stopWhere(ctx context.Context, tx *sql.Tx, where string, args ...any) error {
	now := nowMS()
	rows, err := tx.QueryContext(ctx, `UPDATE runs SET state='stopped',phase='',question='',draft='',detail='已停止未执行部分',
		lease_until=0,updated=? WHERE (state IN (`+liveStates+`) OR state='review_required' AND phase='confirming') AND `+where+" RETURNING task", append([]any{now}, args...)...)
	ids, err := collect(rows, err, func(r *sql.Rows, x *string) error { return r.Scan(x) })
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if err = settleClock(ctx, tx, id, now); err != nil {
			return err
		}
		if err = emitTask(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) control(ctx context.Context, agent string, paused bool) error {
	if agent != "reports" && agent != "all" && !isAgent(agent) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := reportCutoff(ctx, tx, agent); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE controls SET paused=? WHERE agent=?", paused, agent); err != nil {
			return err
		}
		if paused {
			if _, err := tx.ExecContext(ctx, "DELETE FROM ticket_jobs WHERE agent=? OR ?='all'", agent, agent); err != nil {
				return err
			}
			return stopWhere(ctx, tx, "(?='all' OR agent=?)", agent, agent)
		}
		return nil
	})
}
