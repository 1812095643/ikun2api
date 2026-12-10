package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
)

type claudeReauthorizationRepository interface {
	ReplaceClaudeOAuthGrantIfUnchanged(context.Context, *Account, string, map[string]any, map[string]any, bool) (bool, error)
}

// ApplyClaudeAuthorization 替换整份登录授权。只有续期同一授权时才能沿用省略的令牌字段。
func (api *OAuthRefreshAPI) ApplyClaudeAuthorization(ctx context.Context, existing *Account, kind string, grant, extra map[string]any) (*Account, error) {
	if existing == nil || !existing.IsAnthropicOAuthOrSetupToken() || existing.IsCredentialShadow() ||
		(kind != AccountTypeOAuth && kind != AccountTypeSetupToken) {
		return nil, infraerrors.BadRequest("CLAUDE_OAUTH_ACCOUNT", "请选择 Claude OAuth 或 Setup Token 账号")
	}
	if api == nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_OAUTH_UNAVAILABLE", "账号授权服务暂不可用")
	}
	repo, ok := api.accountRepo.(claudeReauthorizationRepository)
	if !ok {
		return nil, errors.New("Claude reauthorization repository is not configured")
	}
	access, _ := grant["access_token"].(string)
	if !oauth.ValidAccessToken(access) {
		return nil, infraerrors.BadRequest("CLAUDE_OAUTH_GRANT", "重新授权需要有效的访问令牌")
	}
	for _, key := range []string{"refresh_token", "token_type", "scope", "client_id", "org_uuid", "account_uuid", "email_address", "id_token"} {
		if v := grant[key]; v != nil {
			if _, ok := v.(string); !ok {
				return nil, infraerrors.BadRequest("CLAUDE_OAUTH_GRANT", "授权字段格式不正确")
			}
		}
	}
	submitted := Account{Credentials: grant}
	for _, key := range []string{"expires_at", "refresh_token_expires_at"} {
		if v := grant[key]; v != nil && submitted.GetCredentialAsTime(key) == nil {
			return nil, infraerrors.BadRequest("CLAUDE_OAUTH_EXPIRY", "授权期限格式不正确")
		}
	}
	credentials := shallowCopyMap(existing.Credentials)
	if credentials == nil {
		credentials = make(map[string]any)
	}
	// 模型映射等配置属于账号。令牌、权限、期限和身份属于本次登录。
	for _, key := range []string{"access_token", "refresh_token", "token_type", "scope", "client_id", "expires_at", "expires_in", "refresh_token_expires_at", "org_uuid", "account_uuid", "email_address", "id_token"} {
		delete(credentials, key)
		if v := grant[key]; v != nil {
			credentials[key] = v
		}
	}
	credentials = SanitizeStoredCredentials(existing.Platform, credentials)
	credentials["_token_version"] = nextClaudeTokenVersion(existing)
	metadata := make(map[string]any, 3)
	for _, key := range []string{"org_uuid", "account_uuid", "email_address"} {
		value, _ := extra[key].(string)
		if value == "" {
			value, _ = credentials[key].(string)
		}
		if value != "" {
			metadata[key] = value
		}
	}
	recoverAuth := existing.Status == StatusError && isClaudeRefreshAuthError(existing.ErrorMessage)
	applied, err := repo.ReplaceClaudeOAuthGrantIfUnchanged(ctx, existing, kind, credentials, metadata, recoverAuth)
	if err != nil {
		return nil, err
	}
	if !applied {
		return nil, infraerrors.Conflict("CLAUDE_OAUTH_ACCOUNT_CHANGED", "账号在保存期间已变化，请刷新账号后重新保存授权")
	}
	return api.finishClaudeGrant(ctx, existing, false)
}

func nextClaudeTokenVersion(account *Account) int64 {
	now := time.Now().UnixMilli()
	if old := account.GetCredentialAsInt64("_token_version"); old >= now && old < 1<<63-1 {
		return old + 1
	}
	return now
}

// 受限管理密钥的写入已有行锁事务。释放续期租约和缓存变更必须等到事务结束。
func afterClaudeGrantTransaction(ctx context.Context, committed, rolledBack func(context.Context)) {
	tx := dbent.TxFromContext(ctx)
	if tx == nil {
		if committed != nil {
			committed(ctx)
		}
		return
	}
	var once sync.Once
	finish := func(callback func(context.Context)) {
		once.Do(func() {
			if callback != nil {
				callback(dbent.NewTxContext(context.WithoutCancel(ctx), nil))
			}
		})
	}
	tx.OnCommit(func(next dbent.Committer) dbent.Committer {
		return dbent.CommitFunc(func(ctx context.Context, tx *dbent.Tx) error {
			err := next.Commit(ctx, tx)
			if err == nil {
				finish(committed)
			} else {
				finish(rolledBack)
			}
			return err
		})
	})
	tx.OnRollback(func(next dbent.Rollbacker) dbent.Rollbacker {
		return dbent.RollbackFunc(func(ctx context.Context, tx *dbent.Tx) error {
			err := next.Rollback(ctx, tx)
			finish(rolledBack)
			return err
		})
	})
}

func (api *OAuthRefreshAPI) finishClaudeGrant(ctx context.Context, attempted *Account, rotated bool) (*Account, error) {
	fingerprint := claudeRefreshCredentialFingerprint(attempted)
	var rollback func(context.Context)
	if rotated {
		// 调用者已取得新令牌。在外层事务真正提交前，其他本地入口不能重用旧刷新凭据。
		if dbent.TxFromContext(ctx) != nil {
			api.claudeFailures.Store(attempted.ID, fingerprint)
		}
		rollback = func(cleanup context.Context) {
			if err := api.markClaudeRefreshAttemptUnusable(cleanup, attempted); err != nil {
				slog.Warn("claude_refresh_rollback_marker_failed", "account_id", attempted.ID)
			}
		}
	}
	afterClaudeGrantTransaction(ctx, func(cleanup context.Context) {
		api.claudeFailures.CompareAndDelete(attempted.ID, fingerprint)
		if api.tokenCache != nil {
			bounded, cancel := context.WithTimeout(context.WithoutCancel(cleanup), defaultRefreshPostPersistCleanupTimeout)
			defer cancel()
			if err := api.tokenCache.DeleteAccessToken(bounded, ClaudeTokenCacheKey(attempted)); err != nil {
				slog.Warn("claude_grant_cache_delete_failed", "account_id", attempted.ID)
			}
		}
	}, rollback)
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRefreshPostPersistCleanupTimeout)
	defer cancel()
	current, err := api.accountRepo.GetByID(readCtx, attempted.ID)
	if err != nil || current == nil || current.ID != attempted.ID {
		return nil, errors.New("Claude OAuth credential state is unavailable after save")
	}
	return current, nil
}

func deferClaudeFailureMarker(ctx context.Context, save func(context.Context)) bool {
	if dbent.TxFromContext(ctx) == nil {
		return false
	}
	afterClaudeGrantTransaction(ctx, save, save)
	return true
}
