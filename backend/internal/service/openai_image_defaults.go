package service

import "strings"

var openAIImagesDefaultFields = [...]struct {
	key   string
	value string
}{
	{key: "size", value: openAIImagesDefaultSize},
	{key: "quality", value: openAIImagesDefaultQuality},
}

func openAIImageParameterMissing(value any) bool {
	if value == nil {
		return true
	}
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) == ""
}

// 仅补 GPT 生图工具的缺省字段；显式值（含 auto）及其他厂商模型保持原样。
func applyOpenAIImageToolDefaults(tool, body map[string]any) bool {
	model := strings.TrimSpace(firstNonEmptyString(tool["model"]))
	if model != "" && !IsGPTImageGenerationModel(model) {
		return false
	}
	modified := false
	for _, field := range openAIImagesDefaultFields {
		if !openAIImageParameterMissing(tool[field.key]) {
			continue
		}
		value := body[field.key]
		if openAIImageParameterMissing(value) {
			value = field.value
		}
		tool[field.key] = value
		modified = true
	}
	return modified
}
