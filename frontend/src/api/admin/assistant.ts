import { createParser } from 'eventsource-parser'
import { apiClient, buildApiUrl } from '@/api/client'
import { ADMIN_UI_REQUEST_HEADER } from '@/api/adminUIRequest'

const base = '/admin/ai-assistant'
export const members = ['meijiaoyang', 'zhengxiatou'] as const
export type Member = typeof members[number]
export const names = { meijiaoyang: '煤胶羊', zhengxiatou: '蒸虾头' }
export interface AssistantStatus {
  ready: boolean
  enabled: boolean
  running: number
  slots: number
  max_slots?: number
  retention_days?: number
  builtin?: boolean
  waiting: number
  paused?: Record<string, boolean>
  states?: Record<string, string>
}
export interface AgentConfig {
	limits_version: number
  key_id: number
  group_id: number
  model: string
  name: string
  personality: string
  address: string
  avatar?: string
  permission?: 'chat' | 'read' | 'confirm' | 'full'
  context_tokens: number
  output_tokens: number
  max_steps: number
  timeout_seconds: number
  daily_tokens: number
  monthly_tokens: number
}
export interface AssistantModel { name: string; context_window?: number; max_output_tokens?: number }
export interface KeyChoice { id: number; name: string; group: string; group_id: number }
export interface Conversation { id: string; title: string; seq: number; updated_at_ms: number }
export interface Message { pos: number; task_id: string; agent?: Member; text: string; created_at_ms: number }
export interface Approval {
  automatic?: boolean
  id: string; tool: string; title: string; expires_at_ms: number; step_up: boolean
  preview: Record<string, unknown>
}
export interface Run {
  agent: Member; state: string; phase: string; updated_at_ms: number
  question?: string; question_options?: string[]; draft?: string; detail?: string; name?: string; avatar?: string; approval?: Approval
}
export function isVisual(run: Run) {
  return run.approval?.tool === 'admin_workspace_ticket_image' || run.approval?.tool === 'admin_workspace_ticket_avatar'
}
export interface Task {
  platform?: string; report?: { incident_id: string; revision: number; account_id?: number }
  id: string; conversation_id: string; created_at_ms: number; runs: Run[]
  history_seq?: number; steps?: TaskStep[]
}
export interface Snapshot { conversation: Conversation; messages: Message[]; tasks: Task[] }
export interface Receipt {
  created_at_ms?: number; automatic?: boolean; label?: string
  invocation_id: string; task_id: string; tool: string; agent: Member; duration_ms: number; ok: boolean
  result: unknown; parameters?: unknown; operation_id?: string; actor_id?: number; approval_platform?: string
}
export interface TaskStep {
  seq: number; task_id: string; agent: Member; created_at_ms: number
  kind: 'note' | 'tool' | 'approval' | 'question' | 'supplement' | 'handoff' | 'phase'
  text?: string; receipt?: Receipt
}
export interface ToolEntry { name: string; description: string; page: string; approval: string; risk: string; available: boolean }
export interface Area { page: string; label: string; route: string; manual_functions?: string[] }
interface SeatProfile { name: string; ready: boolean }
export interface TicketSeatSettings {
  enabled: boolean
  agent_id: Member
  auto_reply_enabled: boolean
  admin_identity_mode: 'team' | 'account'
  team_name: string
  revision: number
  runtime_ready: boolean
  profiles: Record<Member, SeatProfile>
  assigned: SeatProfile
  other_owner: boolean
}
export interface SupportKnowledge {
  id: string
  title: string
  keywords: string
  content: string
  status: 'draft' | 'published'
  auto_reply_allowed: boolean
  revision: number
  updated_at: string
}
export interface SupportDraft {
  id: string
  ticket_id: number
  source_message_id: number
  agent_id: Member
  agent_name?: string
  content?: string
  sources?: { id: string; title: string; version: number }[]
  status: 'queued' | 'working' | 'draft' | 'sending' | 'manual'
  reason?: string
}
export type StreamItem = { event: 'snapshot'; data: Snapshot } | { event: 'task'; data: Task } |
  { event: 'step'; data: TaskStep } |
  { event: 'conversation'; data: { title: string } } |
  { event: 'reply_delta'; data: { task_id: string; agent: Member; text: string } } |
  { event: 'message'; data: Message } | { event: 'tool'; data: Receipt }

async function get<T>(path: string, params?: Record<string, string | number>) {
  return (await apiClient.get<T>(base + path, { params })).data
}
const agentPath = (task: string, id: Member) => `/tasks/${task}/agents/${id}`
export const assistant = {
  status: () => get<AssistantStatus>('/status'),
  enabled: (enabled: boolean) => apiClient.put(base + '/enabled', { enabled }),
  limits: (slots: number, retention_days: number) => apiClient.put(base + '/limits', { slots, retention_days }),
  control: (id: Member | 'all' | 'reports', paused: boolean) => apiClient.put(base + '/controls/' + id, { paused }),
  list: () => get<Conversation[]>('/conversations'),
  create: async (title: string) => (await apiClient.post<Conversation>(base + '/conversations', { title })).data,
  rename: (id: string, title: string) => apiClient.patch(base + '/conversations/' + id, { title }),
  remove: (id: string) => apiClient.delete(base + '/conversations/' + id),
  snapshot: (id: string, task?: string) => get<Snapshot>('/conversations/' + id, task ? { task } : undefined),
  dispatch: (id: string, request_id: string, text: string, agents: Member[], allow_handoff: boolean) =>
    apiClient.post<Task>(base + '/conversations/' + id + '/tasks', { request_id, text, agents, allow_handoff }),
  stop: (task: string, id?: Member) => apiClient.post(base + (id ? agentPath(task, id) : '/tasks/' + task) + '/stop'),
  resume: (task: string, run: Run, text: string) => apiClient.post(base + agentPath(task, run.agent) + '/resume', { text, updated_at_ms: run.updated_at_ms }),
  decision: (task: string, run: Run, approve: boolean, evidence?: string) => apiClient.post(base + agentPath(task, run.agent) + '/decision', { approval_id: run.approval?.id, approve, evidence }),
  receipts: (task: string, offset: number) => get<Receipt[]>('/tasks/' + task + '/receipts', { offset }),
  steps: (task: string, before: number) => get<{ items: TaskStep[]; more: boolean }>('/tasks/' + task + '/steps', { before }),
  tools: (q: string, page: string) => get<{ tools: ToolEntry[]; coverage: Area[] }>('/tools', { q, page, limit: 512 }),
  config: (id: Member) => get<AgentConfig>('/settings/' + id),
  save: (id: Member, cfg: AgentConfig) => apiClient.put(base + '/settings/' + id, cfg),
  choices: (page: number) => get<{ items: KeyChoice[]; more: boolean }>('/model-keys', { page }),
  models: (keyId: number) => get<AssistantModel[]>('/models/' + keyId),
  memory: (id: string) => get<{ content: string }>('/memory/' + id),
  remember: (id: string, content: string) => apiClient.put(base + '/memory/' + id, { content }),
  avatar: async (id: string) => (await apiClient.get<Blob>(base + '/avatars/' + id, { responseType: 'blob' })).data,
  upload: async (file: Blob) => (await apiClient.post<{ id: string }>(base + '/avatars', file, { headers: { 'Content-Type': file.type } })).data.id,
  supportSettings: () => get<TicketSeatSettings>('/support/settings'),
  saveSupportSettings: ({ enabled, agent_id, admin_identity_mode, team_name, auto_reply_enabled, revision }: TicketSeatSettings) =>
    apiClient.put(base + '/support/settings', { enabled, agent_id, admin_identity_mode, team_name, auto_reply_enabled, revision }),
  supportKnowledge: (search = '') => get<{ items: SupportKnowledge[] }>('/support/knowledge', { search }),
  createSupportKnowledge: (data: Pick<SupportKnowledge, 'title' | 'keywords' | 'content'>) => apiClient.post(base + '/support/knowledge', data),
  updateSupportKnowledge: (id: string, data: Pick<SupportKnowledge, 'title' | 'keywords' | 'content' | 'revision'>) => apiClient.put(base + '/support/knowledge/' + id, data),
  publishSupportKnowledge: (id: string, revision: number, auto_reply_allowed: boolean) => apiClient.post(base + '/support/knowledge/' + id + '/publish', { revision, auto_reply_allowed }),
  retractSupportKnowledge: (id: string, revision: number) => apiClient.post(base + '/support/knowledge/' + id + '/retract', { revision }),
  deleteSupportKnowledge: (id: string, revision: number) => apiClient.delete(base + '/support/knowledge/' + id, { data: { revision } }),
  takeover: (id: number, human_takeover: boolean, support_revision: number) => apiClient.put(base + '/support/tickets/' + id + '/takeover', { human_takeover, support_revision }),
  supportDraft: async (id: number, source_message_id: number) => (await apiClient.get<SupportDraft>(base + `/support/tickets/${id}/drafts/current`, { params: { source_message_id } })).data,
  generateSupportDraft: async (id: number, source_message_id: number) => (await apiClient.post<SupportDraft>(base + `/support/tickets/${id}/drafts`, { source_message_id })).data,
  sendSupportDraft: (d: SupportDraft, content: string, as_admin: boolean) => apiClient.post(base + `/support/tickets/${d.ticket_id}/drafts/${d.id}/send`, { source_message_id: d.source_message_id, content, as_admin }),
  discardSupportDraft: (d: SupportDraft) => apiClient.post(base + `/support/tickets/${d.ticket_id}/drafts/${d.id}/discard`, { source_message_id: d.source_message_id })
}

export function applyEvent(room: Snapshot, seq: number, item: StreamItem) {
  if (seq <= room.conversation.seq) return
  if (seq !== room.conversation.seq + 1) throw new Error('事件需要重新同步')
  if (item.event === 'message') {
    if (!room.messages.some(m => m.pos === item.data.pos)) room.messages.push(item.data)
  } else if (item.event === 'task') {
    const index = room.tasks.findIndex(t => t.id === item.data.id)
    if (index < 0) room.tasks.push(item.data)
    else {
      const { history_seq, steps } = room.tasks[index]
      room.tasks[index] = { ...item.data, history_seq, steps }
    }
  } else if (item.event === 'step' || item.event === 'tool') {
    const task = room.tasks.find(t => t.id === item.data.task_id)
    if (!task) throw new Error('任务需要重新同步')
    const step: TaskStep = item.event === 'tool'
      ? { seq, task_id: task.id, agent: item.data.agent, kind: 'tool', created_at_ms: item.data.created_at_ms || task.created_at_ms, receipt: item.data }
      : { ...item.data, seq }
    task.steps ||= []
    task.steps.push(step)
    if (step.kind === 'note') {
      const run = task.runs.find(r => r.agent === step.agent)
      if (run) run.draft = ''
    }
  } else if (item.event === 'conversation') {
    room.conversation.title = item.data.title
  } else if (item.event === 'reply_delta') {
    const run = room.tasks.find(t => t.id === item.data.task_id)?.runs.find(r => r.agent === item.data.agent)
    if (!run) throw new Error('任务需要重新同步')
    run.draft = (run.draft || '') + item.data.text
  }
  room.conversation.seq = seq
}

export async function subscribe(room: string, after: number, signal: AbortSignal, onItem: (seq: number, item: StreamItem) => void, task?: string) {
  const url = new URL(buildApiUrl(base + '/conversations/' + room + '/events'), location.origin)
  if (task) url.searchParams.set('task', task)
  const token = localStorage.getItem('auth_token')
  if (url.origin !== location.origin || !token) throw new Error('请使用当前站点的管理员登录')
  const res = await fetch(url, { signal, credentials: 'same-origin', cache: 'no-store', redirect: 'error',
    headers: { Authorization: 'Bearer ' + token, 'Last-Event-ID': String(after), [ADMIN_UI_REQUEST_HEADER]: '1', Accept: 'text/event-stream' } })
  if (!res.ok || !res.body || !res.headers.get('content-type')?.includes('text/event-stream')) {
    if (res.status === 401) await assistant.status()
    throw new Error('暂时无法同步会话')
  }
  const parser = createParser({ onEvent({ event, data, id }) {
    if (!signal.aborted && event && id) onItem(Number(id), { event, data: JSON.parse(data) } as StreamItem)
  } })
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  try {
    while (!signal.aborted) {
      const { done, value } = await reader.read()
      if (done) return
      parser.feed(value)
    }
  } finally { await reader.cancel() }
}

export const imPlatforms: Record<string, string> = { feishu_app: '飞书私聊', feishu_group: '飞书管理群', dingtalk: '钉钉私聊', wecom_bot: '企业微信私聊' }
export interface IMChannel { id: string; name: string; platform: string; ready: boolean; cards: boolean; amounts: boolean; received: number; count: number }
export interface IMBinding {
  id: string
  platform: string
  options: {
    channel: string
    room: string
    mode: string
    agent: Member
    minutes: number
    amounts: boolean
    web: boolean
    group?: boolean
    group_amounts?: boolean
  }
  expires: number
  active: boolean
  group_linked: boolean
  delivery: string
  last_task: string
}
export interface IMBindings { channels: IMChannel[]; bindings: IMBinding[] }
export interface IMPair { id:string; challenge:string; deadline:number }
export const assistantIM = {
  list: () => get<IMBindings>('/im'),
  begin: (options: IMBinding['options']) => apiClient.post<IMPair>(base + '/im', options).then(r => r.data),
  confirm: (id:string,proof:string) => apiClient.post(base + '/im/' + id + '/confirm',{proof}),
  revoke: (id:string) => apiClient.delete(base + '/im/' + id),
}
