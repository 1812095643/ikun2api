package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MACOS-DO/sub4api/internal/service"
)

type responsesWebSearchReplayRepository struct{ db *sql.DB }

// 以原始字节保存已支付的搜索结果，避免数据库重编码导致重放内容变化。
type responsesWebSearchReplayPayload struct {
	Call    []byte   `json:"call,omitempty"`
	Result  []byte   `json:"result,omitempty"`
	Pending [][]byte `json:"pending,omitempty"`
	Alias   string   `json:"alias,omitempty"`
}

func NewResponsesWebSearchReplayRepository(db *sql.DB) service.ResponsesWebSearchReplayRepository {
	return &responsesWebSearchReplayRepository{db: db}
}

func (r *responsesWebSearchReplayRepository) Put(ctx context.Context, scope, id string, entry service.ResponsesWebSearchReplayRecord) error {
	if scope == "" || id == "" {
		return errors.New("search replay requires authenticated scope and id")
	}
	payload := responsesWebSearchReplayPayload{Call: entry.Call, Result: entry.Result, Alias: entry.Alias}
	if entry.Pending != nil {
		payload.Pending = make([][]byte, len(entry.Pending))
		for i := range entry.Pending {
			payload.Pending[i] = entry.Pending[i]
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode search replay: %w", err)
	}
	result, err := r.db.ExecContext(ctx, `INSERT INTO responses_web_search_replays
		(scope, replay_id, fingerprint, payload, has_evidence)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (scope, replay_id) DO UPDATE
		SET replay_id = EXCLUDED.replay_id
		WHERE responses_web_search_replays.expires_at > CURRENT_TIMESTAMP
		  AND responses_web_search_replays.fingerprint = EXCLUDED.fingerprint
		  AND responses_web_search_replays.payload = EXCLUDED.payload
		  AND responses_web_search_replays.has_evidence = EXCLUDED.has_evidence`,
		scope, id, entry.Fingerprint[:], encoded, len(entry.Call) > 0 && len(entry.Result) > 0)
	if err != nil {
		return fmt.Errorf("persist search replay: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("search replay id has expired or belongs to different evidence")
	}
	return nil
}

const responsesWebSearchReplayColumns = "replay_id, fingerprint, payload, created_at, expires_at"

func (r *responsesWebSearchReplayRepository) Get(ctx context.Context, scope, id string) (*service.ResponsesWebSearchReplayRecord, error) {
	entry, err := scanResponsesWebSearchReplay(r.db.QueryRowContext(ctx,
		`SELECT `+responsesWebSearchReplayColumns+` FROM responses_web_search_replays
		WHERE scope = $1 AND replay_id = $2 AND expires_at > CURRENT_TIMESTAMP`, scope, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return entry, err
}

func (r *responsesWebSearchReplayRepository) FindByFingerprint(ctx context.Context, scope string, fingerprint [32]byte) ([]service.ResponsesWebSearchReplayRecord, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+responsesWebSearchReplayColumns+` FROM responses_web_search_replays
		WHERE scope = $1 AND fingerprint = $2 AND has_evidence AND expires_at > CURRENT_TIMESTAMP
		LIMIT 2`, scope, fingerprint[:])
	if err != nil {
		return nil, fmt.Errorf("find search replay: %w", err)
	}
	defer rows.Close()
	entries := make([]service.ResponsesWebSearchReplayRecord, 0, 2)
	for rows.Next() {
		entry, err := scanResponsesWebSearchReplay(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}
	return entries, rows.Err()
}

func scanResponsesWebSearchReplay(row interface{ Scan(...any) error }) (*service.ResponsesWebSearchReplayRecord, error) {
	var entry service.ResponsesWebSearchReplayRecord
	var fingerprint, encoded []byte
	if err := row.Scan(&entry.ID, &fingerprint, &encoded, &entry.CreatedAt, &entry.ExpiresAt); err != nil {
		return nil, err
	}
	if len(fingerprint) != len(entry.Fingerprint) {
		return nil, errors.New("invalid stored search replay fingerprint")
	}
	copy(entry.Fingerprint[:], fingerprint)
	var payload responsesWebSearchReplayPayload
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return nil, fmt.Errorf("decode search replay: %w", err)
	}
	entry.Call, entry.Result, entry.Alias = payload.Call, payload.Result, payload.Alias
	if payload.Pending != nil {
		entry.Pending = make([]json.RawMessage, len(payload.Pending))
		for i := range payload.Pending {
			entry.Pending[i] = payload.Pending[i]
		}
	}
	return &entry, nil
}

func (r *responsesWebSearchReplayRepository) DeleteExpired(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	result, err := r.db.ExecContext(ctx, `WITH expired AS (
		SELECT scope, replay_id FROM responses_web_search_replays
		WHERE expires_at <= CURRENT_TIMESTAMP ORDER BY expires_at
		LIMIT $1 FOR UPDATE SKIP LOCKED
	)
	DELETE FROM responses_web_search_replays AS replay USING expired
	WHERE replay.scope = expired.scope AND replay.replay_id = expired.replay_id`, limit)
	if err != nil {
		return 0, fmt.Errorf("delete expired search replays: %w", err)
	}
	return result.RowsAffected()
}
