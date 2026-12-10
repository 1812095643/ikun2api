export function isGeminiImageGenerationModel(model: unknown, modelMapping?: unknown): boolean {
  if (typeof model !== 'string') return false
  const modelId = model.trim().toLowerCase().replace(/^models\//, '')
  // Banana 的版本名不含 image，仍须进入生图提示词和图片预览流程。
  if ((modelId.startsWith('gemini-') && modelId.includes('-image')) ||
    /^gemini-nano-banana-\d+(?:\.\d+)*$/.test(modelId)) return true
  if (modelMapping && typeof modelMapping === 'object' && !Array.isArray(modelMapping)) {
    return isGeminiImageGenerationModel((modelMapping as Record<string, unknown>)[model])
  }
  return false
}
