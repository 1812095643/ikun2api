package accounttimer

import (
	"context"
	"encoding/json"

	"github.com/lib/pq"
)

// 按当前页一次读取定时任务。分别聚合两类计划，避免多条测试计划重复展开同一条启停任务。
func (s *Store) Summaries(ctx context.Context, ids []int64) (map[int64]json.RawMessage, error) {
	const query = `
SELECT a.id, json_build_object(
  'tasks', COALESCE((
    SELECT json_agg(json_build_object('action', t.action, 'execute_at', t.execute_at) ORDER BY t.execute_at)
    FROM account_schedulable_timers t WHERE t.account_id = a.id AND t.status = 'pending'
  ), '[]'::json),
  'recurring', (
    SELECT json_build_object('timezone', r.timezone, 'weekdays_only', r.weekdays_only, 'periods', r.periods)
    FROM account_schedulable_recurring r WHERE r.account_id = a.id AND r.enabled
  ),
  'tests', COALESCE((
    SELECT json_agg(json_build_object('id', p.id, 'model_id', p.model_id, 'cron_expression', p.cron_expression, 'enabled', p.enabled) ORDER BY p.id)
    FROM scheduled_test_plans p WHERE p.account_id = a.id
  ), '[]'::json)
) FROM accounts a WHERE a.id = ANY($1::bigint[]) AND a.deleted_at IS NULL`
	rows, err := s.DB.QueryContext(ctx, query, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]json.RawMessage, len(ids))
	for rows.Next() {
		var id int64
		var summary []byte
		if err := rows.Scan(&id, &summary); err != nil {
			return nil, err
		}
		result[id] = summary
	}
	return result, rows.Err()
}
