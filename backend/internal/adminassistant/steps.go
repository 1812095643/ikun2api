package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
)

// 仅记录可见正文与操作节点；不保存模型请求、隐藏推理或完整审批参数。
type taskStep struct {
	Seq     int64      `json:"seq,omitempty"`
	TaskID  string     `json:"task_id"`
	Agent   string     `json:"agent"`
	Kind    string     `json:"kind"`
	Text    string     `json:"text,omitempty"`
	Created int64      `json:"created_at_ms"`
	Receipt *toolEvent `json:"receipt,omitempty"`
}

type stepPage struct {
	Items []taskStep `json:"items"`
	More  bool       `json:"more"`
}

func saveStep(ctx context.Context, tx *sql.Tx, l lease, kind, text string) error {
	return emitStep(ctx, tx, l, taskStep{TaskID: l.task, Agent: l.agent, Kind: kind, Text: text, Created: nowMS()})
}

func saveReceipt(ctx context.Context, tx *sql.Tx, l lease, event toolEvent) error {
	if strings.HasPrefix(event.Name, "admin_") {
		if spec, ok := agenttools.Find(event.Name); ok {
			event.Label, _, _ = strings.Cut(spec.Description, "。")
			event.Label, _, _ = strings.Cut(event.Label, "；")
		}
	}
	event.Created = nowMS()
	raw, err := json.Marshal(event)
	if err != nil || len(raw) > 64<<10 {
		return ErrLarge
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO tool_receipts(task,invocation,created,receipt) VALUES(?,?,?,?)", l.task, event.Invocation, event.Created, string(raw)); err != nil {
		return err
	}
	return emitStep(ctx, tx, l, taskStep{TaskID: l.task, Agent: l.agent, Kind: "tool", Receipt: &event, Created: event.Created})
}

func emitStep(ctx context.Context, tx *sql.Tx, l lease, step taskStep) error {
	var invocation any
	var err error
	if step.Receipt != nil {
		invocation = step.Receipt.Invocation
		err = emit(ctx, tx, l.conversation, "tool", step.Receipt)
	} else {
		err = emit(ctx, tx, l.conversation, "step", step)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO task_steps(task,seq,agent,kind,text,invocation,created)
		SELECT ?,seq,?,?,?,?,? FROM conversations WHERE id=?`, l.task, l.agent, step.Kind, step.Text, invocation, step.Created, l.conversation)
	return err
}

// 在切换工具前固化本轮已经展示的文字，不让下一轮 draft 抹掉它，也不把它当作最终答复。
func archiveDraft(ctx context.Context, tx *sql.Tx, l lease) error {
	var draft string
	if err := tx.QueryRowContext(ctx, "SELECT draft FROM runs WHERE task=? AND agent=?", l.task, l.agent).Scan(&draft); err != nil {
		return err
	}
	if strings.TrimSpace(draft) == "" {
		return nil
	}
	return saveStep(ctx, tx, l, "note", draft)
}

// 仅在打开过程时分批读取，避免把每次查询的结果重复塞进会话快照和每个状态事件。
func (s *store) steps(ctx context.Context, owner int64, task string, before int64) (stepPage, error) {
	const pageSize = 16
	var page stepPage
	if !validID(task) || before < 1 {
		return page, ErrInput
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var owned bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks t JOIN conversations c ON c.id=t.conversation
			WHERE t.id=? AND c.owner=?)`, task, owner).Scan(&owned); err != nil {
			return err
		}
		if !owned {
			return ErrNotFound
		}
		rows, err := tx.QueryContext(ctx, `SELECT s.seq,s.agent,s.kind,s.text,s.created,r.receipt
			FROM task_steps s LEFT JOIN tool_receipts r ON r.invocation=s.invocation AND r.task=s.task
			WHERE s.task=? AND s.seq<? ORDER BY s.seq DESC LIMIT ?`, task, before, pageSize+1)
		page.Items, err = collect(rows, err, func(row *sql.Rows, step *taskStep) error {
			var raw []byte
			step.TaskID = task
			if err := row.Scan(&step.Seq, &step.Agent, &step.Kind, &step.Text, &step.Created, &raw); err != nil {
				return err
			}
			if step.Kind == "tool" {
				return json.Unmarshal(raw, &step.Receipt)
			}
			return nil
		})
		if len(page.Items) > pageSize {
			page.More = true
			page.Items = page.Items[:pageSize]
		}
		slices.Reverse(page.Items)
		return err
	})
	return page, err
}
