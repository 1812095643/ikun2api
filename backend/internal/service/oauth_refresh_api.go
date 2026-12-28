package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
)

// OAuthRefreshExecutor 各平台实现的 OAuth 刷新执行器
// TokenRefresher 接口的超集：增加了 CacheKey 方法用于分布式锁
type OAuthRefreshExecutor interface {
	TokenRefresher

	// CacheKey 返回用于分布式锁的缓存键（与 TokenProvider 使用的一致）
	CacheKey(account *Account) string
}

// GrokOAuthRefreshSuccessRepository is the persistence boundary for a
// provider-issued Grok credential rotation. Implementations must compare the
// complete credential document and proxy used by the upstream attempt, and
// atomically publish scheduler invalidation with a successful update.
type GrokOAuthRefreshSuccessRepository interface {
	UpdateGrokOAuthCredentialsIfUnchanged(
		ctx context.Context,
		id int64,
		expectedCredentials map[string]any,
		expectedProxyID *int64,
		credentials map[string]any,
	) (bool, error)
}

type OpenAIOAuthRefreshSuccessRepository interface {
	UpdateOpenAIOAuthCredentialsIfUnchanged(ctx context.Context, id int64, expectedCredentials map[string]any, expectedProxyID *int64, credentials map[string]any) (bool, error)
}

// ClaudeOAuthRefreshSuccessRepository 只提交与本次尝试匹配的凭据，并同步记录调度通知。
type ClaudeOAuthRefreshSuccessRepository interface {
	UpdateClaudeOAuthCredentialsIfUnchanged(ctx context.Context, expected *Account, credentials map[string]any, recoverAuthError bool) (bool, error)
	MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx context.Context, expected *Account, fingerprint string) (bool, error)
}

// ClaudeOAuthAccessTokenRejectionRepository 将拒绝标记绑定到实际发送的授权。
type ClaudeOAuthAccessTokenRejectionRepository interface {
	MarkClaudeOAuthAccessTokenRejectedIfUnchanged(ctx context.Context, expected *Account, fingerprint string) (bool, error)
}

const (
	defaultRefreshLockTTL                   = 60 * time.Second
	defaultRefreshLockReleaseTimeout        = 2 * time.Second
	defaultRefreshPostPersistCleanupTimeout = 2 * time.Second
	defaultOpenAIRefreshPersistTimeout      = 10 * time.Second
	// Repository snapshot propagation uses its own detached timeout after CAS.
	defaultRefreshRepositorySyncTimeout = 2 * time.Second
)

var (
	errOAuthRefreshAccountRereadFailed = errors.New("oauth refresh account reread failed")
	errOAuthRefreshAccountStateChanged = errors.New("oauth refresh account state changed")
	errOAuthRefreshCredentialPersist   = errors.New("oauth refresh credential persistence failed")
)

// 停用账号只允许定时任务和管理员主动续期，不能借请求路径恢复调度。
type scheduledOAuthRefreshKey struct{}

func oauthRenewalAllowed(ctx context.Context, account *Account, force bool) bool {
	if account.IsActive() {
		return true
	}
	scheduled, _ := ctx.Value(scheduledOAuthRefreshKey{}).(bool)
	return account.Status == StatusInactive && !isOAuthRefreshRequestPath(ctx) && (scheduled || force)
}

type oauthRefreshRequestPathKey struct{}

func withOAuthRefreshRequestPath(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauthRefreshRequestPathKey{}, true)
}

func isOAuthRefreshRequestPath(ctx context.Context) bool {
	requestPath, _ := ctx.Value(oauthRefreshRequestPathKey{}).(bool)
	return requestPath
}

type contextMutex struct {
	token chan struct{}
}

// Keep the request-path credential mutation lock API introduced by #4212
// while sharing the context-aware mutex implementation used by pool refresh.
type oauthRefreshLocalLock = contextMutex

func newOAuthRefreshLocalLock() *oauthRefreshLocalLock {
	return newContextMutex()
}

type oauthRefreshStateUnavailableError struct {
	err error
}

func (e *oauthRefreshStateUnavailableError) Error() string {
	return "OAuth refresh account state is unavailable"
}

func (e *oauthRefreshStateUnavailableError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newContextMutex() *contextMutex {
	return &contextMutex{token: make(chan struct{}, 1)}
}

func (m *contextMutex) Lock(ctx context.Context) error {
	select {
	case m.token <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *contextMutex) Unlock() {
	<-m.token
}

// OAuthRefreshResult 统一刷新结果
type OAuthRefreshResult struct {
	Refreshed      bool           // 实际执行了刷新
	NewCredentials map[string]any // 刷新后的 credentials（nil 表示未刷新）
	Account        *Account       // 成功时为最新 account；刷新错误时为实际尝试的凭据快照
	LockHeld       bool           // 锁被其他 worker 持有（未执行刷新）
}

func snapshotOAuthRefreshAccount(account *Account) *Account {
	if account == nil {
		return nil
	}
	snapshot := *account
	snapshot.Credentials = shallowCopyMap(account.Credentials)
	if account.ProxyID != nil {
		proxyID := *account.ProxyID
		snapshot.ProxyID = &proxyID
	}
	return &snapshot
}

// OAuthRefreshAPI 统一的 OAuth Token 刷新入口
// 封装分布式锁、进程内互斥锁、DB 重读、已刷新检查、竞争恢复等通用逻辑
type OAuthRefreshAPI struct {
	accountRepo        AccountRepository
	tokenCache         GeminiTokenCache // 可选，nil = 无分布式锁
	lockTTL            time.Duration
	localLocks         sync.Map // key: cacheKey string -> value: *contextMutex
	openAIFailures     sync.Map // account ID -> credential-scoped OpenAI rejection
	openAIAuthMu       sync.Mutex
	openAIAuthFailures map[int64]openAIOAuthAuthFailures
	openAIAuthPrunedAt time.Time
	claudeFailures     sync.Map // 轮换结果未知时，保存当前刷新凭据的摘要。
}

// NewOAuthRefreshAPI 创建统一刷新 API
// 可选传入 lockTTL 覆盖默认的 60s 分布式锁 TTL
func NewOAuthRefreshAPI(accountRepo AccountRepository, tokenCache GeminiTokenCache, lockTTL ...time.Duration) *OAuthRefreshAPI {
	ttl := defaultRefreshLockTTL
	if len(lockTTL) > 0 && lockTTL[0] > 0 {
		ttl = lockTTL[0]
	}
	return &OAuthRefreshAPI{
		accountRepo: accountRepo,
		tokenCache:  tokenCache,
		lockTTL:     ttl,
	}
}

// getLocalLock 返回指定 cacheKey 的进程内互斥锁
func (api *OAuthRefreshAPI) getLocalLock(cacheKey string) *contextMutex {
	actual, _ := api.localLocks.LoadOrStore(cacheKey, newContextMutex())
	mu, ok := actual.(*contextMutex)
	if !ok {
		mu = newContextMutex()
		api.localLocks.Store(cacheKey, mu)
	}
	return mu
}

// RefreshIfNeeded 在分布式锁保护下按需刷新 OAuth token
//
// 流程:
//  1. 获取分布式锁
//  2. 从 DB 重读最新 account（防止使用过时的 refresh_token）
//  3. 二次检查是否仍需刷新
//  4. 调用 executor.Refresh() 执行平台特定刷新逻辑
//  5. 设置 _token_version + 更新 DB
//  6. 释放锁
func (api *OAuthRefreshAPI) RefreshIfNeeded(
	ctx context.Context,
	account *Account,
	executor OAuthRefreshExecutor,
	refreshWindow time.Duration,
) (*OAuthRefreshResult, error) {
	return api.refresh(ctx, account, executor, refreshWindow, false)
}

// RefreshNow 在同一把锁内做手动续期，等待期间凭据已更换时直接返回最新账号。
func (api *OAuthRefreshAPI) RefreshNow(ctx context.Context, account *Account, executor OAuthRefreshExecutor) (*OAuthRefreshResult, error) {
	if account == nil || (!account.IsAnthropicOAuthOrSetupToken() && !account.IsOpenAIOAuth()) {
		return nil, errors.New("manual coordinated refresh requires Claude or OpenAI OAuth")
	}
	return api.refresh(ctx, account, executor, 0, true)
}

func (api *OAuthRefreshAPI) refresh(ctx context.Context, account *Account, executor OAuthRefreshExecutor, refreshWindow time.Duration, force bool) (*OAuthRefreshResult, error) {
	if api == nil || api.accountRepo == nil {
		return nil, errors.New("oauth refresh account repository is not configured")
	}
	if account == nil {
		return nil, errors.New("oauth refresh account is nil")
	}
	if executor == nil {
		return nil, errors.New("oauth refresh executor is nil")
	}
	claude := account.Platform == PlatformAnthropic && account.IsOAuth()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if claude {
		if _, ok := api.accountRepo.(ClaudeOAuthRefreshSuccessRepository); !ok {
			return nil, &providerConfigurationRefreshError{err: errors.New("Claude OAuth refresh success CAS repository is not configured")}
		}
	}
	requestPath := isOAuthRefreshRequestPath(ctx)
	cacheKey := executor.CacheKey(account)

	// 0. 获取进程内互斥锁（防止同一进程内的并发刷新竞争）
	localMu := api.getLocalLock(cacheKey)
	inClaudeTx := claude && dbent.TxFromContext(ctx) != nil
	if inClaudeTx {
		// 受限管理端已持有账号行锁。其他刷新可能正在等待该行，此处不能反过来等待它。
		select {
		case localMu.token <- struct{}{}:
		default:
			return &OAuthRefreshResult{LockHeld: true}, nil
		}
		unlock := func(context.Context) { localMu.Unlock() }
		afterClaudeGrantTransaction(ctx, unlock, unlock)
	} else if err := localMu.Lock(ctx); err != nil {
		return nil, fmt.Errorf("oauth refresh local lock: %w", err)
	} else {
		defer localMu.Unlock()
	}

	// 为凭据写入留出租约时间，避免在租约过期后继续轮换。
	if claude {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, api.lockTTL*9/10)
		defer cancel()
	}
	// 共用同一个 Redis 键，Claude 轮换使用带持有者标识的租约，超时的旧请求不能释放新锁。
	if api.tokenCache != nil {
		var acquired bool
		var lockErr error
		if claude {
			locker, ok := api.tokenCache.(ClaudeRefreshLeaseCache)
			if !ok {
				return nil, &providerConfigurationRefreshError{err: errors.New("Claude OAuth owned refresh lease unavailable")}
			}
			var release func(context.Context) error
			release, acquired, lockErr = locker.AcquireClaudeRefreshLease(ctx, cacheKey, api.lockTTL)
			if acquired && lockErr == nil {
				unlock := func(done context.Context) {
					cleanup, cancel := context.WithTimeout(context.WithoutCancel(done), defaultRefreshLockReleaseTimeout)
					defer cancel()
					if err := release(cleanup); err != nil {
						slog.Warn("claude_refresh_lease_release_failed", "account_id", account.ID, "error", err)
					}
				}
				if inClaudeTx {
					// 先注册释放钩子，使后注册的凭据提交或回滚处理先完成。
					afterClaudeGrantTransaction(ctx, unlock, unlock)
				} else {
					defer unlock(ctx)
				}
			}
		} else {
			acquired, lockErr = api.tokenCache.AcquireRefreshLock(ctx, cacheKey, api.lockTTL)
		}
		if lockErr != nil {
			if claude {
				return nil, &oauthRefreshStateUnavailableError{err: errors.New("Claude OAuth distributed lock is unavailable")}
			}
			// Redis 错误，降级为无锁刷新（进程内互斥锁仍生效）
			slog.Warn("oauth_refresh_lock_failed_degraded",
				"account_id", account.ID,
				"cache_key", cacheKey,
				"error", lockErr,
			)
		} else if !acquired {
			// 锁被其他 worker 持有
			return &OAuthRefreshResult{LockHeld: true}, nil
		} else {
			if !claude {
				defer api.releaseRefreshLock(ctx, cacheKey)
			}
			if account.Platform == PlatformOpenAI && account.Type == AccountTypeOAuth {
				// Reserve lease time for the irreversible rotation's detached save,
				// cache invalidation and lock release, including request-path calls.
				budget := api.lockTTL - defaultOpenAIRefreshPersistTimeout - defaultRefreshRepositorySyncTimeout - defaultRefreshPostPersistCleanupTimeout - defaultRefreshLockReleaseTimeout - maxTokenRefreshLockSafetyMargin
				if budget <= 0 {
					return nil, &providerConfigurationRefreshError{err: errors.New("OpenAI OAuth refresh lock lease is too short for credential persistence")}
				}
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, budget)
				defer cancel()
			}
		}
	}

	// 2. 从 DB 重读最新 account（锁保护下，确保使用最新的 refresh_token）
	freshAccount, err := api.accountRepo.GetByID(ctx, account.ID)
	if err != nil {
		if requestPath {
			return nil, fmt.Errorf("%w: %v", errOAuthRefreshAccountRereadFailed, err)
		}
		return nil, &oauthRefreshStateUnavailableError{err: err}
	}
	if freshAccount == nil {
		if requestPath {
			return nil, fmt.Errorf("%w: account not found", errOAuthRefreshAccountStateChanged)
		}
		return nil, &oauthRefreshStateUnavailableError{err: fmt.Errorf("account not found")}
	}
	if freshAccount.ID != account.ID {
		return nil, fmt.Errorf("%w: account identity mismatch", errOAuthRefreshAccountRereadFailed)
	}
	if claude && (freshAccount.Platform != account.Platform || freshAccount.Type != account.Type || !reflect.DeepEqual(freshAccount.ProxyID, account.ProxyID)) {
		return nil, fmt.Errorf("%w: Claude OAuth identity changed", errOAuthRefreshAccountStateChanged)
	}
	if !oauthRenewalAllowed(ctx, freshAccount, force) && !(claude && force && freshAccount.Status == StatusError && isClaudeRefreshAuthError(freshAccount.ErrorMessage)) {
		if requestPath || (claude && force) {
			return nil, fmt.Errorf("%w: account is not active", errOAuthRefreshAccountStateChanged)
		}
		return &OAuthRefreshResult{Account: freshAccount}, nil
	}
	if requestPath && freshAccount.Platform == PlatformGrok {
		if eligibilityErr := grokOAuthRequestAccountEligibilityError(freshAccount); eligibilityErr != nil {
			return nil, withGrokCredentialFailureSnapshot(eligibilityErr, freshAccount)
		}
	}
	if !executor.CanRefresh(freshAccount) {
		if requestPath && freshAccount.IsGrokOAuth() && strings.TrimSpace(freshAccount.GetGrokRefreshToken()) == "" {
			return nil, withGrokCredentialFailureSnapshot(errGrokOAuthRefreshTokenMissing, freshAccount)
		}
		if requestPath || (claude && force) {
			return nil, fmt.Errorf("%w: account is no longer refreshable", errOAuthRefreshAccountStateChanged)
		}
		return &OAuthRefreshResult{Account: freshAccount}, nil
	}
	if force && account.IsOpenAIOAuth() {
		if !freshAccount.IsOpenAIOAuth() || freshAccount.IsCredentialShadow() {
			return nil, errOAuthRefreshAccountStateChanged
		}
		if openAIRefreshFingerprint(freshAccount) != openAIRefreshFingerprint(account) {
			return &OAuthRefreshResult{Account: freshAccount}, nil
		}
	}
	if failure := api.openAIRefreshFailure(freshAccount); failure != nil {
		return &OAuthRefreshResult{Account: snapshotOAuthRefreshAccount(freshAccount)}, failure
	}

	if claude && force && (account.GetCredential("refresh_token") != freshAccount.GetCredential("refresh_token") || account.GetCredential("access_token") != freshAccount.GetCredential("access_token") || account.GetCredential("client_id") != freshAccount.GetCredential("client_id") || account.GetCredentialAsInt64("_token_version") != freshAccount.GetCredentialAsInt64("_token_version")) {
		return &OAuthRefreshResult{Account: freshAccount}, nil
	}
	if claude && force && !claudeRefreshTokenUsable(freshAccount) {
		return nil, errors.New("Claude OAuth refresh token is unavailable; reauthorization required")
	}
	// 3. 二次检查是否仍需刷新（另一条路径可能已刷新）
	if !force && !executor.NeedsRefresh(freshAccount, refreshWindow) {
		return &OAuthRefreshResult{
			Account: freshAccount,
		}, nil
	}
	if claude {
		if blocked, exists := api.claudeFailures.Load(freshAccount.ID); exists {
			if blocked == claudeRefreshCredentialFingerprint(freshAccount) {
				return &OAuthRefreshResult{Account: freshAccount}, &providerCycleContainmentRefreshError{err: errors.New("Claude OAuth refresh credential requires reauthorization")}
			}
			api.claudeFailures.Delete(freshAccount.ID)
		}
	}

	// 4. 执行平台特定刷新逻辑
	attemptedAccount := snapshotOAuthRefreshAccount(freshAccount)
	newCredentials, refreshErr := executor.Refresh(ctx, freshAccount)
	if claude && refreshErr == nil && !claudeRefreshReturnedAccess(newCredentials) {
		refreshErr = &oauth.TokenError{Code: "invalid_token_response"}
	}
	if refreshErr == nil && hasOpenAIRefreshCredentials(attemptedAccount, newCredentials) {
		// The upstream rotation is irreversible. Cancellation of optional
		// enrichment must not discard its result or cause an old-token retry.
		durableAccount, applied, persistErr := persistOpenAIRefreshCredentials(ctx, api.accountRepo, attemptedAccount, newCredentials)
		if applied && api.tokenCache != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRefreshPostPersistCleanupTimeout)
			defer cancel()
			if err := api.tokenCache.DeleteAccessToken(cleanupCtx, cacheKey); err != nil {
				slog.Warn("oauth_refresh_post_persist_cache_delete_failed", "account_id", account.ID, "error", err)
			}
		}
		if persistErr != nil {
			return nil, persistErr
		}
		if force && attemptedAccount.IsOpenAIOAuth() && !applied {
			return nil, errOAuthRefreshAccountStateChanged
		}
		result := &OAuthRefreshResult{Refreshed: applied, Account: durableAccount}
		if applied {
			result.NewCredentials = newCredentials
		}
		return result, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		// A provider implementation may ignore cancellation and return late
		// credentials. Never persist them after the attempt/cycle boundary.
		if claude && (newCredentials != nil || refreshErr == nil || claudeRefreshOutcomeUncertain(refreshErr)) {
			_ = api.markClaudeRefreshAttemptUnusable(ctx, attemptedAccount)
			return &OAuthRefreshResult{Account: attemptedAccount}, &providerCycleContainmentRefreshError{err: ctxErr}
		}
		return nil, ctxErr
	}
	if refreshErr != nil {
		var tokenError *oauth.TokenError
		if claude && errors.As(refreshErr, &tokenError) && (tokenError.Code == "invalid_grant" || tokenError.Code == "refresh_token_expired" || tokenError.Code == "invalid_token_response" || tokenError.RotationUnknown) {
			if markerErr := api.markClaudeRefreshAttemptUnusable(ctx, attemptedAccount); markerErr != nil {
				return &OAuthRefreshResult{Account: attemptedAccount}, &providerCycleContainmentRefreshError{err: errors.New("Claude OAuth rejected credential marker could not be persisted")}
			}
		}
		if claude && claudeRefreshOutcomeUncertain(refreshErr) {
			return &OAuthRefreshResult{Account: attemptedAccount}, &providerCycleContainmentRefreshError{err: refreshErr}
		}
		// 竞争恢复：invalid_grant 可能是另一个 worker 已消费了旧 refresh_token
		// 重新读取 DB，如果 refresh_token 已更新则说明是竞争，返回成功
		var openAIError *openai.RefreshTokenError
		openAIPermanent := freshAccount.Platform == PlatformOpenAI && errors.As(refreshErr, &openAIError) && openAIError.Permanent
		if isInvalidGrantError(refreshErr) || openAIPermanent {
			if recoveredAccount, recovered := api.tryRecoverFromRefreshRace(ctx, freshAccount); recovered {
				if requestPath && recoveredAccount.Platform == PlatformGrok {
					if eligibilityErr := grokOAuthRequestAccountEligibilityError(recoveredAccount); eligibilityErr != nil {
						return nil, withGrokCredentialFailureSnapshot(eligibilityErr, recoveredAccount)
					}
				}
				slog.Info("oauth_refresh_race_recovered",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
				)
				return &OAuthRefreshResult{
					Account: recoveredAccount,
				}, nil
			}
		}
		if openAIPermanent {
			current, readErr := api.accountRepo.GetByID(ctx, attemptedAccount.ID)
			if readErr != nil || current == nil {
				return nil, &oauthRefreshStateUnavailableError{err: errors.New("OpenAI OAuth rejection state could not be reread")}
			}
			if current.ID != attemptedAccount.ID || !oauthRenewalAllowed(ctx, current, force) || openAIRefreshFingerprint(current) != openAIRefreshFingerprint(attemptedAccount) {
				return nil, &oauthRefreshStateUnavailableError{err: errOAuthRefreshAccountStateChanged}
			}
			api.recordOpenAIRefreshFailure(attemptedAccount, openAIError)
			api.pauseRejectedOpenAIOAuth(ctx, attemptedAccount)
		}
		// Preserve the exact account snapshot used by the failed upstream call.
		// Callers can then conditionally mutate only that credential version and
		// avoid quarantining a concurrently reauthorized account.
		result := &OAuthRefreshResult{Account: attemptedAccount}
		if requestPath && attemptedAccount.Platform == PlatformGrok {
			return result, withGrokCredentialFailureSnapshot(refreshErr, attemptedAccount)
		}
		return result, refreshErr
	}

	// 5. 设置版本号 + 更新 DB
	if newCredentials != nil {
		version := time.Now().UnixMilli()
		if claude {
			version = nextClaudeTokenVersion(attemptedAccount)
		}
		newCredentials["_token_version"] = version
		if claude {
			newCredentials = MergeCredentials(attemptedAccount.Credentials, newCredentials)
			conditionalRepo := api.accountRepo.(ClaudeOAuthRefreshSuccessRepository)
			recoverAuth := force && attemptedAccount.Status == StatusError && isClaudeRefreshAuthError(attemptedAccount.ErrorMessage)
			applied, updateErr := conditionalRepo.UpdateClaudeOAuthCredentialsIfUnchanged(ctx, attemptedAccount, newCredentials, recoverAuth)
			if updateErr != nil {
				_ = api.markClaudeRefreshAttemptUnusable(ctx, attemptedAccount)
				return nil, &providerCycleContainmentRefreshError{err: fmt.Errorf("Claude OAuth rotation persistence failed: %w", updateErr)}
			}
			if !applied {
				_ = api.markClaudeRefreshAttemptUnusable(ctx, attemptedAccount)
				return nil, &providerCycleContainmentRefreshError{err: errOAuthRefreshAccountStateChanged}
			}
			durable, readErr := api.finishClaudeGrant(ctx, attemptedAccount, true)
			if readErr != nil || durable == nil {
				return nil, &providerCycleContainmentRefreshError{err: errors.New("Claude OAuth rotation persisted but durable state is unavailable")}
			}
			freshAccount = durable
			newCredentials = durable.Credentials
		} else if freshAccount.IsGrokOAuth() {
			conditionalRepo, ok := api.accountRepo.(GrokOAuthRefreshSuccessRepository)
			if !ok {
				return nil, &providerConfigurationRefreshError{
					err: fmt.Errorf("grok OAuth refresh success CAS repository is not configured"),
				}
			}
			applied, updateErr := conditionalRepo.UpdateGrokOAuthCredentialsIfUnchanged(
				ctx,
				freshAccount.ID,
				attemptedAccount.Credentials,
				attemptedAccount.ProxyID,
				newCredentials,
			)
			if updateErr != nil {
				slog.Error("oauth_refresh_update_failed",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
					"error", updateErr,
				)
				// The provider may have rotated and consumed the refresh token.
				// Retrying after an ambiguous local persistence result can turn a
				// healthy account into invalid_grant, so contain this provider cycle.
				return nil, &providerCycleContainmentRefreshError{
					err: fmt.Errorf("OAuth refresh succeeded but credential persistence failed: %w", updateErr),
				}
			}
			if !applied {
				currentAccount, readErr := api.accountRepo.GetByID(ctx, freshAccount.ID)
				if readErr != nil || currentAccount == nil {
					if readErr == nil {
						readErr = fmt.Errorf("account not found after Grok OAuth success CAS miss")
					}
					return nil, &providerCycleContainmentRefreshError{
						err: fmt.Errorf("grok OAuth success CAS lost and current state is unavailable: %w", readErr),
					}
				}
				slog.Info("oauth_refresh_success_cas_skipped_stale_credentials",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
				)
				return &OAuthRefreshResult{Account: currentAccount}, nil
			}
			durableAccount, readErr := api.loadDurableAccountAfterPersist(ctx, cacheKey, freshAccount.ID)
			if readErr != nil || durableAccount == nil {
				if readErr == nil {
					readErr = fmt.Errorf("account not found after Grok OAuth success CAS")
				}
				return nil, &providerCycleContainmentRefreshError{
					err: fmt.Errorf("grok OAuth success persisted but durable account state is unavailable: %w", readErr),
				}
			}
			// The CAS changes credentials only. A concurrent admin or scheduler
			// mutation may have changed status, schedulability, or cooldown fields
			// while the provider call was in flight. Return the durable row so
			// post-refresh cache publication cannot restore that stale snapshot.
			freshAccount = durableAccount
		} else if updateErr := persistAccountCredentials(ctx, api.accountRepo, freshAccount, newCredentials); updateErr != nil {
			slog.Error("oauth_refresh_update_failed",
				"account_id", freshAccount.ID,
				"error", updateErr,
			)
			return nil, fmt.Errorf("%w: %v", errOAuthRefreshCredentialPersist, updateErr)
		}
	}

	if requestPath && freshAccount.Platform == PlatformGrok {
		if eligibilityErr := grokOAuthRequestAccountEligibilityError(freshAccount); eligibilityErr != nil {
			return nil, withGrokCredentialFailureSnapshot(eligibilityErr, freshAccount)
		}
	}

	return &OAuthRefreshResult{
		Refreshed:      true,
		NewCredentials: newCredentials,
		Account:        freshAccount,
	}, nil
}

func claudeRefreshReturnedAccess(credentials map[string]any) bool {
	token, _ := credentials["access_token"].(string)
	return oauth.ValidAccessToken(token)
}

func claudeRefreshOutcomeUncertain(err error) bool {
	var grantErr *oauth.TokenError
	return errors.As(err, &grantErr) && (grantErr.RotationUnknown || grantErr.Code == "invalid_token_response")
}

func hasOpenAIRefreshCredentials(account *Account, credentials map[string]any) bool {
	if account == nil || account.Platform != PlatformOpenAI || account.Type != AccountTypeOAuth ||
		account.IsCredentialShadow() || account.IsOpenAIPersonalAccessToken() {
		return false
	}
	accessToken, _ := credentials["access_token"].(string)
	refreshToken, _ := credentials["refresh_token"].(string)
	return strings.TrimSpace(accessToken) != "" && strings.TrimSpace(refreshToken) != ""
}

func persistOpenAIRefreshCredentials(parent context.Context, repo AccountRepository, attempted *Account, credentials map[string]any) (*Account, bool, error) {
	conditionalRepo, ok := repo.(OpenAIOAuthRefreshSuccessRepository)
	if !ok {
		return nil, false, &providerConfigurationRefreshError{err: errors.New("OpenAI OAuth refresh success CAS repository is not configured")}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), defaultOpenAIRefreshPersistTimeout)
	defer cancel()
	credentials["_token_version"] = time.Now().UnixMilli()
	expected := attempted
	replacement := credentials
	for saveAttempt := 0; saveAttempt < 3; saveAttempt++ {
		applied, err := conditionalRepo.UpdateOpenAIOAuthCredentialsIfUnchanged(ctx, attempted.ID, expected.Credentials, expected.ProxyID, replacement)
		if err != nil {
			return nil, false, &providerCycleContainmentRefreshError{err: fmt.Errorf("%w: %v", errOAuthRefreshCredentialPersist, err)}
		}
		// Read the durable row rather than publishing the pre-refresh scheduling
		// snapshot; an administrator may have changed the account while we waited.
		current, err := repo.GetByID(ctx, attempted.ID)
		if err != nil || current == nil || current.ID != attempted.ID {
			return nil, applied, &providerCycleContainmentRefreshError{err: fmt.Errorf("%w: durable account unavailable after OpenAI refresh", errOAuthRefreshCredentialPersist)}
		}
		if applied {
			return current, true, nil
		}
		if current.Platform != PlatformOpenAI || current.Type != AccountTypeOAuth ||
			current.IsCredentialShadow() || current.IsOpenAIPersonalAccessToken() ||
			current.GetCredential("refresh_token") != attempted.GetCredential("refresh_token") ||
			current.GetCredential("access_token") != attempted.GetCredential("access_token") ||
			current.GetCredentialAsInt64("_token_version") != attempted.GetCredentialAsInt64("_token_version") {
			return current, false, nil
		}
		// A proxy or non-token setting edit must not discard a completed rotation.
		// Reapply only this refresh's credential changes to the newest snapshot.
		expected = snapshotOAuthRefreshAccount(current)
		replacement = shallowCopyMap(current.Credentials)
		for key, value := range credentials {
			previous, exists := attempted.Credentials[key]
			if !exists || !reflect.DeepEqual(previous, value) {
				replacement[key] = value
			}
		}
		for key := range attempted.Credentials {
			if _, exists := credentials[key]; !exists {
				delete(replacement, key)
			}
		}
	}
	return nil, false, &providerCycleContainmentRefreshError{err: fmt.Errorf("%w: OpenAI credentials changed repeatedly during persistence", errOAuthRefreshCredentialPersist)}
}

// 轮换结果未知时仅封存这份刷新凭据，仍然有效的访问令牌可用至到期。
func (api *OAuthRefreshAPI) markClaudeRefreshAttemptUnusable(parent context.Context, attempted *Account) error {
	fingerprint := claudeRefreshCredentialFingerprint(attempted)
	api.claudeFailures.Store(attempted.ID, fingerprint)
	// 在外层事务持有行锁时先记入进程内。无论该事务提交还是回滚，都须在释放行锁后再留存结果未知的标记。
	if deferClaudeFailureMarker(parent, func(done context.Context) {
		if err := api.persistClaudeFailureMarker(done, attempted, fingerprint); err != nil {
			slog.Warn("claude_refresh_marker_failed", "account_id", attempted.ID)
		}
	}) {
		return nil
	}
	return api.persistClaudeFailureMarker(parent, attempted, fingerprint)
}

func (api *OAuthRefreshAPI) persistClaudeFailureMarker(parent context.Context, attempted *Account, fingerprint string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), defaultRefreshPostPersistCleanupTimeout)
	defer cancel()
	_, err := api.accountRepo.(ClaudeOAuthRefreshSuccessRepository).MarkClaudeOAuthRefreshTokenUnusableIfUnchanged(ctx, attempted, fingerprint)
	return err
}

func (api *OAuthRefreshAPI) releaseRefreshLock(parent context.Context, cacheKey string) {
	cleanupParent := context.Background()
	if parent != nil {
		cleanupParent = context.WithoutCancel(parent)
	}
	ctx, cancel := context.WithTimeout(cleanupParent, defaultRefreshLockReleaseTimeout)
	defer cancel()
	if err := api.tokenCache.ReleaseRefreshLock(ctx, cacheKey); err != nil {
		slog.Warn("oauth_refresh_lock_release_failed", "cache_key", cacheKey, "error", err)
	}
}

func (api *OAuthRefreshAPI) loadDurableAccountAfterPersist(parent context.Context, cacheKey string, accountID int64) (*Account, error) {
	cleanupParent := context.Background()
	if parent != nil {
		cleanupParent = context.WithoutCancel(parent)
	}
	ctx, cancel := context.WithTimeout(cleanupParent, defaultRefreshPostPersistCleanupTimeout)
	defer cancel()

	// A successful rotation can revoke the access token still cached from the
	// pre-rotation credential document. Trigger deletion at the commit boundary,
	// even if the attempt/parent context was canceled immediately after CAS.
	if api.tokenCache != nil {
		if err := api.tokenCache.DeleteAccessToken(ctx, cacheKey); err != nil {
			slog.Warn("oauth_refresh_post_persist_cache_delete_failed",
				"account_id", accountID,
				"cache_key", cacheKey,
				"error", err,
			)
		}
	}

	return api.accountRepo.GetByID(ctx, accountID)
}

// isInvalidGrantError 检查错误是否为 invalid_grant
func isInvalidGrantError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "invalid_grant")
}

// tryRecoverFromRefreshRace 在 invalid_grant 错误后尝试竞争恢复
// 重新读取 DB，如果 refresh_token 已改变（说明另一个 worker 成功刷新），则返回更新后的 account
func (api *OAuthRefreshAPI) tryRecoverFromRefreshRace(ctx context.Context, usedAccount *Account) (*Account, bool) {
	if api.accountRepo == nil {
		return nil, false
	}
	reReadAccount, err := api.accountRepo.GetByID(ctx, usedAccount.ID)
	if err != nil || reReadAccount == nil {
		return nil, false
	}
	if usedAccount.Platform == PlatformAnthropic && (reReadAccount.ID != usedAccount.ID || reReadAccount.Platform != usedAccount.Platform || reReadAccount.Type != usedAccount.Type || !oauthRenewalAllowed(ctx, reReadAccount, false) || !reflect.DeepEqual(reReadAccount.ProxyID, usedAccount.ProxyID)) {
		return nil, false
	}
	if usedAccount.Platform == PlatformOpenAI && (reReadAccount.ID != usedAccount.ID || !oauthRenewalAllowed(ctx, reReadAccount, false) || !canRecoverOpenAIOAuth(reReadAccount) || reReadAccount.GetCredential("chatgpt_account_id") != usedAccount.GetCredential("chatgpt_account_id")) {
		return nil, false
	}
	usedRT := usedAccount.GetCredential("refresh_token")
	currentRT := reReadAccount.GetCredential("refresh_token")
	if usedRT == "" || currentRT == "" {
		return nil, false
	}
	// refresh_token 不同 → 另一个 worker 已成功刷新
	if usedRT != currentRT {
		return reReadAccount, true
	}
	return nil, false
}

// MergeCredentials 将旧 credentials 中不存在于新 map 的字段保留到新 map 中
func MergeCredentials(oldCreds, newCreds map[string]any) map[string]any {
	if newCreds == nil {
		newCreds = make(map[string]any)
	}
	for k, v := range oldCreds {
		if _, exists := newCreds[k]; !exists {
			newCreds[k] = v
		}
	}
	return newCreds
}

func isClaudeRefreshAuthError(message string) bool {
	return strings.HasPrefix(message, "Authentication failed (401):") || strings.HasPrefix(message, "OAuth 401") || strings.HasPrefix(message, "OAuth refresh failed:")
}

// BuildClaudeAccountCredentials 为 Claude 平台构建 OAuth credentials map
// 消除 Claude 平台没有 BuildAccountCredentials 方法的问题
func BuildClaudeAccountCredentials(tokenInfo *TokenInfo) map[string]any {
	creds := map[string]any{
		"access_token": tokenInfo.AccessToken,
		"expires_in":   strconv.FormatInt(tokenInfo.ExpiresIn, 10),
		"expires_at":   strconv.FormatInt(tokenInfo.ExpiresAt, 10),
	}
	if tokenInfo.TokenType != "" {
		creds["token_type"] = tokenInfo.TokenType
	}
	if tokenInfo.ClientID != "" {
		creds["client_id"] = tokenInfo.ClientID
	}
	if tokenInfo.RefreshTokenExpiresAt != nil {
		creds["refresh_token_expires_at"] = strconv.FormatInt(*tokenInfo.RefreshTokenExpiresAt, 10)
	}
	if tokenInfo.RefreshToken != "" {
		creds["refresh_token"] = tokenInfo.RefreshToken
	}
	if tokenInfo.Scope != "" {
		creds["scope"] = tokenInfo.Scope
	}
	return creds
}
