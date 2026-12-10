package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/google/uuid"
)

const (
	webIdleDefaultMinutes = 20
	webIdleMaxMinutes     = 43200
	webIdleScanInterval   = time.Minute
	webIdleBatch          = 100
)

var errClaudeWebSessionExpired = errors.New("会话已结束或已被空闲清理，请重新解析当前请求")

// ClaudeWebIdlePolicy 是会话管理和后台清理共用的策略；缺省沿用原有的 20 分钟。
type ClaudeWebIdlePolicy struct {
	Enabled bool `json:"enabled"`
	Minutes int  `json:"minutes"`
}

func parseClaudeWebIdlePolicy(values map[string]string) ClaudeWebIdlePolicy {
	flag, configured := values[SettingKeyClaudeWebIdleCleanupEnabled]
	policy := ClaudeWebIdlePolicy{Enabled: !configured || flag == "true", Minutes: webIdleDefaultMinutes}
	if raw, ok := values[SettingKeyClaudeWebIdleTimeoutMinutes]; ok {
		minutes, err := strconv.Atoi(raw)
		if err != nil || minutes < 1 || minutes > webIdleMaxMinutes {
			// 配置损坏不能回退到更短的保留期并误删。
			policy.Enabled = false
		} else {
			policy.Minutes = minutes
		}
	}
	return policy
}

// 删除时使用同一个事务连接读配置，避免锁内另借连接或用到旧实例的缓存。
func readClaudeWebIdlePolicy(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (ClaudeWebIdlePolicy, error) {
	rows, err := q.QueryContext(ctx, `SELECT key,value FROM settings WHERE key IN ($1,$2)`, SettingKeyClaudeWebIdleCleanupEnabled, SettingKeyClaudeWebIdleTimeoutMinutes)
	if err != nil {
		return ClaudeWebIdlePolicy{}, err
	}
	defer rows.Close()
	values := make(map[string]string, 2)
	for rows.Next() {
		var key, value string
		if err = rows.Scan(&key, &value); err != nil {
			return ClaudeWebIdlePolicy{}, err
		}
		values[key] = value
	}
	if err = rows.Err(); err != nil {
		return ClaudeWebIdlePolicy{}, err
	}
	return parseClaudeWebIdlePolicy(values), nil
}

func (s *ClaudeWebService) IdleSessionPolicy(ctx context.Context) (ClaudeWebIdlePolicy, error) {
	return readClaudeWebIdlePolicy(ctx, s.db)
}

func lockedClaudeWebIdlePolicy(ctx context.Context, tx *sql.Tx) (ClaudeWebIdlePolicy, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, claudeWebSwitchLock); err != nil {
		return ClaudeWebIdlePolicy{}, err
	}
	return readClaudeWebIdlePolicy(ctx, tx)
}

type idleWebSession struct {
	retired                  bool
	id, webID, scope, client string
	accountID                int64
	activity                 time.Time
}

// 聊天入队前和出队后都续期。web_uuid 区分同一客户端标识在过期后重建的新一代会话。
func (s *ClaudeWebService) touchSessionRequest(ctx context.Context, b *claudeWebBinding) error {
	r, err := s.db.ExecContext(ctx, `UPDATE claude_web_conversations SET last_request_at=GREATEST(last_request_at,clock_timestamp())
        WHERE id=$1 AND account_id=$2 AND web_uuid=$3 AND closed_at IS NULL`, b.ID, b.AccountID, b.WebID)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return errClaudeWebSessionExpired
	}
	return err
}

// StartIdleSessionCleanup 随服务启动，空站也能清理；关闭时先取消正在进行的上游请求，再释放数据库。
func (s *ClaudeWebService) StartIdleSessionCleanup() func() {
	if s == nil || s.db == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(webIdleScanInterval)
		defer ticker.Stop()
		for {
			if err := s.runIdleSessionCleanup(ctx); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "Web 空闲会话清理未完成", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (s *ClaudeWebService) runIdleSessionCleanup(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	policy, err := s.IdleSessionPolicy(ctx)
	if err != nil || !policy.Enabled {
		return err
	}
	if err := s.expireIdleSessions(ctx, policy.Minutes); err != nil {
		return err
	}
	// 关闭 Web 后仍清理本地历史，但绝不使用凭据；待删坐标等重新开启后再发送。
	if !s.settings.IsClaudeWebEnabled(ctx) {
		return nil
	}
	for range webIdleBatch {
		worked, err := s.deleteNextIdleWebChat(ctx)
		if err != nil || !worked {
			return err
		}
	}
	return nil
}

// 候选只做有界、按索引的扫描。遇到长流等忙会话继续向后走，不反复占住扫描窗口前几项。
func (s *ClaudeWebService) expireIdleSessions(ctx context.Context, minutes int) error {
	var after time.Time
	afterID := uuid.Nil.String()
	expired := 0
	for expired < webIdleBatch {
		rows, err := s.db.QueryContext(ctx, `SELECT id::text,web_uuid::text,scope_hash,client_hash,account_id,last_request_at,compact_retired FROM claude_web_conversations
            WHERE last_request_at < NOW()-$1*INTERVAL '1 minute' AND (last_request_at,id)>($2,$3)
            ORDER BY last_request_at,id LIMIT $4`, minutes, after, afterID, webIdleBatch)
		if err != nil {
			return err
		}
		var batch []idleWebSession
		for rows.Next() {
			var b idleWebSession
			if err = rows.Scan(&b.id, &b.webID, &b.scope, &b.client, &b.accountID, &b.activity, &b.retired); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, b)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, b := range batch {
			after, afterID = b.activity, b.id
			ok, err := s.expireIdleSession(ctx, b)
			if err != nil {
				return err
			}
			if ok {
				expired++
				if expired == webIdleBatch {
					return nil
				}
			}
		}
		if len(batch) < webIdleBatch {
			return nil
		}
	}
	return nil
}

func (s *ClaudeWebService) expireIdleSession(ctx context.Context, b idleWebSession) (bool, error) {
	key := claudeWebAdvisoryKey(claudeWebLockIdentity(&claudeWebBinding{ID: b.id, Scope: b.scope, Client: b.client}))
	if b.retired {
		// 旧代已经禁止写入，不必等同一客户端在新聊天上的长流或队列结束，独立按旧代的时间清理。
		key = claudeWebAdvisoryKey(b.id)
	}
	// 已排队的聊天有优先权；其他实例通过同一 PostgreSQL 锁和锁内时间复核互斥。
	s.queueMu.Lock()
	busy := s.queues[key] != nil
	s.queueMu.Unlock()
	if busy {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var locked bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock($1)", key).Scan(&locked); err != nil || !locked {
		return false, err
	}
	policy, err := lockedClaudeWebIdlePolicy(ctx, tx)
	if err != nil || !policy.Enabled {
		return false, err
	}
	// 删除本地绑定、级联删除轮次、记下待删的上游 UUID 必须原子提交；不动历史用量或账本。
	r, err := tx.ExecContext(ctx, `WITH expired AS (
        DELETE FROM claude_web_conversations WHERE id=$1 AND account_id=$2 AND web_uuid=$3
          AND last_request_at < clock_timestamp()-$4*INTERVAL '1 minute'
        RETURNING web_uuid,account_id,org_uuid)
        INSERT INTO claude_web_session_deletions(web_uuid,account_id,org_uuid) SELECT web_uuid,account_id,org_uuid FROM expired`, b.id, b.accountID, b.webID, policy.Minutes)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	return true, tx.Commit()
}

// 待删队列不含聊天数据或密钥。多实例跳过已领取的行；超时或进程重启只会重试同一个远端 UUID。
func (s *ClaudeWebService) deleteNextIdleWebChat(ctx context.Context) (bool, error) {
	var webID, org string
	var accountID int64
	var attempts int
	// 用短事务领取工作并持久化租期，随后归还数据库连接。进程中断后能重领，网络等待不占用连接。
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	policy, err := lockedClaudeWebIdlePolicy(ctx, tx)
	if err != nil || !policy.Enabled {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `WITH due AS (
        SELECT web_uuid FROM claude_web_session_deletions WHERE next_attempt_at<=NOW()
        ORDER BY next_attempt_at,web_uuid LIMIT 1 FOR UPDATE SKIP LOCKED)
        UPDATE claude_web_session_deletions d SET next_attempt_at=clock_timestamp()+INTERVAL '1 minute', attempts=d.attempts+1
        FROM due WHERE d.web_uuid=due.web_uuid RETURNING d.web_uuid::text,d.account_id,d.org_uuid,d.attempts`).Scan(&webID, &accountID, &org, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	upstreamCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	account, opErr := s.accounts.GetByID(upstreamCtx, accountID)
	var client *claudeweb.ClaudeAI
	switch {
	case opErr != nil:
	case !account.IsClaudeWeb() || account.ID != accountID || org == "" || account.GetCredential("org_uuid") != org:
		opErr = errors.New("会话所属账号或组织已变化")
	case account.IsProxyQuarantined():
		opErr = ErrProxyQuarantined
	case account.IsRateLimited():
		opErr = &claudeWebCooldown{until: *account.RateLimitResetAt}
	default:
		client, opErr = s.client(upstreamCtx, account, "")
		if opErr == nil {
			// 领取与真正发出请求之间还要查账号和代理；期间暂停清理就留下租约，不再请求上游。
			current, err := s.IdleSessionPolicy(upstreamCtx)
			if err != nil {
				return false, err
			}
			if !current.Enabled || !s.settings.IsClaudeWebEnabled(upstreamCtx) {
				return false, nil
			}
			opErr = client.DeleteConversation(webID)
		}
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if opErr == nil {
		_, err = s.db.ExecContext(ctx, `DELETE FROM claude_web_session_deletions WHERE web_uuid=$1 AND attempts=$2`, webID, attempts)
	} else {
		delay := time.Minute << min(attempts-1, 8)
		seconds := claudeWebRetryAfter(opErr, time.Now())
		if wait := time.Duration(seconds) * time.Second; wait > delay {
			delay = wait
		}
		var upstream *claudeweb.CompletionError
		upstreamLimited := errors.As(opErr, &upstream) && upstream.StatusCode == http.StatusTooManyRequests
		if upstreamLimited && seconds == 0 && delay < 10*time.Minute {
			delay = 10 * time.Minute
		}
		limited := seconds > 0 || upstreamLimited
		// 同一账号/组织的删除任务共用上游退避窗口，不能换一个会话继续撞限流，也不修改聊天调度。
		_, err = s.db.ExecContext(ctx, `UPDATE claude_web_session_deletions SET next_attempt_at=GREATEST(next_attempt_at,clock_timestamp()+$2*INTERVAL '1 second')
            WHERE (web_uuid=$1 AND attempts=$3) OR ($4 AND account_id=$5 AND org_uuid=$6)`, webID, int64(delay.Seconds()), attempts, limited, accountID, org)
	}
	if err != nil {
		return false, err
	}
	if client != nil {
		if err := s.persistRotation(ctx, account, client); err != nil {
			slog.WarnContext(ctx, "保存会话清理后的凭据轮换失败", "account_id", accountID)
		}
	}
	if opErr != nil {
		slog.WarnContext(ctx, "远端会话暂未删除，将自动重试", "account_id", accountID, "attempt", attempts, "status", claudeWebErrorStatus(opErr, http.StatusBadGateway))
	}
	return true, nil
}
