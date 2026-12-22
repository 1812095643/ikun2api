package adminassistant

import (
	"context"
	"database/sql"
	"strings"
)

// 通知配置更新与外发提交共享同一把门闩，避免配置撤销和新请求交错。
func (r *Runtime) ChangeIMChannel(ctx context.Context, channel string, change func() error) error {
	if r == nil || r.store == nil {
		return change()
	}
	r.decisions.Lock()
	defer r.decisions.Unlock()
	r.imGate.Lock()
	defer r.imGate.Unlock()
	if err := change(); err != nil {
		return err
	}
	rows, err := r.store.db.QueryContext(ctx, "SELECT id FROM im_bindings WHERE channel=?", channel)
	bindings, err := collect(rows, err, func(row *sql.Rows, id *string) error { return row.Scan(id) })
	if err != nil {
		return ErrUnavailable
	}
	if len(bindings) > 0 {
		marks := strings.TrimRight(strings.Repeat("?,", len(bindings)), ",")
		args := make([]any, len(bindings))
		var tasks []string
		for i := range bindings {
			args[i] = bindings[i]
		}
		if err = r.store.tx(ctx, func(tx *sql.Tx) error {
			rows, e := tx.QueryContext(ctx, "SELECT DISTINCT task FROM im_origins WHERE binding IN ("+marks+")", args...)
			tasks, e = collect(rows, e, func(row *sql.Rows, id *string) error { return row.Scan(id) })
			if e != nil {
				return e
			}
			if len(tasks) > 0 {
				taskMarks := strings.TrimRight(strings.Repeat("?,", len(tasks)), ",")
				taskArgs := make([]any, len(tasks))
				for i := range tasks {
					taskArgs[i] = tasks[i]
				}
				if e = stopWhere(ctx, tx, "task IN ("+taskMarks+")", taskArgs...); e != nil {
					return e
				}
			}
			_, e = tx.ExecContext(ctx, "DELETE FROM im_bindings WHERE channel=?", channel)
			return e
		}); err != nil {
			return ErrUnavailable
		}
		for _, task := range tasks {
			r.interrupt(task, "")
			r.cancelReview(task, "")
		}
	}
	if peer := r.imPeer(channel); peer != nil {
		peer.cancel()
		r.imConnections.Delete(channel)
	}
	return nil
}
