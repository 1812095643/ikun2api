package adminassistant

import (
	"context"
	"database/sql"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
)

func (s *store) recover(ctx context.Context, ledger *sql.DB) error {
	now := nowMS()
	rows, err := s.db.QueryContext(ctx, `SELECT r.task,t.conversation,r.agent,r.lease_until,r.starts,r.session_exp,r.generation,r.deadline
		FROM runs r JOIN tasks t ON t.id=r.task WHERE r.state='running' AND r.lease_until<=? ORDER BY r.lease_until`, now)
	type stale struct {
		lease
		until, starts, expiry int64
	}
	items, err := collect(rows, err, func(r *sql.Rows, v *stale) error {
		return r.Scan(&v.task, &v.conversation, &v.agent, &v.until, &v.starts, &v.expiry, &v.generation, &v.deadline)
	})
	if err != nil {
		return err
	}
	for _, item := range items {
		state, detail := "queued", "上次执行中断，正在重新排队"
		if item.starts >= 4 {
			state, detail = "failed", "执行环境多次中断，请重新派发"
		}
		if item.expiry <= now {
			state, detail = "paused_auth", ErrSession.Error()
		}
		if item.until >= item.deadline {
			state, detail = "failed", ErrTimeout.Error()
		}
		if ledger != nil {
			// 只有唯一协调器的恢复循环能将过期租约重新入队。先撤销崩溃前的授权，
			// 再检查执行凭证；账本不可用时保留原状态，不能直接重跑。
			auth, err := agenttools.NewExecutionLedger(ledger)
			if err != nil {
				return err
			}
			if err := auth.RevokeTaskAuthorization(ctx, item.task, item.agent, time.Now()); err != nil {
				return err
			}
			var uncertain bool
			if err = ledger.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM admin_ai_tool_operations
				WHERE task_id=$1 AND agent_id=$2 AND status IN ('executing','uncertain','completed'))`, item.task, item.agent).Scan(&uncertain); err != nil {
				return err
			}
			if uncertain {
				state, detail = "review_required", "已有写入记录，需要人工核实；不会自动重放"
			}
		}
		err = s.tx(ctx, func(tx *sql.Tx) error {
			var unchanged bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM runs WHERE task=? AND agent=? AND state='running' AND lease_until=? AND generation=?)",
				item.task, item.agent, item.until, item.generation).Scan(&unchanged); err != nil {
				return err
			}
			if !unchanged {
				return nil
			}
			return recordFinish(ctx, tx, item.lease, state, detail, "", item.until)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *store) beginRound(ctx context.Context, l lease) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		if err := s.reserveRound(ctx, tx, l.session.UserID, l.agent, l.cfg); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE runs SET rounds=rounds+1,phase='thinking',draft='',updated=?
			WHERE task=? AND agent=? AND rounds<?`, nowMS(), l.task, l.agent, maxRounds)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSteps
		}
		return emitTask(ctx, tx, l.task)
	})
}

// 群聊与坐席共用日、月预算。提交前预留整轮上限，超时不返还。
func (s *store) reserveRound(ctx context.Context, tx *sql.Tx, owner int64, agent string, cfg ModelConfig) error {
	now := time.Now()
	day := now.Format("2006-01-02")
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if err := s.admit(ctx, tx); err != nil {
		return err
	}
	var daily, monthly int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(reserved) FILTER(WHERE day=?),0),COALESCE(sum(reserved),0)
			FROM token_budgets WHERE owner=? AND agent=? AND day>=? AND day<?`,
		day, owner, agent, start.Format("2006-01-02"), start.AddDate(0, 1, 0).Format("2006-01-02")).Scan(&daily, &monthly); err != nil {
		return err
	}
	reserve := int64(cfg.ContextTokens)
	if daily+reserve > cfg.DailyTokens || monthly+reserve > cfg.MonthlyTokens {
		return ErrBudget
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO token_budgets VALUES(?,?,?,?) ON CONFLICT(owner,agent,day)
			DO UPDATE SET reserved=reserved+excluded.reserved`, owner, agent, day, reserve)
	return err
}
