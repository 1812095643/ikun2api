import { saveAs } from 'file-saver'
import { loadThread, type ChatDatabase } from './database'
import { newId, newThread, pathTo, type ChatSettings, type Message, type Selection, type Thread } from './thread'

const limit = 64 * 1024 ** 2
const invalid = () => { throw new Error('IMPORT') }
const string = (s: unknown, max = 1024) => typeof s === 'string' && s.length <= max ? s : invalid()
const validId = (id: string) => /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(id) ? id : invalid()
function selection(value: Selection): Selection {
  if (!['balance','universal_subscription'].includes(value.funding)) invalid()
  return { name: string(value.name), group: string(value.group),
    groupId: Number.isSafeInteger(value.groupId) ? value.groupId : undefined,
    rate: typeof value.rate === 'number' && Number.isFinite(value.rate) && value.rate >= 0 ? value.rate : undefined,
    platform: string(value.platform), funding: value.funding, id: string(value.id), version: string(value.version) }
}
function settings(value: ChatSettings): ChatSettings {
  if (value.rounds !== 'auto' && (!Number.isSafeInteger(value.rounds) || value.rounds < 0)) invalid()
  const result: ChatSettings = { rounds: value.rounds, system: string(value.system, 100_000) }
  if (value.effort) result.effort = string(value.effort, 30)
  for (const key of ['max_output','temperature','top_p'] as const) {
    if (value[key] != null) result[key] = Number.isFinite(value[key]) && value[key]! >= 0 ? value[key] : invalid()
  }
  return result
}
export async function exportAll(db: ChatDatabase, local?: Thread) {
  const items: Thread[] = []
  if (local) items.push(local)
  for (const id of await db.getAllKeys('conversations')) {
    if (local?.info.id === id) continue
    const row = await loadThread(db, id)
    if (row) items.push(row)
  }
  saveBackup(items)
}
export function saveBackup(items: Thread[]) {
  const blob = new Blob([JSON.stringify({ version: 1, items })], { type: 'application/json' })
  if (blob.size > limit) throw new Error('FILE_SIZE')
  saveAs(blob, 'chat-backup.json')
}
export function exportBranch(thread: Thread) {
  const lines = pathTo(thread.messages, thread.info.leaf).map(m => [
    `## ${m.role === 'assistant' ? m.selection.name : 'You'}`, m.text,
    ...m.files.map(f => f.kind === 'text' ? f.value : `![image](${f.value})`)
  ].join('\n\n'))
  saveAs(new Blob([`# ${thread.info.title}\n\n${lines.join('\n\n')}`], { type: 'text/markdown' }), 'chat.md')
}
// 导入重建所有本机编号，账单回执不从备份恢复，避免把外部数据当作已核实的消费。
export async function importBackup(file: File): Promise<Thread[]> {
  if (file.size > limit) invalid()
  const payload = JSON.parse(await file.text())
  if (payload?.version !== 1 || !Array.isArray(payload.items) || !payload.items.length || payload.items.length > 10000) invalid()
  const rows: Thread[] = []
  for (const { info, messages } of payload.items as Thread[]) {
    if (!Array.isArray(messages) || !messages.length || messages.length > 50000) invalid()
    const thread = newThread(string(info.title), selection(info.selection), settings(info.settings))
    const ids = new Map<string, Message>()
    thread.info.pinned = info.pinned === true
    for (const m of messages) {
      const parent = ids.get(m.parent)
      if (m.conversationId !== info.id || ids.has(validId(m.id)) || (m.parent !== '' && !parent) || m.role !== (parent?.role === 'user' ? 'assistant' : 'user') || !Number.isFinite(m.createdAt)) invalid()
      if (!Array.isArray(m.files) || m.files.length > 5 || (m.role === 'assistant' && m.files.length)) invalid()
      const files = m.files.map(f => {
        const name = string(f.name)
        if (/[/\\\0]/.test(name) || name === '.' || name === '..') invalid()
        if (f.kind === 'image') {
          if (!/^data:image\/(png|jpeg|webp);base64,[a-zA-Z0-9+/]+=*$/.test(string(f.value, 14_000_000))) invalid()
          const blob = imageBytes(f.value)
          if (blob.size > 10 * 1024 ** 2) invalid()
        } else if (f.kind !== 'text') invalid()
        else string(f.value, 300_000)
        return { id: newId(), name, kind: f.kind, value: f.value }
      })
      const row: Message = { id: newId(), parent: parent?.id ?? '', conversationId: thread.info.id, role: m.role, text: string(m.text, limit), files, createdAt: m.createdAt, selection: selection(m.selection), continued: m.continued === true, status: m.status === 'complete' ? 'complete' : 'interrupted' }
      if (m.role === 'assistant' && m.thinking) {
        row.thinking = string(m.thinking, limit)
        if (typeof m.thinkingMs === 'number' && Number.isFinite(m.thinkingMs) && m.thinkingMs >= 0) row.thinkingMs = m.thinkingMs
      }
      ids.set(m.id, row)
      thread.messages.push(row)
    }
    for (const [parent, child] of Object.entries(info.branches)) {
      const row = ids.get(child)
      if (!row || (parent && !ids.has(parent)) || row.parent !== (ids.get(parent)?.id ?? '')) invalid()
      thread.info.branches[row!.parent] = row!.id
    }
    thread.info.leaf = ids.get(info.leaf)?.id ?? invalid()
    rows.push(thread)
  }
  return rows
}
function imageBytes(data: string) {
  const raw = atob(data.split(',')[1])
  if (!raw.startsWith('\x89PNG') && !raw.startsWith('\xff\xd8\xff') && !(raw.startsWith('RIFF') && raw.slice(8,12) === 'WEBP')) invalid()
  return { size: raw.length }
}
