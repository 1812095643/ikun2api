import type { PlazaModel } from '@/api/modelPlaza'

export const plazaCapabilityKeys = ['reasoning', 'vision', 'tools', 'cache', 'json', 'audio_input', 'audio_output']

// 目录标签与动态识别的能力可能同义。只在展示时去重，保留原始标签供管理员编辑。
const capabilityAliases: Record<string, string[]> = {
  tools: ['工具', '工具调用', 'tool', 'tools', 'function calling', 'tool calling'],
  reasoning: ['推理', 'reasoning'],
  vision: ['视觉', 'vision'],
  cache: ['缓存', 'cache', 'caching'],
  json: ['结构化输出', 'json', 'structured output'],
  audio_input: ['音频输入', 'audio input'],
  audio_output: ['音频输出', 'audio output'],
}

export function plazaDisplayTags(metadata: PlazaModel['metadata'], language: string) {
  if (!metadata) return []
  const tags = language.startsWith('zh') ? metadata.tags_zh ?? metadata.tags_en : metadata.tags_en ?? metadata.tags_zh
  const aliases = new Set((metadata.capabilities ?? []).flatMap(key => capabilityAliases[key] ?? []))
  return (tags ?? []).filter(tag => !aliases.has(tag.trim().toLowerCase()))
}

export function matchesPlazaMetadata(name: string, m: PlazaModel['metadata'], query: string) {
  if (!query || name.toLowerCase().includes(query)) return true
  return !!m && [m.vendor, m.description_zh, m.description_en, ...m.tags_zh ?? [], ...m.tags_en ?? [],
    ...m.catalog_endpoints ?? [], ...(m.capabilities ?? []).flatMap(key => [key, ...capabilityAliases[key] ?? []])]
    .some(value => value?.toLowerCase().includes(query))
}
