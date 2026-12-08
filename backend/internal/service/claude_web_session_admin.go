package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/google/uuid"
)

const ClaudeWebSessionBatchLimit = 100

var errClaudeWebSessionNotFound = infraerrors.NotFound("CLAUDE_WEB_SESSION_NOT_FOUND", "此账号下没有这条会话")

type ClaudeWebSessionSummary struct {
	ID                string     `json:"id"`
	WebID             string     `json:"web_id"`
	Model             string     `json:"model"`
	TurnCount         int64      `json:"turn_count"`
	PendingCount      int64      `json:"pending_count"`
	CreatedAt         time.Time  `json:"created_at"`
	LastActivityAt    time.Time  `json:"last_activity_at"`
	VerifyRequestedAt *time.Time `json:"verify_requested_at,omitempty"`
	ClosedAt          *time.Time `json:"closed_at,omitempty"`
}

type ClaudeWebSessionTurnSummary struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ClaudeWebSessionActionResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (s *SettingService) ClaudeWebSessionStore() *ClaudeWebService {
	return s.claudeWeb
}

func (s *ClaudeWebService) validateSessionAdminAccount(account *Account) error {
	if !account.IsClaudeWeb() {
		return infraerrors.BadRequest("CLAUDE_WEB_ACCOUNT_REQUIRED", "请选择 Anthropic Web 账号")
	}
	if s == nil || s.db == nil {
		return infraerrors.ServiceUnavailable("CLAUDE_WEB_SESSION_STORE_UNAVAILABLE", "Web 会话存储尚未就绪")
	}
	return nil
}

func (s *ClaudeWebService) ListAccountSessions(ctx context.Context, account *Account, search, state string, limit, offset int) ([]ClaudeWebSessionSummary, int64, error) {
	if err := s.validateSessionAdminAccount(account); err != nil {
		return nil, 0, err
	}
	search = strings.ToLower(strings.TrimSpace(search))
	if len(search) > 36 || (state != "" && state != "open" && state != "closed") {
		return nil, 0, infraerrors.BadRequest("CLAUDE_WEB_SESSION_FILTER_INVALID", "请检查会话编号和筛选状态")
	}

	const filter = `account_id=$1 AND ($2='' OR strpos(id::text,$2)>0 OR strpos(web_uuid::text,$2)>0)
		AND ($3='' OR ($3='open' AND closed_at IS NULL) OR ($3='closed' AND closed_at IS NOT NULL))`
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM claude_web_conversations WHERE "+filter, account.ID, search, state).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id::text,c.web_uuid::text,c.model,activity.turns,activity.pending,c.created_at,
		c.last_request_at,c.verify_requested_at,c.closed_at
		FROM (SELECT id,web_uuid,model,created_at,last_request_at,verify_requested_at,closed_at FROM claude_web_conversations WHERE `+filter+`
			ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5) c
		CROSS JOIN LATERAL (SELECT COUNT(*) AS turns,COUNT(*) FILTER (WHERE state IN ('sent','unknown')) AS pending FROM claude_web_turns WHERE conversation_id=c.id) activity
		ORDER BY c.created_at DESC,c.id DESC`, account.ID, search, state, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]ClaudeWebSessionSummary, 0)
	for rows.Next() {
		var item ClaudeWebSessionSummary
		if err := rows.Scan(&item.ID, &item.WebID, &item.Model, &item.TurnCount, &item.PendingCount, &item.CreatedAt,
			&item.LastActivityAt, &item.VerifyRequestedAt, &item.ClosedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (s *ClaudeWebService) ListAccountSessionTurns(ctx context.Context, account *Account, id uuid.UUID, limit, offset int) ([]ClaudeWebSessionTurnSummary, int64, error) {
	if err := s.validateSessionAdminAccount(account); err != nil {
		return nil, 0, err
	}
	var total int64
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM claude_web_turns WHERE conversation_id=c.id)
		FROM claude_web_conversations c WHERE c.account_id=$1 AND c.id=$2`, account.ID, id).Scan(&total)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, errClaudeWebSessionNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id::text,t.state,t.created_at,t.updated_at FROM claude_web_turns t
		JOIN claude_web_conversations c ON c.id=t.conversation_id
		WHERE c.account_id=$1 AND c.id=$2 ORDER BY t.created_at DESC,t.id DESC LIMIT $3 OFFSET $4`, account.ID, id, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]ClaudeWebSessionTurnSummary, 0)
	for rows.Next() {
		var item ClaudeWebSessionTurnSummary
		if err := rows.Scan(&item.ID, &item.State, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (s *ClaudeWebService) UpdateAccountSessions(ctx context.Context, account *Account, action string, ids []uuid.UUID) ([]ClaudeWebSessionActionResult, error) {
	if err := s.validateSessionAdminAccount(account); err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > ClaudeWebSessionBatchLimit || (action != "verify" && action != "close") {
		return nil, infraerrors.BadRequest("CLAUDE_WEB_SESSION_ACTION_INVALID", "请选择会话和操作，每批最多 100 条")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	results := make([]ClaudeWebSessionActionResult, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		status, err := updateClaudeWebSession(ctx, tx, account.ID, id, action)
		if err != nil {
			return nil, err
		}
		results = append(results, ClaudeWebSessionActionResult{ID: id.String(), Status: status})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return results, nil
}

func updateClaudeWebSession(ctx context.Context, tx *sql.Tx, accountID int64, id uuid.UUID, action string) (string, error) {
	b := claudeWebBinding{ID: id.String()}
	err := tx.QueryRowContext(ctx, `SELECT scope_hash,client_hash FROM claude_web_conversations
		WHERE account_id=$1 AND id=$2`, accountID, id).Scan(&b.Scope, &b.Client)
	if errors.Is(err, sql.ErrNoRows) {
		return "not_found", nil
	}
	if err != nil {
		return "", err
	}
	// 与转发使用同一把锁。跳过正在生成或恢复的会话，不让批量操作等待上游。
	var locked bool
	if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock($1)", claudeWebAdvisoryKey(claudeWebLockIdentity(&b))).Scan(&locked); err != nil {
		return "", err
	}
	if !locked {
		return "busy", nil
	}
	var closed bool
	if err := tx.QueryRowContext(ctx, `SELECT closed_at IS NOT NULL FROM claude_web_conversations
		WHERE account_id=$1 AND id=$2`, accountID, id).Scan(&closed); err != nil {
		// 空闲清理可能在首次读取后先取得锁并删除该行，不能因此回滚整批。
		if errors.Is(err, sql.ErrNoRows) {
			return "not_found", nil
		}
		return "", err
	}
	if closed {
		return "closed", nil
	}
	query := `UPDATE claude_web_conversations SET verify_requested_at=COALESCE(verify_requested_at,NOW())
		WHERE account_id=$1 AND id=$2`
	if action == "close" {
		query = `UPDATE claude_web_conversations SET closed_at=NOW(),verify_requested_at=NULL WHERE account_id=$1 AND id=$2`
	}
	_, err = tx.ExecContext(ctx, query, accountID, id)
	return "updated", err
}
