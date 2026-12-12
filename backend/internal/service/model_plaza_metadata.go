package service

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/openai"
)

type PlazaModelMetadata struct {
	Vendor           string   `json:"vendor,omitempty"`
	DescriptionZH    string   `json:"description_zh,omitempty"`
	DescriptionEN    string   `json:"description_en,omitempty"`
	TagsZH           []string `json:"tags_zh,omitempty"`
	TagsEN           []string `json:"tags_en,omitempty"`
	CatalogContext   int64    `json:"catalog_context,omitempty"`
	CatalogEndpoints []string `json:"catalog_endpoints,omitempty"`
	ContextWindow    int64    `json:"context_window,omitempty"`
	MaxOutputTokens  int64    `json:"max_output_tokens,omitempty"`
	Capabilities     []string `json:"capabilities"`
	UltraEffort      string   `json:"ultra_effort,omitempty"`
}

// 能力只读取现有模型目录与 Codex 描述，未知条目不按名称猜测。
func (s *ModelPlazaService) plazaModelMetadata(model string) *PlazaModelMetadata {
	result := &PlazaModelMetadata{Capabilities: []string{}}
	add := func(value string) {
		if !slices.Contains(result.Capabilities, value) {
			result.Capabilities = append(result.Capabilities, value)
		}
	}
	if s.pricingService != nil {
		if p := s.pricingService.GetIdentifiedModelPricing(model); p != nil {
			result.ContextWindow, result.MaxOutputTokens = p.MaxInputTokens, p.MaxOutputTokens
			if p.ContextWindow > 0 {
				result.ContextWindow = p.ContextWindow
			}
			for _, capability := range []struct {
				name    string
				enabled *bool
			}{
				{"vision", p.SupportsVision}, {"audio_input", p.SupportsAudioInput},
				{"audio_output", p.SupportsAudioOutput}, {"tools", p.SupportsFunctionCalling},
				{"reasoning", p.SupportsReasoning}, {"json", p.SupportsResponseSchema},
			} {
				if capability.enabled != nil && *capability.enabled {
					add(capability.name)
				}
			}
			if p.SupportsPromptCaching {
				add("cache")
			}
		}
	}
	if isOpenAIGPT6Model(model) || isOpenAIGPT56Model(model) {
		descriptor := newConfiguredCodexModelDescriptor(model)
		if result.ContextWindow == 0 && !openai.IsGPT63AstraModelSpelling(model) {
			result.ContextWindow = int64(descriptor.ContextWindow)
		}
		if len(descriptor.SupportedReasoningLevels) > 0 {
			add("reasoning")
		}
		if descriptor.SupportsParallelToolCalls {
			add("tools")
		}
		if descriptor.MultiAgentReasoningEffort != nil {
			result.UltraEffort = *descriptor.MultiAgentReasoningEffort
		}
	}
	if openai.IsGPT63AstraModelSpelling(model) {
		model = openai.GPT63AstraModelID
	}
	if entry := findPlazaMetadata(model); entry != nil {
		result.Vendor = entry.Vendor
		result.DescriptionZH, result.DescriptionEN = entry.DescriptionZH, entry.DescriptionEN
		result.TagsZH, result.TagsEN = slices.Clone(entry.TagsZH), slices.Clone(entry.TagsEN)
		if result.ContextWindow <= 0 {
			result.CatalogContext = entry.Context
		}
		if result.MaxOutputTokens <= 0 {
			result.MaxOutputTokens = entry.MaxOutputTokens
		}
		result.CatalogEndpoints = slices.Clone(entry.Endpoints)
	}
	if result.Vendor == "" && result.DescriptionZH == "" && result.DescriptionEN == "" && len(result.TagsZH)+len(result.TagsEN)+len(result.CatalogEndpoints) == 0 && result.CatalogContext <= 0 && result.ContextWindow <= 0 && result.MaxOutputTokens <= 0 && len(result.Capabilities) == 0 && result.UltraEffort == "" {
		return nil
	}
	return result
}

// 模型广场展示目录合并 New API 使用的 Basellm 双语元数据与各厂商官方规格。
//
//go:embed data/model_plaza_catalog.json
var plazaMetadataJSON []byte

type plazaMetadataEntry struct {
	Name            string   `json:"name"`
	Rule            int      `json:"rule"`
	Vendor          string   `json:"vendor"`
	DescriptionZH   string   `json:"description_zh"`
	DescriptionEN   string   `json:"description_en"`
	TagsZH          []string `json:"tags_zh"`
	TagsEN          []string `json:"tags_en"`
	Context         int64    `json:"context"`
	MaxOutputTokens int64    `json:"max_output_tokens"`
	Endpoints       []string `json:"endpoints"`
}

var plazaMetadataExact, plazaMetadataRules = func() (map[string]*plazaMetadataEntry, []*plazaMetadataEntry) {
	var entries []plazaMetadataEntry
	if err := json.Unmarshal(plazaMetadataJSON, &entries); err != nil {
		panic("invalid embedded model plaza catalog: " + err.Error())
	}
	exact := make(map[string]*plazaMetadataEntry, len(entries))
	var rules []*plazaMetadataEntry
	for i := range entries {
		entry := &entries[i]
		if entry.Rule == 0 {
			exact[strings.ToLower(entry.Name)] = entry
		} else {
			rules = append(rules, entry)
		}
	}
	return exact, rules
}()

// 与 New API 一致，精确记录优先，其次前缀、后缀和包含；不跨厂商猜模型规格。
func findPlazaMetadata(name string) *plazaMetadataEntry {
	name = strings.ToLower(strings.TrimSpace(name))
	if entry := plazaMetadataExact[name]; entry != nil {
		return entry
	}
	for _, rule := range []int{1, 3, 2} {
		var best *plazaMetadataEntry
		for _, entry := range plazaMetadataRules {
			if entry.Rule != rule {
				continue
			}
			key := strings.ToLower(entry.Name)
			if rule == 1 && strings.HasPrefix(name, key) || rule == 3 && strings.HasSuffix(name, key) || rule == 2 && strings.Contains(name, key) {
				if best == nil || len(entry.Name) > len(best.Name) {
					best = entry
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}
