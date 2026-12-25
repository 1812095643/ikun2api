import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores'
import { assistant, applyEvent, members, names, subscribe, type AgentConfig, type AssistantStatus, type Conversation, type Member, type Snapshot, type Task } from '@/api/admin/assistant'
import { isStepUpCancelled } from '@/composables/useStepUp'

export function useRoom() {
  const app = useAppStore()
  const route = useRoute()
  const router = useRouter()
  const room = ref<Snapshot>()
  const status = ref<AssistantStatus>()
  const conversations = ref<Conversation[]>([])
  const configs = reactive<Partial<Record<Member, AgentConfig>>>({})
  const connecting = ref(false)
  const disconnected = ref(false)
  const problem = ref('')
  const sending = ref(false)
  const acting = ref('')
  const receiptsChanged = ref(0)
  const current = computed(() => typeof route.query.room === 'string' && /^[a-f0-9-]{36}$/.test(route.query.room) ? route.query.room : '')
  const target = computed(() => typeof route.query.task === 'string' && /^[a-f0-9-]{36}$/.test(route.query.task) ? route.query.task : '')
  const label = (id: Member) => configs[id]?.name || names[id]
  const tasks = computed(() => [...(room.value?.tasks || [])].sort((a, b) => a.created_at_ms - b.created_at_ms))
  const messages = (t: Task) => room.value?.messages.filter(m => m.task_id === t.id) || []
  let disposed = false
  let timer: ReturnType<typeof setInterval>
  let retry: ReturnType<typeof setTimeout>
  let stream: AbortController | undefined
  let pending: { id: string; signature: string } | undefined
  let generation = 0

  function report(e: unknown) {
    if (!isStepUpCancelled(e)) app.showError((e as Error)?.message || '暂时无法连接，请稍后重试')
  }
  async function load() {
    const run = ++generation
    try {
      const next = await assistant.status()
      if (disposed || generation !== run) return
      status.value = next
      problem.value = ''
      if (!next.ready) return
      const [list, a, b] = await Promise.all([assistant.list(), ...members.map(assistant.config)] as const)
      if (disposed || generation !== run) return
      conversations.value = list || []
      configs.meijiaoyang = a
      configs.zhengxiatou = b
    } catch (e) {
      if (!disposed && generation === run) problem.value = (e as Error).message || '暂时无法连接服务'
    }
  }

  function select(id?: string) {
    return router.replace({ name: 'AdminAssistant', query: id ? { room: id } : {} })
  }

  async function renameConversation(id: string, title: string) {
    if (!title.trim()) throw new Error('会话名称不能为空')
    await assistant.rename(id, title.trim())
    conversations.value = conversations.value.map(item => item.id === id ? { ...item, title: title.trim() } : item)
    if (room.value?.conversation.id === id) room.value.conversation.title = title.trim()
  }

  async function deleteConversation(id: string) {
    await assistant.remove(id)
    conversations.value = conversations.value.filter(item => item.id !== id)
    if (current.value === id) {
      room.value = undefined
      await select()
    }
  }

  async function sync(id: string, ctrl: AbortController, delay = 1000) {
    if (disposed || ctrl.signal.aborted) return
    try {
      if (room.value?.conversation.id !== id || disconnected.value && delay >= 8000 ||
        (target.value && !room.value.tasks.some(t => t.id === target.value))) {
        const data = await assistant.snapshot(id, target.value)
        if (ctrl.signal.aborted) return
        room.value = { ...data, messages: data.messages || [], tasks: data.tasks || [] }
        receiptsChanged.value++
      }
      connecting.value = false
      if (!status.value?.enabled) return
      disconnected.value = false
      await subscribe(id, room.value.conversation.seq, ctrl.signal, (seq, event) => {
        if (ctrl.signal.aborted || !room.value) return
        delay = 1000
        if (event.event === 'snapshot') {
          room.value = { ...event.data, messages: event.data.messages || [], tasks: event.data.tasks || [] }
          receiptsChanged.value++
        } else {
          applyEvent(room.value, seq, event)
          if (event.event === 'tool') receiptsChanged.value++
        }
      }, target.value)
    } catch (e) {
      if (ctrl.signal.aborted) return
      if ([401, 403, 404].includes((e as {status?: number}).status || 0)) {
        report(e)
        connecting.value = false
        room.value = undefined
        await select()
        return
      }
    }
    if (ctrl.signal.aborted || disposed) return
    disconnected.value = true
    connecting.value = false
    retry = setTimeout(() => sync(id, ctrl, Math.min(12000, delay * 2)), delay)
  }
  function reconnect() {
    stream?.abort()
    clearTimeout(retry)
    const id = current.value
    if (room.value?.conversation.id !== id) room.value = undefined
    disconnected.value = false
    connecting.value = false
    if (!id || !status.value?.ready) return
    stream = new AbortController()
    connecting.value = !room.value
    void sync(id, stream)
  }
  watch([current, target, () => status.value?.enabled, () => status.value?.ready], reconnect)
  async function send(text: string, agents: Member[], handoff: boolean) {
    if (sending.value || !status.value?.enabled || !text.trim() || !agents.length) return false
    sending.value = true
    try {
      let id = current.value
      if (!id) {
        const created = await assistant.create(Array.from(text.trim()).slice(0, 40).join(''))
        conversations.value.unshift(created)
        id = created.id
        if (disposed) return false
        await select(id)
      }
      const signature = JSON.stringify([id, text, agents, handoff])
      if (pending?.signature !== signature) pending = { signature, id: crypto.randomUUID() }
      await assistant.dispatch(id, pending.id, text, agents, handoff)
      pending = undefined
      void load()
      return true
    } catch (e) {
      report(e)
      return false
    } finally { sending.value = false }
  }
  async function act(key: string, action: () => Promise<unknown>) {
    if (acting.value) return
    acting.value = key
    try { await action() } catch (e) { report(e) }
    finally { acting.value = ''; void load() }
  }
  onMounted(() => {
    void load()
    timer = setInterval(() => { if (!document.hidden) void load() }, 12000)
  })
  onUnmounted(() => {
    disposed = true
    clearTimeout(retry)
    clearInterval(timer)
    stream?.abort()
  })
  return { current, room, status, configs, conversations, label, tasks, messages, select, renameConversation, deleteConversation, send, act, load, report,
    connecting, disconnected, problem, sending, acting, receiptsChanged }
}
