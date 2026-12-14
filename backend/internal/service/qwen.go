package service

import (
	"net/url"
	"sort"
	"strings"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
)

const DefaultQwenTestModel = "qwen3.5-flash"

// 未设置映射时使用支持 Responses 的千问模型。返回新切片，供各处独立过滤。
func DefaultQwenModelIDs() []string {
	return []string{DefaultQwenTestModel, "qwen3.5-plus", "qwen3.6-plus", "qwen3.6-flash", "qwen3.7-flash", "qwen3.7-plus", "qwen3.7-max", "qwen3.8-flash", "qwen3.8-max", "qwen4-max"}
}

func QwenModels(ids []string) []openai.Model {
	models := make([]openai.Model, 0, len(ids))
	for _, id := range ids {
		models = append(models, openai.Model{ID: id, Object: "model", Type: "model", OwnedBy: PlatformQwen, DisplayName: id})
	}
	return models
}

func (a *Account) QwenTestModels() []openai.Model {
	var ids []string
	mapping := a.GetModelMapping()
	if len(mapping) > 0 {
		for id := range mapping {
			if !strings.Contains(id, "*") && a.IsModelSupported(id) {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
	}
	for _, id := range DefaultQwenModelIDs() {
		if _, exact := mapping[id]; !exact && a.IsModelSupported(id) {
			ids = append(ids, id)
		}
	}
	return QwenModels(ids)
}

// 切换原生协议时只调整百炼约定的路径，保留配置的地域、业务空间和自定义中转主机。
func qwenBaseURL(base, protocol string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return LookupProviderProfile(PlatformQwen).DefaultBaseURL(AccountModePayG, protocol)
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	path := strings.TrimRight(u.Path, "/")
	switch path {
	case "/compatible-mode/v1", "/apps/anthropic":
		if protocol == APIProtocolAnthropic {
			u.Path = "/apps/anthropic"
		} else {
			u.Path = "/compatible-mode/v1"
		}
		return u.String()
	}
	return base
}

func validateQwenAccount(account *Account) error {
	if account.Platform != PlatformQwen {
		return nil
	}
	if account.Type != AccountTypeAPIKey {
		return infraerrors.BadRequest("QWEN_API_KEY_ONLY", "千问仅支持 API Key 接入")
	}
	key, _ := account.Credentials["api_key"].(string)
	if strings.TrimSpace(key) == "" {
		return infraerrors.BadRequest("QWEN_API_KEY_REQUIRED", "请填写千问 API Key")
	}
	protocol := strings.TrimSpace(account.GetCredential("api_protocol"))
	if protocol != "" && protocol != APIProtocolAdaptive && !account.providerSupportsProtocol(protocol) {
		return infraerrors.BadRequest("QWEN_PROTOCOL_UNSUPPORTED", "请选择千问支持的上游协议")
	}
	return nil
}

// Ollama 的 qwen3.5:397b 等标签名只经显式路由，避免组合分组误选千问。
func isQwenModelID(model string) bool {
	suffix, ok := strings.CutPrefix(model, "qwen")
	return ok && len(suffix) > 1 && !strings.Contains(suffix, ":") &&
		(suffix[0] == '-' || (suffix[0] >= '0' && suffix[0] <= '9'))
}
