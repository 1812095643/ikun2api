<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Alert, Button, Popconfirm, Spin, Textarea, Tag } from 'ant-design-vue'
import { CustomerServiceOutlined, RobotOutlined, SendOutlined } from '@ant-design/icons-vue'
import { assistant, type SupportDraft, type TicketSeatSettings } from '@/api/admin/assistant'
import { ticketError, type Ticket } from '@/api/workspace'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ ticket: Ticket; settings: TicketSeatSettings; busy: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const app = useAppStore()
const job = ref<SupportDraft | null>(null)
const text = ref('')
const acting = ref(false)
const reading = ref(false)
const error = ref('')
const source = computed(() => {
  const message = props.ticket.messages?.at(-1)
  return message?.author_role === 'user' && message.kind === 'message' ? message.id : 0
})
const ready = computed(() => props.settings.runtime_ready && props.settings.assigned.ready)
const working = computed(() => !error.value && job.value && ['queued', 'working', 'sending'].includes(job.value.status))
const pending = computed(() => props.busy || acting.value)
const candidate = computed(() => job.value?.status === 'draft' && job.value.ticket_id === props.ticket.id &&
  job.value.source_message_id === source.value ? job.value : null)
let generation = 0
let timer: ReturnType<typeof setTimeout> | undefined

function stop() {
  generation++
  clearTimeout(timer)
  reading.value = false
}
function clear() {
  stop()
  job.value = null
  text.value = ''
  error.value = ''
}
function update(next: SupportDraft | null) {
  if (next && (next.ticket_id !== props.ticket.id || next.source_message_id !== source.value)) return
  if (next?.status !== 'draft' || next.id !== candidate.value?.id) text.value = next?.content ?? ''
  job.value = next
}
async function fetchJob(generate = false) {
  if (!source.value || !ready.value || props.ticket.human_takeover) return
  stop()
  const token = generation
  reading.value = true
  error.value = ''
  try {
    const next = await (generate ? assistant.generateSupportDraft : assistant.supportDraft)(props.ticket.id, source.value)
    if (token !== generation) return
    const wasRunning = !!working.value
    update(next)
    if (working.value) timer = setTimeout(() => void fetchJob(), 1800)
    if (!next && wasRunning) emit('changed')
  } catch (e) {
    if (token === generation) error.value = ticketError(e, '暂时无法读取坐席进度，请刷新工单。')
  } finally {
    if (token === generation) reading.value = false
  }
}
watch([() => props.ticket.id, source, () => props.ticket.support_revision, () => props.settings.revision, ready], () => {
  clear()
  void fetchJob()
}, { immediate: true })
onBeforeUnmount(stop)

async function change(action: 'takeover' | 'discard' | 'send' | 'adopt') {
  if (pending.value) return
  const draft = candidate.value
  if (action !== 'takeover' && !draft) return
  stop()
  const token = generation
  acting.value = true
  error.value = ''
  try {
    if (action === 'takeover') {
      await assistant.takeover(props.ticket.id, !props.ticket.human_takeover, props.ticket.support_revision!)
    } else if (action === 'discard') {
      await assistant.discardSupportDraft(draft!)
    } else {
      await assistant.sendSupportDraft(draft!, text.value.trim(), action === 'adopt')
      app.showSuccess('已发送回复')
    }
    if (token === generation) {
      clear()
      emit('changed')
    }
  } catch (e) {
    if (token !== generation) return
    error.value = ticketError(e, '请刷新工单，核对最新消息后再操作。')
    if ((e as { status?: number }).status === 409) {
      emit('changed')
      void fetchJob()
    }
  } finally { acting.value = false }
}
</script>

<template>
  <section class="seat-bar" aria-label="工单坐席">
    <div class="row" role="status">
      <CustomerServiceOutlined v-if="ticket.human_takeover" />
      <RobotOutlined v-else />
      <strong>{{ ticket.human_takeover ? '人工接待中' : candidate?.agent_name || settings.assigned.name }}</strong>
      <span v-if="!ticket.human_takeover" class="hint">
        <template v-if="!ready">坐席暂不可用，请人工回复</template>
        <template v-else-if="working || reading">
          <Spin size="small" /> {{ job?.status === 'sending' ? '正在提交答复' : job?.status === 'working' ? '正在起草' : job?.status === 'queued' ? '等待处理' : '正在核对' }}
        </template>
        <template v-else-if="candidate">草稿待审核</template>
        <template v-else-if="job?.reason">{{ job.reason }}</template>
        <template v-else>{{ source ? '等待处理' : '等待用户回复' }}</template>
      </span>
      <div class="actions">
        <Button v-if="!ticket.human_takeover && ready && source && !candidate && !working && !reading"
          size="small" type="link" :disabled="pending" @click="fetchJob(true)">生成草稿</Button>
        <Button v-if="ticket.support_revision" size="small" :disabled="pending || (!!ticket.human_takeover && !ready)"
          @click="change('takeover')">{{ ticket.human_takeover ? '恢复坐席' : '人工接手' }}</Button>
      </div>
    </div>
    <Alert v-if="error" :message="error" type="warning" show-icon />
    <template v-if="candidate && !ticket.human_takeover && ready">
      <div class="row sources">
        <span>依据</span>
        <Tag v-for="item in candidate.sources" :key="item.id">{{ item.title }} · v{{ item.version }}</Tag>
      </div>
      <Textarea v-model:value="text" :disabled="pending" :maxlength="3000" :auto-size="{ minRows: 2, maxRows: 5 }"
        aria-label="AI 坐席回复草稿" />
      <div class="row">
        <Popconfirm title="丢弃这份草稿？" ok-text="丢弃" cancel-text="取消" @confirm="change('discard')">
          <Button type="text" :disabled="pending">丢弃</Button>
        </Popconfirm>
        <div class="actions">
          <Button :disabled="pending || !text.trim()" @click="change('adopt')">以人工身份发送</Button>
          <Button type="primary" :disabled="pending || !text.trim()" @click="change('send')">
            <template #icon><SendOutlined /></template>以坐席身份发送
          </Button>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.seat-bar { display: grid; min-width: 0; gap: 9px; margin-bottom: 10px; padding: 9px 12px; border-radius: var(--ikun-radius); background: var(--ikun-nav-hover); font-size: 13px; }
.row, .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
.actions { margin-inline-start: auto; justify-content: flex-end; }
.row strong { font-weight: 550; }
.row > .anticon { color: var(--ikun-accent); font-size: 16px; }
.sources, .hint { color: var(--ikun-muted); font-size: 12px; }
.sources :deep(.ant-tag) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; margin-inline: 0; }
.hint { display: inline-flex; gap: 6px; align-items: center; }
</style>
