import type { GroupPlatform } from '@/types'
import { getCcSwitchFormats, type CcSwitchApiFormat, type CcSwitchClientType } from '@/utils/ccswitchImport'
import type { ModelOffer } from './modelOfferPricing'

const endpoints = {
  responses: { label: 'OpenAI Responses', path: '/v1/responses' },
  chat: { label: 'OpenAI Chat Completions', path: '/v1/chat/completions' },
  anthropic: { label: 'Anthropic Messages', path: '/v1/messages' },
  gemini: { label: 'Gemini GenerateContent', path: '/v1beta/models/{model}:generateContent' },
  geminiStream: { label: 'Gemini StreamGenerateContent', path: '/v1beta/models/{model}:streamGenerateContent' },
  images: { label: 'OpenAI Images', path: '/v1/images/generations' },
  embeddings: { label: 'OpenAI Embeddings', path: '/v1/embeddings' },
  videos: { label: 'Videos API', path: '/v1/videos' },
  arkVideo: { label: '火山方舟 Seedance', path: '/api/v3/contents/generations/tasks' },
  miniMaxVideo: { label: 'MiniMax Video V2', path: '/v2/video_generation' },
  systemone: { label: 'System One', path: '/v1/systemone' },
} as const
type Endpoint = keyof typeof endpoints
const declaredNames: Readonly<Record<string, Endpoint>> = {
  openai: 'chat', 'openai-chat': 'chat', 'chat-completions': 'chat',
  'openai-response': 'responses', responses: 'responses', anthropic: 'anthropic', gemini: 'gemini',
  'openai-image': 'images', 'openai-images': 'images', 'openai-embedding': 'embeddings',
}
const clients: CcSwitchClientType[] = ['opencode', 'claude', 'codex', 'gemini']
const formatRoutes: Record<CcSwitchApiFormat, Endpoint[]> = {
  anthropic: ['anthropic'], openai_chat: ['chat'], openai_responses: ['responses'], gemini_native: ['gemini', 'geminiStream'],
}

export function modelGatewayProtocols({ group, model }: ModelOffer) {
  const platform = (group.platform === 'composite' ? model.platform : group.platform) as GroupPlatform
  if (!platform || platform === 'composite') return []
  const mode = model.pricing?.billing_mode
  const tags = [...(model.metadata?.tags_zh ?? []), ...(model.metadata?.tags_en ?? [])].join(' ')
  const embedding = /(?:向量|嵌入|embedding)/i.test(tags) || /^(?:openai\/)?text-embedding-/i.test(model.name)
  const video = mode === 'video'
  const image = mode === 'image' || /^(?:openai\/)?(?:gpt-image-|dall-e-)/i.test(model.name) || /^grok-imagine-image(?:-|$)/i.test(model.name)
  const declared = (model.metadata?.catalog_endpoints ?? []).flatMap(value => {
    const normalized = value.trim().toLowerCase()
    const name = declaredNames[normalized] ?? (Object.keys(endpoints) as Endpoint[]).find(key => endpoints[key].path.toLowerCase() === normalized)
    return name ? [name] : []
  })
  // 复用现有连接工具的分组协议选择，只补充模型类别专属的媒体与向量入口。
  const groupOptions = {
    platform,
    claude_code_only: !!group.claude_code_only,
    allow_claude_desktop: !!group.allow_claude_desktop,
    allow_messages_dispatch: !!group.allow_messages_dispatch,
    default_mapped_model: '',
  }
  let available: Endpoint[]
  if (platform === 'typesafe') available = ['systemone']
  else if (video && platform === 'openai' && model.name.toLowerCase().includes('seedance')) available = group.claude_code_only ? [] : ['videos', 'arkVideo']
  else if (video && platform === 'minimax') available = group.claude_code_only ? [] : ['videos', 'miniMaxVideo']
  else if (video) available = !group.claude_code_only && ['openai','grok','composite'].includes(platform) ? ['videos'] : []
  else if (image) {
    available = !group.claude_code_only && group.allow_image_generation !== false && (platform === 'openai' || platform === 'grok') ? ['images'] : []
    if (group.allow_image_generation && (platform === 'gemini' || platform === 'antigravity')) available = ['gemini']
  } else if (embedding) available = !group.claude_code_only && platform === 'openai' ? ['embeddings'] : []
  else available = [...new Set(clients.flatMap(client => getCcSwitchFormats(client, groupOptions).flatMap(format => formatRoutes[format])))]
  const explicit = available.filter(key => declared.includes(key))
  const matching = declared.length && !available.includes('arkVideo') && !(video && platform === 'minimax') ? explicit : available
  return matching.map(key => {
    const endpoint = endpoints[key]
    return platform === 'antigravity' && (key === 'gemini' || key === 'geminiStream' || key === 'anthropic')
      ? { ...endpoint, path: '/antigravity' + endpoint.path } : endpoint
  })
}
