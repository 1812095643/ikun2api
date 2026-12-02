package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
)

type teamBillingRepository struct{ db *sql.DB }

func NewTeamBillingRepository(db *sql.DB) service.TeamBillingRepository {
	return &teamBillingRepository{db: db}
}

const teamKeyAdmission = `
    FROM teams t
    JOIN api_keys k ON k.team_id=t.id
    JOIN team_members m ON m.team_id=t.id AND m.user_id=k.user_id
    JOIN users u ON u.id=k.user_id
    WHERE t.id=$1 AND k.id=$2 AND k.user_id=$3 AND k.key=$4
        AND t.status='active' AND t.deleted_at IS NULL
        AND k.status IN ('active','expired','quota_exhausted') AND k.deleted_at IS NULL
        AND m.status='active' AND m.deleted_at IS NULL
        AND u.status='active' AND u.deleted_at IS NULL
`

func (r *teamBillingRepository) AuthorizeTeamKey(ctx context.Context, key *service.APIKey) (float64, error) {
	var balance float64
	err := r.db.QueryRowContext(ctx, "SELECT t.balance "+teamKeyAdmission, key.TeamID, key.ID, key.UserID, key.Key).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrAPIKeyNotFound
	}
	return balance, err
}

func (r *teamBillingRepository) ReserveTeamRequest(ctx context.Context, key *service.APIKey, id string, amount float64, day string, ttl time.Duration) error {
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return service.ErrTeamInvalidAmount
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var balance, dayUsed, monthUsed, memberLimit, memberUsed, keyQuota, keyUsed float64
	var daily, monthly sql.NullFloat64
	err = tx.QueryRowContext(ctx, `SELECT t.balance,t.daily_limit_usd,t.monthly_limit_usd,
        CASE WHEN t.daily_window_start IS NOT NULL AND (t.daily_window_start AT TIME ZONE 'UTC')::date=$5::date THEN t.daily_usage_usd ELSE 0 END,
        CASE WHEN t.monthly_window_start IS NOT NULL AND date_trunc('month',t.monthly_window_start AT TIME ZONE 'UTC')=date_trunc('month',$5::date::timestamp) THEN t.monthly_usage_usd ELSE 0 END,
        m.quota_limit,m.quota_used,k.quota,k.quota_used `+teamKeyAdmission+`
        AND k.status='active' AND (k.expires_at IS NULL OR k.expires_at>NOW()) FOR UPDATE OF t`, key.TeamID, key.ID, key.UserID, key.Key, day).
		Scan(&balance, &daily, &monthly, &dayUsed, &monthUsed, &memberLimit, &memberUsed, &keyQuota, &keyUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrAPIKeyNotFound
	}
	if err != nil {
		return err
	}
	// 清理崩溃后遗留的标记，并把并发请求的预算一起纳入检查。
	if _, err := tx.ExecContext(ctx, "DELETE FROM team_request_holds WHERE team_id=$1 AND expires_at<=NOW()", key.TeamID); err != nil {
		return err
	}
	var pending, memberPending, keyPending float64
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(reserved),0),
        COALESCE(SUM(reserved) FILTER(WHERE user_id=$2),0),
        COALESCE(SUM(reserved) FILTER(WHERE api_key_id=$3),0)
        FROM team_request_holds WHERE team_id=$1`, key.TeamID, key.UserID, key.ID).Scan(&pending, &memberPending, &keyPending)
	if err != nil {
		return err
	}
	if balance <= 0 || service.QuantizeUsageBillingAmount(pending+amount) > balance {
		return service.ErrTeamWalletBalance
	}
	exceeds := func(limit, used float64) bool {
		return used >= limit || service.QuantizeUsageBillingAmount(used+amount) > limit
	}
	if daily.Valid && exceeds(daily.Float64, dayUsed+pending) || monthly.Valid && exceeds(monthly.Float64, monthUsed+pending) ||
		memberLimit > 0 && exceeds(memberLimit, memberUsed+memberPending) || keyQuota > 0 && exceeds(keyQuota, keyUsed+keyPending) {
		return service.ErrTeamBudget
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO team_request_holds(id,team_id,user_id,api_key_id,reserved,expires_at)
        VALUES($1,$2,$3,$4,$5,NOW()+$6*INTERVAL '1 second')`, id, key.TeamID, key.UserID, key.ID, amount, ttl.Seconds())
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *teamBillingRepository) ReleaseInflightBalance(ctx context.Context, teamID int64, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM team_request_holds WHERE id=$1 AND team_id=$2", id, teamID)
	return err
}
func (r *teamBillingRepository) RenewInflightBalance(ctx context.Context, teamID int64, id string, ttl time.Duration) (bool, error) {
	res, err := r.db.ExecContext(ctx, "UPDATE team_request_holds SET expires_at=NOW()+$3*INTERVAL '1 second' WHERE id=$1 AND team_id=$2 AND expires_at>NOW()", id, teamID, ttl.Seconds())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func applyTeamCharge(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand) error {
	if cmd.TeamHoldID == "" || cmd.TeamCost < 0 || cmd.BalanceCost != 0 || cmd.UniversalHoldID != "" || cmd.SubscriptionCost != 0 {
		return service.ErrBillingServiceUnavailable
	}
	// 与在途准入、提现和解散共用团队行锁。已准入请求按实付结算，即便之后撤销密钥。
	var lockedID int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM teams WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", cmd.TeamID).Scan(&lockedID); err != nil {
		return err
	}
	var holdID string
	if err := tx.QueryRowContext(ctx, `SELECT id::text FROM team_request_holds WHERE id=$1 AND team_id=$2 AND user_id=$3 AND api_key_id=$4 FOR UPDATE`, cmd.TeamHoldID, cmd.TeamID, cmd.UserID, cmd.APIKeyID).Scan(&holdID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE teams SET balance=balance-$2,
        daily_usage_usd=(CASE WHEN (daily_window_start AT TIME ZONE 'UTC')::date=$3::date THEN daily_usage_usd ELSE 0 END)+$2,
        daily_window_start=$3::date::timestamp AT TIME ZONE 'UTC',
        monthly_usage_usd=(CASE WHEN date_trunc('month',monthly_window_start AT TIME ZONE 'UTC')=date_trunc('month',$3::date::timestamp) THEN monthly_usage_usd ELSE 0 END)+$2,
        monthly_window_start=date_trunc('month',$3::date::timestamp) AT TIME ZONE 'UTC',updated_at=NOW() WHERE id=$1`,
		cmd.TeamID, cmd.TeamCost, cmd.TeamBucketDate); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE team_members SET quota_used=quota_used+$3,updated_at=NOW()
        WHERE team_id=$1 AND user_id=$2`, cmd.TeamID, cmd.UserID, cmd.TeamCost); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO team_usage_daily(team_id,user_id,bucket_date,requests,input_tokens,output_tokens,cache_tokens,total_cost,actual_cost)
        VALUES($1,$2,$3,1,$4,$5,$6,$7,$8)
        ON CONFLICT(team_id,user_id,bucket_date) DO UPDATE SET requests=team_usage_daily.requests+1,
        input_tokens=team_usage_daily.input_tokens+EXCLUDED.input_tokens,output_tokens=team_usage_daily.output_tokens+EXCLUDED.output_tokens,
        cache_tokens=team_usage_daily.cache_tokens+EXCLUDED.cache_tokens,total_cost=team_usage_daily.total_cost+EXCLUDED.total_cost,
        actual_cost=team_usage_daily.actual_cost+EXCLUDED.actual_cost,updated_at=NOW()`,
		cmd.TeamID, cmd.UserID, cmd.TeamBucketDate, cmd.InputTokens, cmd.OutputTokens, cmd.CacheCreationTokens+cmd.CacheReadTokens, cmd.TeamTotalCost, cmd.TeamCost); err != nil {
		return err
	}
	// 在同一事务移除标记，避免扣款落库后下个请求仍把这笔费用算作在途。
	_, err := tx.ExecContext(ctx, "DELETE FROM team_request_holds WHERE id=$1", holdID)
	return err
}
