import { openDB, type DBSchema, type IDBPDatabase, type IDBPTransaction } from 'idb'
import type { Attachment, ChatSettings, Conversation, Draft, Message, Selection, Thread } from './thread'

export interface Preferences { selected?: Selection; favorites: string[]; recent: string[]; settings: ChatSettings; collapsed: boolean }
type SavedMessage = Omit<Message, 'files'> & { fileIds: string[]; position: number }
interface ChatDB extends DBSchema {
  conversations: { key: string; value: Conversation; indexes: { updatedAt: number } }
  messages: { key: string; value: SavedMessage; indexes: { conversationId: string; parent: string } }
  attachments: { key: string; value: Attachment & { refCount: number } }
  drafts: { key: string; value: Draft & { revision: number } }
  preferences: { key: string; value: Preferences }
}
const stores = ['conversations', 'messages', 'attachments', 'drafts', 'preferences'] as const
type WriteTransaction = IDBPTransaction<ChatDB, typeof stores, 'readwrite'>
export type ChatDatabase = IDBPDatabase<ChatDB>
export class Conflict extends Error {}
export function openChatDB(scope: string) {
  return openDB<ChatDB>('ikun.chat.' + scope, 1, {
    upgrade(db) {
      db.createObjectStore('conversations', { keyPath: 'id' }).createIndex('updatedAt', 'updatedAt')
      const messages = db.createObjectStore('messages', { keyPath: 'id' })
      messages.createIndex('conversationId', 'conversationId')
      messages.createIndex('parent', 'parent')
      db.createObjectStore('attachments', { keyPath: 'id' })
      db.createObjectStore('drafts')
      db.createObjectStore('preferences')
    }
  })
}
export async function recentThreads(db: ChatDatabase, limit: number) {
  const list: Conversation[] = []
  let cursor = await db.transaction('conversations').store.index('updatedAt').openCursor(null, 'prev')
  while (cursor && list.length < limit) { list.push(cursor.value); cursor = await cursor.continue() }
  return list.sort((a,b) => Number(b.pinned) - Number(a.pinned))
}
export async function loadThread(db: ChatDatabase, id: string): Promise<Thread | undefined> {
  const tx = db.transaction(['conversations','messages','attachments'])
  const info = await tx.objectStore('conversations').get(id)
  if (!info) return
  const rows = await tx.objectStore('messages').index('conversationId').getAll(id)
  const messages = await Promise.all(rows.sort((a,b) => a.position - b.position).map(async ({ fileIds, position: _pos, ...m }) => {
    const files: Attachment[] = []
    for (const fileId of fileIds) {
      const stored = await tx.objectStore('attachments').get(fileId)
      if (!stored) throw new Error('MISSING_FILE')
      const { refCount: _count, ...file } = stored
      files.push(file)
    }
    return { ...m, files }
  }))
  return { info, messages }
}
async function updateFiles(tx: WriteTransaction, old: SavedMessage[], messages: Message[]) {
  const delta = new Map<string, number>(), files = new Map<string, Attachment>()
  for (const m of old) for (const id of m.fileIds) delta.set(id, (delta.get(id) || 0) - 1)
  for (const m of messages) for (const f of m.files) {
    files.set(f.id, f)
    delta.set(f.id, (delta.get(f.id) || 0) + 1)
  }
  const table = tx.objectStore('attachments')
  for (const [id, count] of delta) {
    if (!count) continue
    const current = await table.get(id), refCount = (current?.refCount || 0) + count
    if (refCount <= 0) await table.delete(id)
    else await table.put({ ...(current ?? files.get(id)!), refCount })
  }
}
// 修订号校验和消息、附件的替换处于同一个写事务，旧标签不能覆盖新分支。
async function writeThread(tx: WriteTransaction, { info, messages }: Thread, remove = false) {
  const items = tx.objectStore('messages'), heads = tx.objectStore('conversations')
  const prior = await heads.get(info.id)
  if ((prior?.revision ?? 0) !== info.revision) throw new Conflict()
  const old = prior ? await items.index('conversationId').getAll(info.id) : []
  const remaining = new Set(messages.map(m => m.id))
  await updateFiles(tx, old, messages)
  for (const m of old) if (!remaining.has(m.id)) await items.delete(m.id)
  if (remove) {
    await heads.delete(info.id)
    await tx.objectStore('drafts').delete(info.id)
    return
  }
  await heads.put({ ...info, revision: info.revision + 1 })
  await Promise.all(messages.map(({ files, ...m }, position) => items.put({ ...m, fileIds: files.map(f => f.id), position })))
}
export async function saveThreads(db: ChatDatabase, rows: Thread[], remove = false) {
  const tx = db.transaction(stores, 'readwrite')
  try {
    for (const row of rows) await writeThread(tx, row, remove)
    await tx.done
    for (const row of rows) row.info.revision++
  } catch (error) {
    try { tx.abort() } catch { /* 事务可能已自动回滚 */ }
    await tx.done.catch(() => {})
    throw error
  }
}
// 流式更新和迟到的回执只改一条回答，不重复读写历史消息或附件。
export async function saveAnswer(db: ChatDatabase, info: Conversation, answer: Message) {
  const tx = db.transaction(['conversations','messages'], 'readwrite')
  const heads = tx.objectStore('conversations'), items = tx.objectStore('messages')
  const [head, row] = await Promise.all([heads.get(info.id), items.get(answer.id)])
  if (!head || head.revision !== info.revision || !row || row.conversationId !== info.id || row.role !== 'assistant') throw new Conflict()
  const next = info.revision + 1
  await Promise.all([
    heads.put({ ...head, revision: next }),
    items.put({ ...row, text: answer.text, thinking: answer.thinking, thinkingMs: answer.thinkingMs, status: answer.status, requestId: answer.requestId, receipt: answer.receipt })
  ])
  await tx.done
  info.revision = next
}
export async function saveDraft(db: ChatDatabase, id: string, draft: Draft, revision: number) {
  const tx = db.transaction(['drafts', 'conversations'], 'readwrite')
  const table = tx.objectStore('drafts')
  const old = await table.get(id)
  if ((old?.revision || 0) !== revision || (id !== 'new' && !await tx.objectStore('conversations').getKey(id))) throw new Conflict()
  await table.put({ ...draft, revision: revision + 1 }, id)
  await tx.done
}
export async function clearChat(db: ChatDatabase) {
  const tx = db.transaction(stores, 'readwrite')
  await Promise.all(stores.map(s => tx.objectStore(s).clear()))
  await tx.done
}
export async function findThreads(db: ChatDatabase, term: string, signal: AbortSignal) {
  const rows = await db.getAll('conversations'), result = new Map<string, string>()
  for (const item of rows) if (item.title.toLowerCase().includes(term)) result.set(item.id, '')
  let after: IDBKeyRange | undefined
  while (!signal.aborted) {
    const batch = await db.getAll('messages', after, 80)
    for (const m of batch) if (!result.has(m.conversationId) && m.text.toLowerCase().includes(term)) result.set(m.conversationId, m.id)
    if (batch.length < 80) break
    after = IDBKeyRange.lowerBound(batch[batch.length - 1].id, true)
  }
  return rows.filter(row => result.has(row.id)).sort((a,b) => b.updatedAt - a.updatedAt).map(info => ({ info, hit: result.get(info.id) }))
}
