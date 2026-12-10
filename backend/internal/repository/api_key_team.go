package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/ent/apikey"
	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/service"
)

func (r *apiKeyRepository) ListTeamKeys(ctx context.Context, teamID int64, onlyUser *int64, params pagination.PaginationParams, filters service.APIKeyListFilters) ([]service.APIKey, *pagination.PaginationResult, error) {
	q := r.teamKeyListQuery(teamID, onlyUser, filters)
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, nil, err
	}
	q.WithGroup()
	for _, order := range apiKeyListOrder(params) {
		q.Order(order)
	}
	rows, err := q.Offset(params.Offset()).Limit(params.Limit()).All(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := make([]service.APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, *apiKeyEntityToService(row))
	}
	return out, paginationResultFromTotal(int64(total), params), nil
}

func (r *apiKeyRepository) ListAllTeamKeys(ctx context.Context, teamID int64, onlyUser *int64, filters service.APIKeyListFilters) ([]service.APIKey, error) {
	rows, err := r.teamKeyListQuery(teamID, onlyUser, filters).WithGroup().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]service.APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, *apiKeyEntityToService(row))
	}
	return out, nil
}

func (r *apiKeyRepository) teamKeyListQuery(teamID int64, onlyUser *int64, filters service.APIKeyListFilters) *ent.APIKeyQuery {
	q := r.activeQuery().Where(apikey.TeamIDEQ(teamID))
	if onlyUser != nil {
		q.Where(apikey.UserIDEQ(*onlyUser))
	}
	if filters.GroupID != nil {
		q.Where(apiKeyGroupMembership(*filters.GroupID))
	}
	if term := strings.TrimSpace(filters.Search); term != "" {
		q.Where(apikey.NameContainsFold(term))
	}
	if filters.Status != "" {
		q.Where(apikey.StatusEQ(filters.Status))
	}
	return q
}

func scanTeamKeyQuery(ctx context.Context, client *ent.Client, query string, args []any, dst ...any) error {
	rows, err := client.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	return rows.Scan(dst...)
}

func (r *apiKeyRepository) GetOwnedTeamKeySecret(ctx context.Context, teamID, keyID, actor int64) (string, error) {
	var key string
	// 一次查询核对团队、成员和密钥归属，团队管理员也不能读取他人的明文。
	err := scanTeamKeyQuery(ctx, r.client, `SELECT k.key FROM api_keys k
		JOIN teams t ON t.id=k.team_id AND t.status='active' AND t.deleted_at IS NULL
		JOIN team_members m ON m.team_id=k.team_id AND m.user_id=k.user_id AND m.status='active' AND m.deleted_at IS NULL
		JOIN users u ON u.id=k.user_id AND u.status='active' AND u.deleted_at IS NULL
		WHERE k.team_id=$1 AND k.id=$2 AND k.user_id=$3 AND k.deleted_at IS NULL`, []any{teamID, keyID, actor}, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.ErrAPIKeyNotFound
	}
	return key, err
}

func (r *apiKeyRepository) MutateTeamKeys(ctx context.Context, teamID, actor, keyID int64, change func(context.Context) error) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	client := tx.Client()
	var limit int
	var memberCanCreate bool
	// 所有团队写入统一先锁团队，再确认成员。移除成员、禁用团队及建 Key 不可互相穿过。
	err = scanTeamKeyQuery(ctx, client, `SELECT max_api_keys,allow_member_key_creation FROM teams WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE`, []any{teamID}, &limit, &memberCanCreate)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrTeamDisabled
	}
	if err != nil {
		return err
	}
	var role string
	err = scanTeamKeyQuery(ctx, client, `SELECT m.role FROM team_members m JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL AND u.status='active' WHERE m.team_id=$1 AND m.user_id=$2 AND m.status='active' AND m.deleted_at IS NULL`, []any{teamID, actor}, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrTeamNotMember
	}
	if err != nil {
		return err
	}
	if role == service.TeamRoleMember && !memberCanCreate && keyID == 0 {
		return service.ErrTeamForbidden
	}
	if keyID == 0 {
		n, err := client.APIKey.Query().Where(apikey.TeamIDEQ(teamID), apikey.DeletedAtIsNil()).Count(ctx)
		if err != nil {
			return err
		}
		if n >= limit {
			return service.ErrTeamKeyLimit
		}
	} else {
		q := client.APIKey.Query().Where(apikey.IDEQ(keyID), apikey.TeamIDEQ(teamID), apikey.DeletedAtIsNil())
		if role == service.TeamRoleMember {
			q.Where(apikey.UserIDEQ(actor))
		}
		if _, err := q.ForUpdate().OnlyID(ctx); err != nil {
			if ent.IsNotFound(err) {
				return service.ErrAPIKeyNotFound
			}
			return err
		}
	}
	if err := change(ent.NewTxContext(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// 团队挂钩在成员事务中停用密钥；网关另以数据库核验缓存命中的凭据。
type teamKeyHooks struct{}

func NewTeamKeyHooks() service.TeamPlatformHooks { return teamKeyHooks{} }
func (teamKeyHooks) OnTeamDissolvedTx(ctx context.Context, tx *sql.Tx, teamID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE api_keys SET status='inactive',updated_at=NOW() WHERE team_id=$1 AND deleted_at IS NULL`, teamID)
	return err
}
func (teamKeyHooks) OnMemberDeactivatedTx(ctx context.Context, tx *sql.Tx, teamID, userID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE api_keys SET status='inactive',updated_at=NOW() WHERE team_id=$1 AND user_id=$2 AND deleted_at IS NULL`, teamID, userID)
	return err
}
func (teamKeyHooks) AfterTeamDissolved(context.Context, int64)            {}
func (teamKeyHooks) AfterMemberDeactivated(context.Context, int64, int64) {}
func (teamKeyHooks) OnTeamBalanceOrStatusChanged(context.Context, int64)  {}
