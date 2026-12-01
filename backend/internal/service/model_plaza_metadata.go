package service

import "slices"

type PlazaModelMetadata struct {
	ContextWindow   int64    `json:"context_window,omitempty"`
	MaxOutputTokens int64    `json:"max_output_tokens,omitempty"`
	Capabilities    []string `json:"capabilities"`
	UltraEffort     string   `json:"ultra_effort,omitempty"`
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
		if result.ContextWindow == 0 {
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
	if result.ContextWindow <= 0 && result.MaxOutputTokens <= 0 && len(result.Capabilities) == 0 && result.UltraEffort == "" {
		return nil
	}
	return result
}
