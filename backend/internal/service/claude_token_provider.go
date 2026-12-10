package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
)

const (
	claudeTokenRefreshSkew = 3 * time.Minute
	claudeTokenCacheSkew   = 5 * time.Minute
	claudeLockWaitTime     = 200 * time.Millisecond
)

// ClaudeTokenCache token cache interface.
type ClaudeTokenCache = GeminiTokenCache

// ClaudeTokenProvider manages access_token for Claude OAuth and Vertex service account accounts.
type ClaudeTokenProvider struct {
	accountRepo   AccountRepository
	tokenCache    ClaudeTokenCache
	refreshAPI    *OAuthRefreshAPI
	executor      OAuthRefreshExecutor
	refreshPolicy ProviderRefreshPolicy
}

func NewClaudeTokenProvider(
	accountRepo AccountRepository,
	tokenCache ClaudeTokenCache,
) *ClaudeTokenProvider {
	return &ClaudeTokenProvider{
		accountRepo:   accountRepo,
		tokenCache:    tokenCache,
		refreshPolicy: ClaudeProviderRefreshPolicy(),
	}
}

// SetRefreshAPI injects unified OAuth refresh API and executor.
func (p *ClaudeTokenProvider) SetRefreshAPI(api *OAuthRefreshAPI, executor OAuthRefreshExecutor) {
	p.refreshAPI = api
	p.executor = executor
}

// SetRefreshPolicy injects caller-side refresh policy.
func (p *ClaudeTokenProvider) SetRefreshPolicy(policy ProviderRefreshPolicy) {
	p.refreshPolicy = policy
}

// GetAccessToken returns a valid access_token.
func (p *ClaudeTokenProvider) GetAccessToken(ctx context.Context, account *Account) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Platform != PlatformAnthropic || (!account.IsOAuth() && account.Type != AccountTypeServiceAccount) {
		return "", errors.New("not an anthropic oauth or service account")
	}
	if account.Type == AccountTypeServiceAccount {
		return p.getServiceAccountAccessToken(ctx, account)
	}
	token, _, err := p.claudeAccess(ctx, account)
	return token, err
}

// 返回取得此令牌的账号快照，让上游 401 精确对应到当时的授权代次。
func (p *ClaudeTokenProvider) claudeAccess(ctx context.Context, account *Account) (string, *Account, error) {
	requested := account
	// 仅凭缓存中的令牌不能判断授权归属或过期时间。
	var err error
	account, err = p.currentClaudeAccount(ctx, requested)
	if err != nil {
		return "", nil, err
	}
	cacheKey := ClaudeTokenCacheKey(account)
	needsRefresh := (&ClaudeTokenRefresher{}).NeedsRefresh(account, claudeTokenRefreshSkew)
	refreshFailed := false
	if !needsRefresh && !accountNeedsClaudeForceTokenRefresh(account) && p.tokenCache != nil {
		if token, err := p.tokenCache.GetAccessToken(ctx, cacheKey); err == nil && token == account.GetCredential("access_token") && claudeAccessTokenUsable(account) {
			return token, account, nil
		}
	}
	if needsRefresh && p.refreshAPI != nil && p.executor != nil {
		result, err := p.refreshAPI.RefreshIfNeeded(withOAuthRefreshRequestPath(ctx), account, p.executor, claudeTokenRefreshSkew)
		if err != nil {
			if errors.Is(err, ErrProxyQuarantined) {
				return "", nil, err
			}
			if p.refreshPolicy.OnRefreshError == ProviderRefreshErrorReturn {
				return "", nil, err
			}
			refreshFailed = true
		} else if result.LockHeld {
			refreshFailed = true
			if p.refreshPolicy.OnLockHeld == ProviderLockHeldWaitForCache {
				if err := sleepWithContext(ctx, claudeLockWaitTime); err != nil {
					return "", nil, err
				}
			}
		} else if result.Account != nil {
			account = result.Account
		}
	} else if needsRefresh {
		refreshFailed = true
	}
	if refreshFailed {
		// 等待或刷新失败期间，其他实例可能已经完成续期。
		account, err = p.currentClaudeAccount(ctx, requested)
		if err != nil {
			return "", nil, err
		}
	} else if err := validateClaudeCredentialAccount(requested, account); err != nil {
		return "", nil, err
	}
	if !claudeAccessTokenUsable(account) || accountNeedsClaudeForceTokenRefresh(account) {
		return "", nil, errors.New("Claude access token unavailable or expired; refresh or reauthentication required")
	}
	accessToken := account.GetCredential("access_token")
	if p.tokenCache != nil {
		ttl := 30 * time.Minute
		if refreshFailed {
			ttl = p.refreshPolicy.FailureTTL
			if ttl <= 0 {
				ttl = time.Minute
			}
		}
		if expiresAt := account.GetCredentialAsTime("expires_at"); expiresAt != nil {
			remaining := time.Until(*expiresAt)
			if !refreshFailed && remaining > claudeTokenCacheSkew {
				remaining -= claudeTokenCacheSkew
			}
			if remaining < ttl {
				ttl = remaining
			}
		}
		if ttl <= 0 {
			return "", nil, errors.New("Claude access token expired; reauthentication required")
		}
		if err := p.tokenCache.SetAccessToken(ctx, cacheKey, accessToken, ttl); err != nil {
			slog.Warn("claude_token_cache_set_failed", "account_id", account.ID, "error", err)
		}
	}
	return accessToken, account, nil
}

func claudeAccessTokenUsable(account *Account) bool {
	if account == nil || !oauth.ValidAccessToken(account.GetCredential("access_token")) {
		return false
	}
	expiresAt := account.GetCredentialAsTime("expires_at")
	if expiresAt == nil {
		return account.GetCredential("expires_at") == ""
	}
	return time.Now().Before(*expiresAt)
}

func (p *ClaudeTokenProvider) currentClaudeAccount(ctx context.Context, requested *Account) (*Account, error) {
	current := requested
	if p.accountRepo != nil {
		var err error
		current, err = p.accountRepo.GetByID(ctx, requested.ID)
		if err != nil {
			return nil, err
		}
	}
	return current, validateClaudeCredentialAccount(requested, current)
}

func validateClaudeCredentialAccount(requested, current *Account) error {
	if current == nil || current.ID != requested.ID || current.Type != requested.Type || !current.IsAnthropicOAuthOrSetupToken() ||
		!current.IsActive() || current.IsCredentialShadow() || !sameClaudeWebProxy(requested.ProxyID, current.ProxyID) {
		return errors.New("Claude credential account is inactive or changed")
	}
	if current.IsProxyQuarantined() {
		return ErrProxyQuarantined
	}
	return nil
}

func (p *ClaudeTokenProvider) getServiceAccountAccessToken(ctx context.Context, account *Account) (string, error) {
	return getVertexServiceAccountAccessToken(ctx, p.tokenCache, account)
}
