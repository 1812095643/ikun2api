package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claude"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/httpclient"
)

const claudeCodeFlagsURL = "https://api.anthropic.com/api/eval/sdk-zAZezfDKGoZuXXKe"
const claudeCodeFlagsMaxBody = 4 << 20

type ClaudeCodeFlags struct {
	FetchedAt     time.Time                  `json:"fetched_at"`
	Source        string                     `json:"source"`
	ClientVersion string                     `json:"client_version"`
	Features      map[string]json.RawMessage `json:"features"`
}

type claudeFlagsAccounts interface {
	GetByID(context.Context, int64) (*Account, error)
}
type claudeFlagsIdentity interface {
	GetDeviceID(context.Context, int64) (string, error)
}

// ClaudeCodeFlagsService performs isolated remote evaluation, without exposures
// or saving flags into the gateway's runtime policy.
type ClaudeCodeFlagsService struct {
	accounts claudeFlagsAccounts
	proxies  ProxyRepository
	identity claudeFlagsIdentity
	do       func(*http.Request, string) (*http.Response, error)
	risk     *claudeCodeRiskMonitor
}

func NewClaudeCodeFlagsService(accounts AccountRepository, proxies ProxyRepository, identity IdentityStore) *ClaudeCodeFlagsService {
	return &ClaudeCodeFlagsService{accounts: accounts, proxies: proxies, identity: identity, do: func(req *http.Request, proxy string) (*http.Response, error) {
		client, err := httpclient.GetClient(httpclient.Options{ProxyURL: proxy, Timeout: 20 * time.Second, ValidateResolvedIP: true})
		if err != nil {
			return nil, err
		}
		isolated := *client
		isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		return isolated.Do(req)
	}}
}

func (s *ClaudeCodeFlagsService) Query(ctx context.Context, id int64) (*ClaudeCodeFlags, error) {
	if s.risk != nil {
		return s.risk.check(ctx, id, true)
	}
	return s.queryRemote(ctx, id)
}

func (s *ClaudeCodeFlagsService) queryRemote(ctx context.Context, id int64) (*ClaudeCodeFlags, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	a, err := s.accounts.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil || a.Platform != PlatformAnthropic || a.Type != AccountTypeOAuth || a.ParentAccountID != nil {
		return nil, infraerrors.BadRequest("CLAUDE_FLAGS_OAUTH_REQUIRED", "Claude OAuth account required")
	}
	if a.IsProxyQuarantined() || (a.ProxyID == nil && a.ProxyFallbackOriginID != nil) {
		return nil, ErrProxyQuarantined
	}
	proxy := ""
	if a.ProxyID != nil {
		p, err := s.proxies.GetByID(ctx, *a.ProxyID)
		if err != nil {
			return nil, ErrProxyQuarantined
		}
		proxy, err = snapshotProxyURL(&AccountProxySnapshot{ProxyID: a.ProxyID, Proxy: p}, time.Now())
		if err != nil || proxy == "" {
			return nil, ErrProxyQuarantined
		}
	}
	// 观察只读取当前授权和已绑定的设备身份，不在后台轮换凭据或新建设备。
	token := strings.TrimSpace(a.GetCredential("access_token"))
	expiry := a.GetCredentialAsTime("expires_at")
	if token == "" || (expiry != nil && !expiry.After(time.Now())) {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_TOKEN_UNAVAILABLE", "账号当前没有可用的授权")
	}
	device, err := s.identity.GetDeviceID(ctx, id)
	if err != nil || !ValidClaudeDeviceID(device) {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_IDENTITY_UNAVAILABLE", "账号尚无可用的设备记录")
	}
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	version := claude.EffectiveCLIVersion()
	attributes := map[string]any{"id": device, "deviceID": device, "platform": platform, "userType": "external", "appVersion": version}
	for key, credential := range map[string]string{"accountUUID": "account_uuid", "organizationUUID": "org_uuid"} {
		if value := a.GetCredential(credential); value != "" {
			attributes[key] = value
		}
	}
	body, err := json.Marshal(map[string]any{"attributes": attributes, "forcedVariations": map[string]any{}, "forcedFeatures": []any{}, "url": ""})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, claudeCodeFlagsURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", claude.BetaOAuth)
	req.Header.Set("User-Agent", "IKUN2api/flags-viewer")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := s.do(req, proxy)
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("CLAUDE_FLAGS_QUERY_FAILED", "cloud flags request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, infraerrors.New(http.StatusBadGateway, "CLAUDE_FLAGS_QUERY_FAILED", fmt.Sprintf("cloud flags upstream HTTP %d", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, claudeCodeFlagsMaxBody+1))
	if err != nil || len(data) > claudeCodeFlagsMaxBody {
		return nil, invalidClaudeFlags()
	}
	features, err := decodeClaudeCodeFlags(data)
	if err != nil {
		return nil, err
	}
	return &ClaudeCodeFlags{FetchedAt: time.Now().UTC(), Source: claudeCodeFlagsURL, ClientVersion: version, Features: features}, nil
}

func invalidClaudeFlags() error {
	return infraerrors.New(http.StatusBadGateway, "CLAUDE_FLAGS_INVALID_RESPONSE", "invalid cloud flags response")
}

// Match 2.1.316 processRemoteEvalPayload: value takes precedence over
// defaultValue even when null/false/zero; malformed or valueless entries are skipped.
func decodeClaudeCodeFlags(data []byte) (map[string]json.RawMessage, error) {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(data, &envelope) != nil || envelope == nil {
		return nil, invalidClaudeFlags()
	}
	if _, ok := envelope["error"]; ok {
		return nil, invalidClaudeFlags()
	}
	var entries map[string]json.RawMessage
	if json.Unmarshal(envelope["features"], &entries) != nil || entries == nil {
		return nil, invalidClaudeFlags()
	}
	values := make(map[string]json.RawMessage, len(entries))
	for name, raw := range entries {
		var feature map[string]json.RawMessage
		if json.Unmarshal(raw, &feature) != nil || feature == nil {
			continue
		}
		if value, ok := feature["value"]; ok {
			values[name] = value
		} else if value, ok := feature["defaultValue"]; ok {
			values[name] = value
		}
	}
	if len(entries) > 0 && len(values) == 0 {
		return nil, invalidClaudeFlags()
	}
	return values, nil
}

// SetMonitoring 仅管理员的显式操作可以开启周期查询。
func (s *ClaudeCodeFlagsService) SetMonitoring(ctx context.Context, id int64, enabled bool) error {
	if s == nil {
		return infraerrors.ServiceUnavailable("CLAUDE_FLAGS_UNAVAILABLE", "观察服务暂不可用")
	}
	writer, ok := s.accounts.(interface {
		SetClaudeCodeMonitorEnabled(context.Context, int64, bool) (bool, error)
	})
	if !ok {
		return infraerrors.ServiceUnavailable("CLAUDE_FLAGS_UNAVAILABLE", "账号观察设置暂不可写入")
	}
	saved, err := writer.SetClaudeCodeMonitorEnabled(ctx, id, enabled)
	if err != nil {
		return err
	}
	if !saved {
		return infraerrors.BadRequest("CLAUDE_FLAGS_OAUTH_REQUIRED", "仅支持 Claude OAuth 主账号")
	}
	return nil
}
