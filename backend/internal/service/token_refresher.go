package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/oauth"
)

// TokenRefresher 定义平台特定的token刷新策略接口
// 通过此接口可以扩展支持不同平台（Anthropic/OpenAI/Gemini）
type TokenRefresher interface {
	// CanRefresh 检查此刷新器是否能处理指定账号
	CanRefresh(account *Account) bool

	// NeedsRefresh 检查账号的token是否需要刷新
	NeedsRefresh(account *Account, refreshWindow time.Duration) bool

	// Refresh 执行token刷新，返回更新后的credentials
	// 注意：返回的map应该保留原有credentials中的所有字段，只更新token相关字段
	Refresh(ctx context.Context, account *Account) (map[string]any, error)
}

// ClaudeTokenRefresher 处理Anthropic/Claude OAuth token刷新
type ClaudeTokenRefresher struct {
	oauthService *OAuthService
}

// NewClaudeTokenRefresher 创建Claude token刷新器
func NewClaudeTokenRefresher(oauthService *OAuthService) *ClaudeTokenRefresher {
	return &ClaudeTokenRefresher{
		oauthService: oauthService,
	}
}

// CacheKey 返回用于分布式锁的缓存键
func (r *ClaudeTokenRefresher) CacheKey(account *Account) string {
	return ClaudeTokenCacheKey(account)
}

// CanRefresh 检查是否能处理此账号
// 处理 anthropic 平台的 oauth 与 setup-token 类型账号。
// 是否可续期以账号实际保存的刷新凭据和期限为准。
func (r *ClaudeTokenRefresher) CanRefresh(account *Account) bool {
	return account != nil && account.IsAnthropicOAuthOrSetupToken() && !account.IsCredentialShadow()
}

// NeedsRefresh 对有刷新凭据的账号检查访问期限及上次请求的 401 标记。
func (r *ClaudeTokenRefresher) NeedsRefresh(account *Account, refreshWindow time.Duration) bool {
	if !r.CanRefresh(account) || !claudeRefreshTokenUsable(account) {
		return false
	}
	expiresAt := account.GetCredentialAsTime("expires_at")
	return strings.TrimSpace(account.GetCredential("access_token")) == "" || accountNeedsClaudeForceTokenRefresh(account) || expiresAt == nil || time.Until(*expiresAt) <= refreshWindow
}

const claudeForceTokenRefreshKey = "claude_force_token_refresh"
const claudeUnusableRefreshTokenKey = "claude_unusable_refresh_token"

func claudeCredentialFingerprint(token string) string {
	if strings.TrimSpace(token) == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

func claudeRefreshTokenUsable(account *Account) bool {
	if account == nil || strings.TrimSpace(account.GetCredential("refresh_token")) == "" {
		return false
	}
	if expiry := account.GetCredential("refresh_token_expires_at"); expiry != "" {
		expiresAt := account.GetCredentialAsTime("refresh_token_expires_at")
		if expiresAt == nil || !time.Now().Before(*expiresAt) {
			return false
		}
	}
	if account.IsCredentialShadow() {
		return false
	}
	blocked, _ := account.Extra[claudeUnusableRefreshTokenKey].(string)
	return blocked == "" || blocked != claudeRefreshCredentialFingerprint(account)
}

func claudeRefreshCredentialFingerprint(account *Account) string {
	clientID := oauth.EffectiveClientID(account.GetCredential("client_id"))
	// 访问令牌到期不代表发生了新授权，不能因此重新尝试已消费的刷新令牌。
	return claudeCredentialFingerprint(fmt.Sprintf("%s\x00%s\x00%s\x00%d", clientID, account.GetCredential("refresh_token"),
		account.GetCredential("access_token"), account.GetCredentialAsInt64("_token_version")))
}

func accountNeedsClaudeForceTokenRefresh(account *Account) bool {
	if account == nil {
		return false
	}
	marker, _ := account.Extra[claudeForceTokenRefreshKey].(string)
	return marker != "" && marker == claudeAccessIdentity(account, account.GetCredential("access_token"))
}

func claudeAccessIdentity(account *Account, token string) string {
	if account == nil || token == "" {
		return ""
	}
	return claudeCredentialFingerprint(fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s\x00%d", account.ID, account.Type,
		oauth.EffectiveClientID(account.GetCredential("client_id")), token, account.GetCredential("refresh_token"), account.GetCredentialAsInt64("_token_version")))
}

type claudeSentAccessTokenKey struct{}

// 请求上下文只传授权摘要，不保存令牌原文。
func withClaudeSentAccessToken(ctx context.Context, account *Account, token string) context.Context {
	if account == nil || account.Platform != PlatformAnthropic || !account.IsOAuth() {
		return ctx
	}
	return context.WithValue(ctx, claudeSentAccessTokenKey{}, claudeAccessIdentity(account, token))
}

// Refresh 执行token刷新
// 保留原有credentials中的所有字段，只更新token相关字段
func (r *ClaudeTokenRefresher) Refresh(ctx context.Context, account *Account) (map[string]any, error) {
	tokenInfo, err := r.oauthService.RefreshAccountToken(ctx, account)
	if err != nil {
		return nil, err
	}

	newCredentials := BuildClaudeAccountCredentials(tokenInfo)
	newCredentials = MergeCredentials(account.Credentials, newCredentials)

	return newCredentials, nil
}

// OpenAITokenRefresher 处理 OpenAI OAuth token刷新
type OpenAITokenRefresher struct {
	openaiOAuthService *OpenAIOAuthService
	accountRepo        AccountRepository
}

// NewOpenAITokenRefresher 创建 OpenAI token刷新器
func NewOpenAITokenRefresher(openaiOAuthService *OpenAIOAuthService, accountRepo AccountRepository) *OpenAITokenRefresher {
	return &OpenAITokenRefresher{
		openaiOAuthService: openaiOAuthService,
		accountRepo:        accountRepo,
	}
}

// CacheKey 返回用于分布式锁的缓存键
func (r *OpenAITokenRefresher) CacheKey(account *Account) string {
	return OpenAITokenCacheKey(account)
}

// CanRefresh 检查是否能处理此账号
func (r *OpenAITokenRefresher) CanRefresh(account *Account) bool {
	if account.IsCredentialShadow() {
		return false
	}
	return account.Platform == PlatformOpenAI && account.Type == AccountTypeOAuth
}

// NeedsRefresh 检查token是否需要刷新
// 缺少过期时间时，暂停账号没有业务流量兜底，按最近一次轮换时间限频补刷。
func (r *OpenAITokenRefresher) NeedsRefresh(account *Account, refreshWindow time.Duration) bool {
	if account.IsOpenAIPersonalAccessToken() || strings.HasPrefix(strings.TrimSpace(account.GetOpenAIAccessToken()), "at-") {
		return false
	}
	if strings.TrimSpace(account.GetOpenAIRefreshToken()) == "" {
		return false
	}
	expiresAt := openAIAccessTokenExpiresAt(account)
	if expiresAt == nil {
		if account.Status == StatusInactive || !account.Schedulable {
			return time.Since(time.UnixMilli(account.GetCredentialAsInt64("_token_version"))) >= time.Hour
		}
		return account.IsRateLimited()
	}

	return time.Until(*expiresAt) < refreshWindow
}

// Refresh 执行token刷新
// 保留原有credentials中的所有字段，只更新token相关字段
func (r *OpenAITokenRefresher) Refresh(ctx context.Context, account *Account) (map[string]any, error) {
	tokenInfo, err := r.openaiOAuthService.RefreshAccountToken(ctx, account)
	if err != nil {
		return nil, err
	}

	// 使用服务提供的方法构建新凭证，并保留原有字段
	newCredentials := r.openaiOAuthService.BuildAccountCredentials(tokenInfo)
	newCredentials = MergeCredentials(account.Credentials, newCredentials)
	newCredentials = NormalizeOpenAIPersonalAccessTokenCredentials(account, tokenInfo, newCredentials)

	return newCredentials, nil
}
