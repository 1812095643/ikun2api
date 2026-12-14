import { createParser } from 'eventsource-parser'
import { apiClient, buildApiUrl } from './client'
import { USER_UI_REQUEST_HEADER } from './adminUIRequest'
import type { ModelPlazaGroup, PlazaModel } from './modelPlaza'

export type Funding = 'universal_subscription' | 'balance'
export interface ChatOffer {
  offer_id: string
  pricing_version: string
  group: ModelPlazaGroup
  model: PlazaModel
  funding_source: Funding
  rate: number
  sampling: boolean
  efforts?: string[]
}
export interface Catalog { enabled: boolean; offers: ChatOffer[]; max_bytes: number }
export interface ChatReceipt {
  status: 'pending' | 'settled'; actual_cost?: number; input_tokens?: number; output_tokens?: number
  cache_read_tokens?: number; cache_creation_tokens?: number; first_token_ms?: number; duration_ms?: number; created_at?: string
}
export interface ChatTurn { role: 'system' | 'user' | 'assistant'; text: string; images?: string[] }
export interface GenerationOptions { max_output?: number; effort?: string; temperature?: number; top_p?: number }
export interface ChatRequest extends Pick<ChatOffer, 'offer_id' | 'pricing_version' | 'funding_source'> {
  messages: ChatTurn[]; options: GenerationOptions; attempt_id: string
}
export async function chatCatalog(signal?: AbortSignal) {
  return (await apiClient.get<Catalog>('/workspace/chat/options', { signal })).data
}
export async function chatReceipt(id: string, signal?: AbortSignal) {
  return (await apiClient.get<ChatReceipt>(`/workspace/chat/receipt/${encodeURIComponent(id)}`, { signal })).data
}
export class ChatError extends Error {
  constructor(public code: string, public status = 0, public requestId?: string) { super(code) }
}

// 只识别回答开头的思考块。标签可能跨多个事件，正文中的标签示例按原文保留。
type ChatTextSink = (text: string) => void
function chatTextParts(onText: ChatTextSink, onThinking?: ChatTextSink) {
  let state: 'prefix' | 'thinking' | 'answer' = 'prefix'
  let rest = '', closing = ''
  const tags = ['<think>', '<thinking>']
  function append(text: string) {
    if (state === 'answer') { onText(text); return }
    rest += text
    while (rest) {
      if (state === 'prefix') {
        const start = rest.trimStart()
        const opening = tags.find(tag => start.startsWith(tag))
        if (!opening) {
          if (rest.length < 256 && tags.some(tag => tag.startsWith(start))) return
          state = 'answer'
          onText(rest)
          rest = ''
          return
        }
        closing = '</' + opening.slice(1)
        rest = start.slice(opening.length)
        state = 'thinking'
      } else {
        const end = rest.indexOf(closing)
        if (end < 0) {
          const tail = rest.lastIndexOf('<')
          const split = tail >= 0 && closing.startsWith(rest.slice(tail)) ? tail : rest.length
          if (split) onThinking?.(rest.slice(0,split))
          rest = rest.slice(split)
          return
        }
        if (end) onThinking?.(rest.slice(0,end))
        rest = rest.slice(end + closing.length)
        state = 'prefix'
      }
    }
  }
  function flush() {
    if (state === 'prefix' && rest.trim()) onText(rest)
  }
  return { append, flush }
}

export async function readChatStream(stream: ReadableStream<Uint8Array>, onText: ChatTextSink, onThinking?: ChatTextSink) {
  const parts = chatTextParts(onText, onThinking)
  let ended = false, limited = false, meta = false
  const parser = createParser({ onEvent({event, data}) {
    if (ended) throw new ChatError('INTERRUPTED')
    const value = JSON.parse(data)
    if (event === 'meta') meta = true
    else if (!meta || event === 'error') throw new ChatError('INTERRUPTED')
    else if (event === 'thinking' && typeof value.text === 'string') onThinking?.(value.text)
    else if (event === 'delta' && typeof value.text === 'string') parts.append(value.text)
    else if (event === 'done') { ended = true; limited = value.reason === 'length' }
  } })
  const reader = stream.getReader(), decoder = new TextDecoder()
  try {
    while (!ended) {
      const { value, done } = await reader.read()
      if (done) break
      parser.feed(decoder.decode(value, { stream: true }))
    }
    if (!ended) throw new ChatError('INTERRUPTED')
    return limited
  } finally {
    parts.flush()
    await reader.cancel().catch(() => {})
  }
}

// 仅显式操作能发送。流请求不经过自动重试拦截器，断线后只查询回执。
export async function sendChat(input: ChatRequest, token: string, signal: AbortSignal, accepted: (id: string) => void, onText: ChatTextSink, onThinking?: ChatTextSink) {
  const response = await fetch(buildApiUrl('/workspace/chat/stream'), {
    method: 'POST', mode: 'same-origin', cache: 'no-store', redirect: 'error', signal,
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json', Accept: 'text/event-stream', [USER_UI_REQUEST_HEADER]: '1' },
    body: JSON.stringify(input)
  })
  const id = response.headers.get('X-Chat-Request-ID')
  if (!response.ok) {
    const reason = await response.json().catch(() => ({}))
    throw new ChatError(String(reason.code || 'GATEWAY'), response.status, id && /^client:[0-9a-f-]{36}$/.test(id) ? id : undefined)
  }
  if (!id || !/^client:[0-9a-f-]{36}$/.test(id) || !response.body || !response.headers.get('Content-Type')?.startsWith('text/event-stream')) throw new ChatError('INTERRUPTED')
  accepted(id)
  return readChatStream(response.body, onText, onThinking)
}
