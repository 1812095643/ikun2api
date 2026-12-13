import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import { clearChat, Conflict, findThreads, loadThread, openChatDB, recentThreads, saveAnswer, saveDraft, saveThreads, type ChatDatabase, type Preferences } from '@/utils/chat/database'
import { defaults, newDraft, type Message, type Thread, type Conversation } from '@/utils/chat/thread'

const initialPrefs = (): Preferences => ({ settings: defaults(), favorites: [], recent: [], collapsed: false })
export const clone = <T>(data: T): T => JSON.parse(JSON.stringify(data))

export function useChatHistory(scope: string, notice: Ref<string>) {
  const db = shallowRef<ChatDatabase>()
  const current = ref<Thread>()
  const prefs = ref(initialPrefs()), draft = ref(newDraft())
  const temporary = ref(false), memory = ref(false), conflict = ref(false)
  const history = ref<Conversation[]>([]), search = ref('')
  const hits = ref<{ info: Conversation; hit?: string }[]>([])
  const limit = ref(60)
  const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('chat.' + scope)
  let revision = 0, timer: ReturnType<typeof setTimeout>, dirty = false, disposed = false, loading = false
  let writes = Promise.resolve(), draftWrites = Promise.resolve(), sendingDraft = false
  const draftId = () => current.value?.info.id ?? 'new'
  const list = computed(() => search.value.trim() ? hits.value : history.value.map(info => ({ info, hit: '' })))

  function problem(err: unknown) {
    if (err instanceof Conflict) { notice.value = 'CONFLICT'; conflict.value = true }
    else { memory.value = true; notice.value = 'MEMORY' }
  }
  async function init() {
    try {
      const database = await openChatDB(scope)
      if (disposed) { database.close(); return }
      db.value = database
      prefs.value = await database.get('preferences','view') ?? initialPrefs()
      await Promise.all([refresh(), readDraft()])
    } catch (err) { problem(err) }
  }
  async function refresh() {
    if (!db.value || disposed) return
    try {
      const rows = await recentThreads(db.value, limit.value)
      if (!disposed) history.value = rows
    } catch (err) { problem(err) }
  }
  if (channel) channel.onmessage = ({ data }) => {
    if (!temporary.value && (data.id === '*' || data.id === draftId())) {
      if (current.value || dirty || sendingDraft || draft.value.text || draft.value.files.length) problem(new Conflict())
      else void readDraft().catch(problem)
    }
    void refresh()
  }
  watch(search, (term,_,cleanup) => {
    hits.value = []
    if (!db.value || !term.trim()) return
    const controller = new AbortController()
    const timeout = setTimeout(async () => {
      try {
        const result = await findThreads(db.value!, term.trim().toLowerCase(), controller.signal)
        if (!controller.signal.aborted && !disposed) hits.value = result
      } catch (err) { if (!controller.signal.aborted) problem(err) }
    }, 180)
    cleanup(() => { clearTimeout(timeout); controller.abort() })
  })
  async function readDraft() {
    const key = draftId()
    const saved = !temporary.value && db.value ? await db.value.get('drafts', key) : undefined
    if (disposed || key !== draftId()) return
    revision = saved?.revision ?? 0
    replaceDraft(saved ? { text: saved.text, files: saved.files, quote: saved.quote } : newDraft())
    dirty = false
  }
  function holdDraft() { sendingDraft = true }
  function resumeDraft() { sendingDraft = false }
  function replaceDraft(next: typeof draft.value) {
    loading = true
    draft.value = next
    loading = false
  }
  function flush() {
    clearTimeout(timer)
    const database = db.value
    if (sendingDraft || !dirty || !database || temporary.value || conflict.value || memory.value) return draftWrites
    const key = draftId(), data = clone(draft.value)
    dirty = false
    draftWrites = draftWrites.then(async () => {
      await saveDraft(database,key,data,revision)
      revision++
    }).catch(problem)
    return draftWrites
  }
  watch(draft, () => {
    if (loading || temporary.value || disposed) return
    dirty = true
    clearTimeout(timer)
    timer = setTimeout(flush, 300)
  }, { deep: true, flush: 'sync' })
  function persistPrefs() {
    if (db.value && !temporary.value && !memory.value) void db.value.put('preferences',clone(prefs.value),'view').catch(problem)
  }
  // 本标签内串行写入，跨标签使用 IndexedDB 事务中的版本检查。
  function checkpoint(row: Thread, answer: Message) {
    const database = db.value
    if (!database || temporary.value || memory.value || conflict.value) return writes
    writes = writes.then(async () => {
      if (!memory.value && !conflict.value && row.messages.some(m => m.id === answer.id)) {
        await saveAnswer(database, row.info, clone(answer))
      }
    }).catch(problem)
    return writes
  }
  function save(row = current.value) {
    const database = db.value
    if (!database || !row || memory.value || temporary.value || conflict.value) return writes
    writes = writes.then(async () => {
      if (memory.value || conflict.value) return
      const snapshot = clone(row)
      await saveThreads(database,[snapshot])
      row.info.revision = snapshot.info.revision
      channel?.postMessage({ id: row.info.id, revision: row.info.revision })
      await refresh()
    }).catch(problem)
    return writes
  }
  async function display(row?: Thread, temp = false, keepDraft = false) {
    const unsent = keepDraft ? clone(draft.value) : undefined
    await Promise.all([flush(),writes])
    if (disposed) return
    current.value = row
    temporary.value = temp
    conflict.value = false
    await readDraft()
    if (unsent) replaceDraft(unsent)
    search.value = ''
  }
  async function open(id: string) {
    await writes
    const row = db.value ? await loadThread(db.value,id) : undefined
    if (!row) { notice.value = 'MISSING'; return false }
    for (const m of row.messages) if (m.status === 'writing') m.status = 'interrupted'
    await display(row,false,conflict.value && draftId() === id)
    return true
  }
  async function action(info: Conversation, kind: 'pin'|'rename'|'remove', name?: string) {
    await writes
    const row = info.id === current.value?.info.id ? current.value : db.value && await loadThread(db.value, info.id)
    if (!row || !db.value) return
    if (kind === 'remove') {
      await flush()
      await saveThreads(db.value,[{info:clone(row.info),messages:[]}],true)
      channel?.postMessage({ id: info.id })
      if (current.value === row) await display()
      await refresh()
    } else {
      if (kind === 'pin') row.info.pinned = !row.info.pinned
      if (kind === 'rename' && name) row.info.title = name
      await save(row)
    }
    search.value = ''
  }
  async function accepted(first: boolean, consume: boolean) {
    // 新会话入库后，按原修订号清除已发送草稿，不覆盖其他页面的新内容。
    await draftWrites
    if (disposed || temporary.value || !consume) { resumeDraft(); return }
    if (first && db.value && !memory.value && !conflict.value) {
      try {
        await saveDraft(db.value,'new',newDraft(),revision)
        channel?.postMessage({ id:'new' })
        revision = 0
      } catch (err) { problem(err) }
    }
    resumeDraft()
    dirty = true
    await flush()
  }
  async function reset() {
    if (!db.value) return
    await Promise.all([flush(),writes]); await clearChat(db.value)
    channel?.postMessage({ id: '*' })
    prefs.value = initialPrefs(); memory.value = false
    await display(); await refresh()
  }
  function dispose() {
    if (disposed) return
    disposed = true
    const pending = [flush(),writes]
    const database = db.value
    void Promise.all(pending).finally(() => { database?.close(); channel?.close() })
    db.value = undefined; current.value = undefined; history.value = []; draft.value = newDraft(); hits.value = []; prefs.value = initialPrefs()
  }
  onBeforeUnmount(dispose)
  return { holdDraft, resumeDraft, pendingWrites: () => writes, db, history, current, draft, prefs, temporary, memory, conflict, list, limit, search, init, refresh, checkpoint, save, replaceDraft, flush, display, open, action, accepted, reset, persistPrefs, problem, dispose }
}
