<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { Button, Input, Switch, Checkbox, Drawer, Empty, Spin, Textarea, Tooltip, Popconfirm } from 'ant-design-vue'
import { ApiOutlined, ArrowUpOutlined, ArrowRightOutlined, BookOutlined, CheckOutlined, CloseOutlined, DeleteOutlined, DollarCircleOutlined, EditOutlined, FileSearchOutlined, HistoryOutlined, LineChartOutlined, NotificationOutlined, PauseCircleOutlined, PlayCircleOutlined, PlusOutlined, SettingOutlined, ToolOutlined, UsergroupAddOutlined } from '@ant-design/icons-vue'
import dayjs from 'dayjs'
import AppLayout from '@/components/layout/AppLayout.vue'
import { assistant, isVisual, members, type Member, type Run, type Task } from '@/api/admin/assistant'
import { useRoom } from '@/components/admin/assistant/useRoom'
import AgentFace from '@/components/admin/assistant/AgentFace.vue'
import TaskCard from '@/components/admin/assistant/TaskCard.vue'
import AssistantSettings from '@/components/admin/assistant/AssistantSettings.vue'
import AssistantIMPanel from '@/components/admin/assistant/AssistantIMPanel.vue'
import { useRoute } from 'vue-router'
import AssistantInspector from '@/components/admin/assistant/AssistantInspector.vue'
import { useStepUp } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'

const { current, room, status, configs, conversations, label, tasks, messages, select, renameConversation, deleteConversation, send, act, load, report, connecting,
  disconnected, problem, sending, acting, receiptsChanged } = useRoom()
type Panel = 'im' | 'history' | 'settings' | 'tools' | 'memory' | 'receipts'
const route = useRoute()
const panel = ref<Panel | undefined>(route.query.open === 'im' ? 'im' : undefined)
const step = useStepUp()
const agent = ref<Member>('meijiaoyang')
const selected = ref<Member[]>(['meijiaoyang'])
const inspect = ref<Task>()
const chat = ref<HTMLElement>()
const input = ref<{focus: () => void}>()
const text = ref('')
const editingRoom = ref('')
const editingTitle = ref('')
const handoff = ref(false)
const follow = ref(true)
const title = computed(() => ({ im: '外部接入', history: '历史会话', settings: '助理设置', tools: '业务工具', memory: '本地记忆', receipts: '执行详情' })[panel.value || 'settings'])
const paused = computed(() => status.value?.paused?.all)
const suggestions = [
  { icon: DollarCircleOutlined, title: '今日流水', text: '查一下今天的支付实收和订单量，各币种分开列出。' },
  { icon: LineChartOutlined, title: '用量与成本', text: '核对今天的请求数、Token、用户实际扣费和上游成本。' },
  { icon: NotificationOutlined, title: '拟一份公告', text: '帮我起草一份维护公告，先向我确认维护时间和影响范围。' },
  { icon: UsergroupAddOutlined, title: '调整下游倍率', text: '我想调整下游的专属倍率，请先确认用户、分组、折扣基准和百分比。' }
]
const memberState = (id: Member) => {
  if (!status.value?.ready) return '未连接'
  if (!status.value.enabled) return '未开启'
  if (paused.value || status.value.paused?.[id]) return '已暂停'
  if (!configs[id]?.key_id) return '待配置'
  const state = status.value.states?.[id] || ''
  return ({ running: '忙碌', ticket: '处理工单', report: '核对运维事件', waiting_input: '待确认', paused_auth: '待授权', queued: '排队中' } as Record<string, string>)[state] || '空闲'
}
function configure(id: Member) { agent.value = id; panel.value = 'settings' }
function selectIMRoom(id: string) { void select(id) }
function choose(id?: string) {
  if (sending.value) return
  panel.value = undefined
  text.value = ''
  handoff.value = false
  follow.value = true
  void select(id)
}
function editTitle(id: string, title: string) {
  editingRoom.value = id
  editingTitle.value = title
}
async function saveTitle(id: string) {
  try {
    await renameConversation(id, editingTitle.value)
    editingRoom.value = ''
  } catch (e) { report(e) }
}
async function removeRoom(id: string) {
  try {
    await deleteConversation(id)
    if (editingRoom.value === id) editingRoom.value = ''
  } catch (e) { report(e) }
}
function insert(prompt: string) { text.value = prompt; input.value?.focus() }
function toggle(id: Member) {
  selected.value = selected.value.includes(id) ? selected.value.filter(m => m !== id) : [...selected.value, id]
  if (!selected.value.length) selected.value = members.filter(m => m !== id)
  handoff.value = false
}
const mentions = computed(() => members.filter(id => text.value.includes('@' + label(id))))
const recipients = computed(() => mentions.value.length ? mentions.value : selected.value)
const permissionLabel = computed(() => {
  const modes = new Set(recipients.value.map(id => configs[id]?.permission || 'read'))
  if (modes.size > 1) return modes.has('full') ? '含完全访问' : '各自权限'
  return modes.has('full') ? '完全访问' : modes.has('confirm') ? '审批执行' : modes.has('chat') ? '仅对话' : '只读查询'
})
const missing = computed(() => recipients.value.find(id => !configs[id]?.key_id))
async function submit() {
  if (!text.value.trim() || sending.value || !status.value?.enabled) return
  if (missing.value) return configure(missing.value)
  follow.value = true
  if (await send(text.value.trim(), recipients.value, handoff.value && recipients.value.length === 1)) {
    text.value = ''
    handoff.value = false
    await nextTick()
    input.value?.focus()
  }
}
function enter(event: KeyboardEvent) {
  if (!event.shiftKey && !event.isComposing && event.keyCode !== 229) {
    event.preventDefault()
    void submit()
  }
}
const reading = ref(new Set<string>())
async function decide(t: Task, run: Run, approve: boolean, evidence?: string) {
  const id = run.approval?.id
  if (!id || reading.value.has(id)) return
  if (!isVisual(run) || !approve) {
    return act(id, () => step.run(() => assistant.decision(t.id, run, approve, evidence)))
  }
  // 识图可能持续数秒，不占用全局操作锁，仍可停止任务或操作另一位助理。
  reading.value.add(id)
  try { await assistant.decision(t.id, run, true) }
  catch (e) { report(e) }
  finally { reading.value.delete(id); void load() }
}
function onScroll() {
  const box = chat.value
  if (box) follow.value = box.scrollHeight - box.clientHeight - box.scrollTop < 90
}
function scrollEnd() {
  if (chat.value) chat.value.scrollTop = chat.value.scrollHeight
  follow.value = true
}
const linkedTask = computed(() => tasks.value.find(t => t.id === route.query.task)?.id)
watch([current, () => room.value?.conversation.seq, linkedTask], async ([, , target], [, , previous]) => {
  if (target && target !== previous) {
    await nextTick()
    const row = chat.value?.querySelector<HTMLElement>('[data-task-id="' + target + '"]')
    if (row && chat.value) {
      chat.value.scrollTop += row.getBoundingClientRect().top - chat.value.getBoundingClientRect().top - 16
      onScroll()
    }
  } else if (follow.value) { await nextTick(); scrollEnd() }
})
</script>

<template>
  <AppLayout>
    <div class="agent-room">
      <header class="agent-bar">
        <div class="members">
          <button v-for="id in members" :key="id" class="member" :title="'配置' + label(id)" @click="configure(id)">
            <AgentFace :id="id" :avatar="configs[id]?.avatar" :active="['忙碌', '处理工单'].includes(memberState(id))" />
            <span><b>{{ label(id) }}</b><small :class="{ up: ['空闲', '忙碌', '处理工单'].includes(memberState(id)) }">{{ memberState(id) }}</small></span>
          </button>
        </div>
        <div class="room-actions">
          <Tooltip title="新会话"><Button type="text" aria-label="新会话" @click="choose()"><PlusOutlined /><span class="action-text">新会话</span></Button></Tooltip>
          <Tooltip title="历史会话"><Button type="text" aria-label="历史会话" @click="panel='history'"><HistoryOutlined /></Button></Tooltip>
          <Tooltip title="本地记忆"><Button type="text" aria-label="本地记忆" @click="panel='memory'"><BookOutlined /></Button></Tooltip>
          <Tooltip title="业务工具"><Button type="text" aria-label="业务工具" @click="panel='tools'"><ToolOutlined /></Button></Tooltip>
          <Popconfirm v-if="status?.enabled" :title="paused ? '恢复两位助理接收任务？' : '暂停并停止全站未完成任务？已提交操作不会回退。'" ok-text="确认" cancel-text="取消" @confirm="act('all', () => assistant.control('all', !paused))">
            <Button type="text" :aria-label="paused ? '恢复' : '暂停'" :loading="acting==='all'"><PlayCircleOutlined v-if="paused" /><PauseCircleOutlined v-else /></Button>
          </Popconfirm>
          <Tooltip title="外部接入"><Button type="text" aria-label="外部接入" @click="panel='im'"><ApiOutlined /></Button></Tooltip>
          <Tooltip title="助理设置"><Button type="text" aria-label="助理设置" @click="configure(selected[0])"><SettingOutlined /></Button></Tooltip>
        </div>
      </header>
      <div v-if="problem || disconnected" role="status" class="network">{{ problem || '连接中断，正在按进度重新同步…' }}<Button v-if="problem" size="small" @click="load">重试</Button></div>
      <div ref="chat" class="chat-scroll" @scroll.passive="onScroll">
        <div v-if="connecting || (!status && !problem)" class="welcome"><Spin /></div>
        <div v-else-if="!tasks.length" class="welcome">
          <div class="portraits" aria-hidden="true">
            <AgentFace v-for="id in members" :key="id" :id="id" :avatar="configs[id]?.avatar" :size="74" />
          </div>
          <h2>{{ configs[selected[0]]?.address || '老板' }}，今天先忙什么？</h2>
          <p>选一位助理，或 @ 两位一起处理</p>
          <div class="quick-grid">
            <button v-for="s in suggestions" :key="s.title" @click="insert(s.text)">
              <component :is="s.icon" />{{ s.title }}<ArrowRightOutlined />
            </button>
          </div>
        </div>
        <div v-else class="conversation">
          <TaskCard v-for="task in tasks" :key="task.id" :data-task-id="task.id" :task="task" :messages="messages(task)" :busy="acting" :reading="reading" :enabled="!!status?.enabled"
            @inspect="inspect = task; panel = 'receipts'"
            @stop="id => act(task.id, () => assistant.stop(task.id, id))"
            @decide="(run, ok, evidence) => decide(task, run, ok, evidence)"
            @resume="(run, answer) => act(task.id, () => assistant.resume(task.id, run, answer))" />
        </div>
      </div>
      <footer class="composer-wrap">
        <Button v-if="!follow && tasks.length" class="jump" shape="round" size="small" @click="scrollEnd">回到最新</Button>
        <div v-if="status && !status.enabled" class="state-hint">
          <span>{{ status.ready ? '助理已关闭' : '助理服务暂不可用' }}</span>
          <RouterLink to="/admin/settings?tab=features&section=feature-switches#assistant-master">{{ status.ready ? '前往开启' : '查看配置' }} <ArrowRightOutlined /></RouterLink>
        </div>
        <div class="composer">
          <div class="targets">
            <button v-for="id in members" :key="id" :aria-pressed="recipients.includes(id)" :disabled="!!mentions.length" @click="toggle(id)">@{{ label(id) }}</button>
            <Checkbox v-if="recipients.length === 1" v-model:checked="handoff">允许交接</Checkbox>
          </div>
          <Textarea ref="input" v-model:value="text" :disabled="sending" :maxlength="2000" :bordered="false" :auto-size="{ minRows: 2, maxRows: 5 }" placeholder="输入任务，或 @ 指定助理…" @press-enter="enter" />
          <div class="send-line">
            <Button type="text" size="small" @click="configure(recipients[0])">
              <FileSearchOutlined />{{ permissionLabel }}
            </Button>
            <small>Enter 发送 · Shift + Enter 换行</small>
            <Button v-if="status?.enabled && missing" type="primary" shape="round" @click="configure(missing)">配置模型</Button>
            <Button v-else type="primary" class="send" aria-label="发送" shape="circle" :loading="sending" :disabled="!status?.enabled || paused || !text.trim() || connecting" @click="submit"><ArrowUpOutlined /></Button>
          </div>
        </div>
      </footer>
    </div>
    <Drawer :open="!!panel" :width="panel === 'history' ? 360 : panel === 'im' ? 620 : 500" :closable="false" :destroy-on-close="true" :title="title" @close="panel = undefined">
      <template #extra><Button type="text" aria-label="关闭" @click="panel = undefined"><CloseOutlined /></Button></template>
      <div v-if="panel === 'history'" class="room-history">
        <Button block @click="choose()"><PlusOutlined /> 新会话</Button>
        <Empty v-if="!conversations.length" description="还没有会话" />
        <div v-for="c in conversations" :key="c.id" class="room-history-item" :class="{ chosen: c.id === current }">
          <Input v-if="editingRoom === c.id" v-model:value="editingTitle" :maxlength="240" aria-label="会话名称"
            @press-enter="saveTitle(c.id)" @keydown.esc="editingRoom = ''" />
          <button v-else class="room-history-open" @click="choose(c.id)">
            <span>{{ c.title }}</span><time>{{ dayjs(c.updated_at_ms).format('MM-DD HH:mm') }}</time>
          </button>
          <div class="room-history-controls">
            <Button v-if="editingRoom === c.id" type="text" size="small" aria-label="保存会话名称" @click="saveTitle(c.id)"><CheckOutlined /></Button>
            <Button v-if="editingRoom === c.id" type="text" size="small" aria-label="取消重命名" @click="editingRoom = ''"><CloseOutlined /></Button>
            <template v-else>
              <Button type="text" size="small" :aria-label="'重命名 ' + c.title" @click="editTitle(c.id, c.title)"><EditOutlined /></Button>
              <Popconfirm title="立即删除此对话及其记录？此操作不可恢复。" ok-text="删除" cancel-text="保留" ok-type="danger" @confirm="removeRoom(c.id)">
                <Button type="text" danger size="small" :aria-label="'删除 ' + c.title"><DeleteOutlined /></Button>
              </Popconfirm>
            </template>
          </div>
        </div>
      </div>
      <template v-else-if="panel === 'settings'">
        <div class="mb-4 flex items-center justify-between gap-3 text-sm">
          <span>允许主动汇报 <RouterLink class="ml-1 text-xs" to="/admin/ops?tab=incidents&open_notifications=1">运维规则 ↗</RouterLink></span>
          <Switch aria-label="允许主动汇报" :checked="!!status?.enabled && !status.paused?.reports" :disabled="!status?.enabled || !!acting"
            @change="v => act('reports', () => assistant.control('reports', !v))" />
        </div>
        <div class="agent-choice">
          <button v-for="id in members" :key="id" :aria-pressed="id === agent" @click="agent = id">
            <AgentFace :id="id" :size="27" :avatar="configs[id]?.avatar" />{{ label(id) }}
          </button>
        </div>
        <AssistantSettings :key="agent" :id="agent" :config="configs[agent]" :status="status" @refresh="load" @saved="panel = undefined; load()" />
      </template>
      <AssistantIMPanel v-else-if="panel === 'im'" :room="current" @select="selectIMRoom" />
      <AssistantInspector v-else-if="panel" :panel="panel" :task="inspect" :room="current" :revision="receiptsChanged" :ready="!!status?.ready" />
    </Drawer>
    <TotpStepUpDialog :controller="step" drawer />
  </AppLayout>
</template>

<style scoped src="@/styles/assistant-room.css"></style>
