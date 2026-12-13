import type { ChatOffer, ChatReceipt, ChatTurn, Funding, GenerationOptions } from '@/api/chat'

export type Status = 'writing' | 'complete' | 'interrupted' | 'length'
export interface Selection {
  id: string; version: string; name: string; group: string; groupId?: number; rate?: number; platform: string; funding: Funding
}
export interface ChatSettings extends GenerationOptions { system: string; rounds: 'auto' | number }
export interface Attachment { id: string; name: string; kind: 'text' | 'image'; value: string }
export interface Draft { text: string; files: Attachment[]; quote: string }
export interface Message {
  id: string; conversationId: string; parent: string; role: 'user' | 'assistant'; text: string
  files: Attachment[]; status: Status; selection: Selection; createdAt: number
  thinking?: string; thinkingMs?: number
  requestId?: string; receipt?: ChatReceipt; continued?: boolean
}
export interface Conversation {
  id: string; title: string; leaf: string; pinned: boolean; updatedAt: number
  revision: number; selection: Selection; settings: ChatSettings; branches: Record<string, string>
}
export interface Thread { info: Conversation; messages: Message[] }
export const newId = () => crypto.randomUUID()
export const newDraft = (): Draft => ({ text: '', quote: '', files: [] })
export const defaults = (): ChatSettings => ({ system: '', rounds: 'auto' })
export function selectOffer(o: ChatOffer): Selection {
  return { id: o.offer_id, version: o.pricing_version, name: o.model.name, group: o.group.name, groupId: o.group.id, rate: o.rate, platform: o.model.platform, funding: o.funding_source }
}
export function newThread(title: string, selection: Selection, settings: ChatSettings): Thread {
  return { info: { id: newId(), title: Array.from(title.trim()).slice(0, 44).join(''), leaf: '', pinned: false, updatedAt: Date.now(), revision: 0, branches: {}, selection, settings: { ...settings } }, messages: [] }
}
export function pathTo(messages: Message[], leaf: string) {
  const index = new Map(messages.map(m => [m.id, m])), path: Message[] = []
  while (leaf) {
    const item = index.get(leaf)
    if (!item || path.length >= messages.length) throw new Error('Invalid branch')
    path.push(item)
    leaf = item.parent
  }
  return path.reverse()
}
export function activate(thread: Thread, id: string) {
  const { info, messages } = thread
  const children = new Map<string, Message[]>()
  for (const m of messages) {
    if (!children.has(m.parent)) children.set(m.parent, [])
    children.get(m.parent)!.push(m)
  }
  for (const item of pathTo(messages, id)) info.branches[item.parent] = item.id
  while (children.has(id)) {
    const options = children.get(id)!
    id = (options.find(o => o.id === info.branches[id]) ?? options[options.length - 1]).id
  }
  info.leaf = id
}
export function fork(thread: Thread, id: string) {
  const copy = newThread(thread.info.title, thread.info.selection, thread.info.settings)
  for (const m of pathTo(thread.messages, id)) {
    const row = { ...m, conversationId: copy.info.id, parent: copy.info.leaf, id: newId() }
    copy.messages.push(row)
    copy.info.branches[row.parent] = row.id
    copy.info.leaf = row.id
  }
  return copy
}
export function removeBranch(thread: Thread, row: Message) {
  const removed = new Set([row.id])
  for (const m of thread.messages) if (removed.has(m.parent)) removed.add(m.id)
  for (const id of removed) delete thread.info.branches[id]
  delete thread.info.branches[row.parent]
  thread.messages = thread.messages.filter(m => !removed.has(m.id))
  activate(thread, row.parent)
}
export function draftText(d: Draft) {
  return [d.quote && '> ' + d.quote.split('\n').join('\n> '), d.text.trim()].filter(Boolean).join('\n\n')
}
function textOf(item: Message) {
  return [item.text, ...item.files.filter(f => f.kind === 'text').map(f => f.value)].filter(Boolean).join('\n\n')
}
// 按 UTF-8 字节估计文本预算，成对保留最近问答。历史图片仅在显式重新选择时携带。
export function contextFor(history: Message[], question: Message, settings: ChatSettings, offer: ChatOffer, maxBytes: number) {
  const meta = offer.model.metadata, encoder = new TextEncoder()
  const bytes = (s: string) => encoder.encode(s).length
  const limit = meta?.context_window || meta?.catalog_context || 0
  const system: ChatTurn[] = settings.system.trim() ? [{ role: 'system', text: settings.system.trim() }] : []
  const latest: ChatTurn = { role: 'user', text: textOf(question) }
  const images = question.files.filter(f => f.kind === 'image').map(f => f.value)
  if (images.length) latest.images = images
  let budget = Math.min(limit - (settings.max_output ?? 0) - images.length * 1024 - 32 - bytes(settings.system + latest.text),
    maxBytes - 1024 - bytes(JSON.stringify([...system, latest])))
  if (budget < 0) throw new Error('TOO_LARGE')
  const pairs: ChatTurn[][] = []
  const wanted = settings.rounds === 'auto' ? Infinity : settings.rounds
  for (let i = history.length - 1; i > 0 && pairs.length < wanted; i -= 2) {
    const a = history[i], q = history[i - 1]
    if (q.role !== 'user' || a.role !== 'assistant' || !a.text || (a.status !== 'complete' && !history[i + 1]?.continued && !(question.continued && i === history.length - 1))) continue
    const text = textOf(q) || (q.files.length ? '[图片]' : '')
    if (!text) continue
    const pair: ChatTurn[] = [{ role: 'user', text }, { role: 'assistant', text: a.text }]
    budget -= bytes(JSON.stringify(pair)) + 16
    if (budget < 0) break
    pairs.push(pair)
  }
  return { messages: [...system, ...pairs.reverse().flat(), latest], rounds: pairs.length }
}
