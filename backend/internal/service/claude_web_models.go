package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
)

func claudeWebIdentityMapping(models []claudeweb.AccountModel) map[string]any {
	mapping := make(map[string]any, len(models))
	for _, model := range models {
		mapping[model.ID] = model.ID
		if model.Thinking && !strings.HasSuffix(model.ID, "-thinking") {
			mapping[model.ID+"-thinking"] = model.ID + "-thinking"
		}
	}
	return mapping
}

func (a *Account) hasDefaultClaudeWebModelMapping() bool {
	raw, exists := a.Credentials["model_mapping"]
	if !exists || raw == nil {
		return true
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return false
	}
	models := a.claudeWebModels()
	expected := claudeWebIdentityMapping(models)
	if len(mapping) != len(models) && len(mapping) != len(expected) {
		return false
	}
	for _, model := range models {
		if target, ok := mapping[model.ID].(string); !ok || target != model.ID {
			return false
		}
	}
	for source, target := range mapping {
		if target != source || expected[source] == nil {
			return false
		}
	}
	return true
}

// ClaudeWebSelectableModelIDs 返回上游目录和账号映射共同支持的入口 ID，不受当前白名单勾选影响。
func (a *Account) ClaudeWebSelectableModelIDs() []string {
	upstream := make(map[string]bool)
	candidates := make([]string, 0)
	for _, model := range a.claudeWebModels() {
		upstream[model.ID] = true
		candidates = append(candidates, model.ID)
		if model.Thinking && !strings.HasSuffix(model.ID, "-thinking") {
			upstream[model.ID+"-thinking"] = true
			candidates = append(candidates, model.ID+"-thinking")
		}
	}
	mapping := a.GetModelMapping()
	for model := range mapping {
		if !strings.Contains(model, "*") {
			candidates = append(candidates, model)
		}
	}
	out := make([]string, 0)
	for _, id := range candidates {
		target, mapped := a.ResolveMappedModel(id)
		if (len(mapping) == 0 || mapped) && upstream[target] {
			out = append(out, id)
		}
	}
	return dedupeAndSortModelIDs(out)
}

func (s *ClaudeWebService) syncModelCatalog(ctx context.Context, account *Account) (catalog *UpstreamModelCatalog, retErr error) {
	ctx, diagnostic := s.startDiagnostic(ctx, account, "sync_models")
	defer func() {
		diagnostic.finish(ctx, nil, account, retErr)
		s.applyWebAccountError(ctx, account, "", retErr)
	}()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	client, err := s.client(ctx, account, "")
	if err != nil {
		if errors.Is(err, ErrClaudeWebDisabled) {
			return nil, newUpstreamModelSyncConfigError(ErrClaudeWebDisabled.Message, err)
		}
		return nil, newUpstreamModelSyncConfigError("请检查 Web 账号的 SK 和代理配置，再同步模型", err)
	}
	info, err := client.GetUserInfo()
	if err != nil {
		return nil, newUpstreamModelSyncUpstreamError("暂时无法读取 Web 模型目录，请检查 SK 和代理后重试", err)
	}
	if org := account.GetCredential("org_uuid"); org != "" && info.OrgUUID != org {
		return nil, newUpstreamModelSyncConfigError("Web 账号的组织已变化，请重新验证账号后再同步模型", nil)
	}
	if len(info.Models) == 0 {
		return nil, newUpstreamModelSyncUpstreamError("上游未返回可用模型，已保留现有模型目录", nil)
	}

	extra := map[string]any{ClaudeWebModelsExtraKey: info.Models}
	credentials := map[string]any{}
	updateDefault := account.hasDefaultClaudeWebModelMapping()
	if updateDefault {
		credentials["model_mapping"] = claudeWebIdentityMapping(info.Models)
	}
	if key, changed := client.LatestSessionKey(); changed {
		sealed, err := s.rotatedSessionCipher(account, key)
		if err != nil {
			return nil, newUpstreamModelSyncInternalError("同步的模型目录未保存，请稍后重试", err)
		}
		if sealed != "" {
			credentials["session_key"] = sealed
			extra[claudeWebIdentityKey] = s.hash([]byte(key))
		}
	}
	if err := s.persistWebAccountSnapshotChecked(ctx, account, extra, credentials, nil, updateDefault); err != nil {
		if errors.Is(err, ErrClaudeWebAccountChanged) {
			return nil, newUpstreamModelSyncConfigError(ErrClaudeWebAccountChanged.Message, err)
		}
		return nil, newUpstreamModelSyncInternalError("同步的模型目录未保存，请稍后重试", err)
	}

	updated := *account
	updated.Extra = extra
	if updateDefault {
		updated.Credentials = credentials
	}
	return &UpstreamModelCatalog{Models: updated.ClaudeWebSelectableModelIDs(), DiscoverySource: "upstream"}, nil
}
