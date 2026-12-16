package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

// 评估窗口为 20 分钟。相同额度定期补一个新鲜样本，持续告警不会被静默关闭。
const quotaHeartbeat = 15 * time.Minute

type quotaSnapshot struct {
	Key  string             `json:"key"`
	At   int64              `json:"at"`
	Body domain.Observation `json:"body"`
}

func isQuotaSnapshot(o domain.Observation) bool {
	return o.Kind == "quota.snapshot" && o.Quality == domain.Fresh && o.UserID > 0 &&
		(o.Source == "postgres.balances" || o.Source == "postgres.subscriptions")
}

func newQuotaSnapshot(o domain.Observation) quotaSnapshot {
	key := fmt.Sprintf("quota-snapshot:%s:%s:%d:%s", o.Site, o.Source, o.UserID, o.TaskID)
	at := o.OccurredAt.UnixMilli()
	fingerprint, _ := json.Marshal(struct {
		Key     string             `json:"key"`
		At      int64              `json:"at"`
		Metrics map[string]float64 `json:"metrics"`
	}{key, at, o.Metrics})
	body := o
	body.EventID = fmt.Sprintf("quota:%x", sha256.Sum256(fingerprint))
	return quotaSnapshot{Key: key, At: at, Body: body}
}

func saveQuotaSnapshots(ctx context.Context, tx *sql.Tx, rows []quotaSnapshot) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	// 同一轮每个资金来源只有一条记录。状态与观测、游标同事务提交，跨进程和重试都能去重。
	_, err = tx.ExecContext(ctx, `WITH samples AS (
		SELECT key, at, body, jsonb_build_object('at', at, 'metrics', body->'metrics') AS state
		FROM jsonb_to_recordset($1::jsonb) AS x(key text, at bigint, body jsonb)
	), changed AS (
		INSERT INTO ops_monitor_rule_state AS prev(key, body)
		SELECT key, state FROM samples
		ON CONFLICT(key) DO UPDATE SET body=excluded.body
		WHERE (excluded.body->>'at')::bigint > (prev.body->>'at')::bigint AND (
			prev.body->'metrics' IS DISTINCT FROM excluded.body->'metrics' OR
			(excluded.body->>'at')::bigint >= (prev.body->>'at')::bigint + $2)
		RETURNING key
	)
	INSERT INTO ops_monitor_observations(source,event_id,occurred,body)
	SELECT body->>'source_id',body->>'source_event_id',at,body FROM samples JOIN changed USING(key)
	ON CONFLICT DO NOTHING`, string(raw), quotaHeartbeat.Milliseconds())
	return err
}

func (s *Store) RefreshQuotaIncident(ctx context.Context, i domain.Incident, f domain.Finding) error {
	i.LastFault = f.At
	if f.At.After(i.LastSeen) {
		i.LastSeen = f.At
	}
	i.Explanation = f.Explanation
	if i.Sample != nil {
		i.Sample.At = f.At
	}
	b, err := json.Marshal(i)
	if err != nil {
		return err
	}
	// 不推进操作版本。人工确认、静默或关闭若已抢先提交，不用旧快照覆盖。
	_, err = s.db.ExecContext(ctx, `UPDATE ops_monitor_incidents SET updated=GREATEST(updated,$2),body=$3
		WHERE id=$1 AND body->>'status'='firing' AND (body->>'revision')::int=$4
		AND (body->>'last_fault')::timestamptz < $5`, i.ID, f.At.UnixMilli(), string(b), i.Revision, f.At)
	return err
}
