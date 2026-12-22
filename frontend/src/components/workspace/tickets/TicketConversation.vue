<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowLeftOutlined, CheckOutlined, DeleteOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import TicketSeatBar from './TicketSeatBar.vue'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import { formatTime, type Ticket, type TicketDraft, type TicketImage, type TicketMessage, type TicketStatus } from '@/api/workspace'
import type { TicketSeatSettings } from '@/api/admin/assistant'
import TicketComposer from './TicketComposer.vue'
import TicketAttachment from './TicketAttachment.vue'
import TicketMessageAvatar from './TicketMessageAvatar.vue'

const props = defineProps<{
  ticket: Ticket
  admin: boolean
  busy: boolean
  viewerId?: number
  submit: (draft: TicketDraft) => Promise<boolean>
  seat?: TicketSeatSettings | null
}>()
const emit = defineEmits<{
  status: [status: TicketStatus]
  back: []
  removeImage: [image: TicketImage]
  remove: []
  seatChanged: []
}>()
const messages = ref<HTMLElement | null>(null)
const labels: Record<TicketStatus, string> = {
  open: '待处理', in_progress: '处理中', waiting_user: '待回复', resolved: '已解决', closed: '已关闭'
}
const statusOptions = Object.entries(labels).map(([value, label]) => ({ value, label }))
const colors: Record<TicketStatus, string> = {
  open: 'processing', in_progress: 'processing', waiting_user: 'warning', resolved: 'success', closed: 'default'
}
const showQueue = computed(() => !props.admin && props.ticket.queue_position > 0 &&
  !(props.ticket.origin === 'admin' && props.ticket.status === 'waiting_user'))
const replyLabels = { reviewed: '人工确认', auto: '自动答复', adopted: '采用草稿' }

function isOwnMessage(message: TicketMessage) {
  return message.kind !== 'event' && props.viewerId != null && message.author_id === props.viewerId
}

function authorName(message: TicketMessage) {
  if (isOwnMessage(message)) return '我'
  if (message.author_role === 'admin') return message.author_display_name || '支持团队'
  if (message.author_role === 'ai_agent') return message.author_display_name || message.author_name || 'AI 坐席'
  return message.author_name || '用户'
}

watch(
  [() => props.ticket.id, () => props.ticket.messages?.length || 0, () => props.ticket.messages?.at(-1)?.id],
  async (value, previous) => {
    const element = messages.value
    const nearBottom = !element || element.scrollHeight - element.scrollTop - element.clientHeight < 100
    const changed = !previous || value[0] !== previous[0]
    await nextTick()
    if (messages.value && (changed || nearBottom)) messages.value.scrollTop = messages.value.scrollHeight
  },
  { immediate: true }
)
</script>

<template>
  <section class="ikun-ticket-conversation" :aria-label="ticket.subject">
    <header class="ikun-ticket-conversation-header">
      <div class="ikun-ticket-conversation-title">
        <AntButton class="ikun-ticket-back" aria-label="返回工单列表" @click="emit('back')">
          <template #icon><ArrowLeftOutlined /></template>
        </AntButton>
        <div class="ikun-ticket-conversation-heading">
          <h2 :title="'#' + ticket.id + ' ' + ticket.subject">
            <span class="ikun-ticket-conversation-id">#{{ ticket.id }}</span> {{ ticket.subject }}
            <span v-if="ticket.origin === 'admin'" class="ikun-ticket-conversation-origin">· 管理员通知</span>
          </h2>
          <span v-if="admin && ticket.user_email" class="ikun-ticket-conversation-meta" :title="ticket.user_email">{{ ticket.user_email }}</span>
        </div>
      </div>
      <div class="ikun-ticket-conversation-actions">
        <AntSelect v-if="admin" class="ikun-ticket-status-select" :value="ticket.status" :options="statusOptions"
          :disabled="busy" aria-label="工单状态" @change="emit('status', $event as TicketStatus)" />
        <template v-else>
          <AntTag :color="colors[ticket.status]">{{ labels[ticket.status] }}</AntTag>
          <AntButton :disabled="busy" @click="emit('status', ticket.status === 'closed' ? 'open' : 'closed')">
            {{ ticket.status === 'closed' ? '重新打开' : '关闭工单' }}
          </AntButton>
        </template>
        <AntButton v-if="admin && !['resolved', 'closed'].includes(ticket.status)" :disabled="busy" @click="emit('status', 'resolved')">
          <template #icon><CheckOutlined /></template>标记解决
        </AntButton>
        <AntButton v-if="admin" danger :disabled="busy" aria-label="删除工单" @click="emit('remove')">
          <template #icon><DeleteOutlined /></template>
        </AntButton>
      </div>
    </header>

    <p v-if="showQueue" class="ikun-ticket-queue-hint" role="status">
      处理队列第 {{ ticket.queue_position }} 位
    </p>

    <div ref="messages" class="ikun-ticket-messages conversation-messages" aria-live="polite" aria-relevant="additions">
      <div v-if="!ticket.messages?.length" class="ikun-ticket-empty-message">还没有对话内容</div>
      <article v-for="message in ticket.messages" :key="message.id"
        class="ikun-ticket-message" :class="{ 'is-event': message.kind === 'event', 'is-own': isOwnMessage(message) }">
        <div v-if="message.kind === 'event'" class="ikun-ticket-message-event">
          <span>{{ message.content }}</span><time :datetime="message.created_at">{{ formatTime(message.created_at) }}</time>
        </div>
        <template v-else>
          <TicketMessageAvatar :ticket-id="ticket.id" :message="message" :admin="admin" />
          <div class="ikun-ticket-message-copy">
            <header class="ikun-ticket-message-header">
              <strong>{{ authorName(message) }}</strong>
              <AntTag v-if="message.author_role === 'ai_agent'" color="processing">AI 坐席</AntTag>
              <AntTag v-else-if="message.author_role === 'admin'">客服</AntTag>
              <span v-if="admin && message.reply_mode">{{ replyLabels[message.reply_mode] }}{{ message.reviewed_by ? ' · #' + message.reviewed_by : '' }}</span>
              <time :datetime="message.created_at">{{ formatTime(message.created_at) }}</time>
            </header>
            <div class="ikun-ticket-message-body">
              <p v-if="message.content">{{ message.content }}</p>
              <div v-if="message.images.length" class="ikun-ticket-images">
                <TicketAttachment v-for="image in message.images" :key="image.id" :image="image"
                  :ticket-id="ticket.id" :admin="admin" @remove="emit('removeImage', $event)" />
              </div>
            </div>
          </div>
        </template>
      </article>
    </div>

    <footer class="ikun-ticket-reply">
      <TicketSeatBar v-if="admin && seat?.enabled && !['closed', 'resolved'].includes(ticket.status)"
        :ticket="ticket" :settings="seat" :busy="busy" @changed="emit('seatChanged')" />
      <AntAlert v-if="ticket.status === 'closed' && !admin" type="info" show-icon
        message="这张工单已关闭，点击「重新打开」后即可继续回复。" />
      <TicketComposer v-else :key="ticket.id" :busy="busy" :submit="submit" compact />
    </footer>
  </section>
</template>

<style scoped>
.ikun-ticket-conversation { display: flex; height: 100%; min-width: 0; min-height: 0; flex-direction: column; background: var(--ikun-panel); }
.ikun-ticket-conversation-header { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 12px; padding: 9px 16px; border-block-end: 1px solid var(--ikun-line); }
.ikun-ticket-conversation-title { display: flex; min-width: 0; flex: 1; align-items: center; gap: 10px; }
.ikun-ticket-back { display: none; flex: none; }
.ikun-ticket-conversation-heading { display: flex; min-width: 0; align-items: baseline; gap: 10px; }
.ikun-ticket-conversation-meta { max-width: 44%; overflow: hidden; color: var(--ikun-muted); font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.ikun-ticket-conversation-heading h2 { min-width: 0; overflow: hidden; margin: 0; font-size: 14px; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.ikun-ticket-conversation-id { font-variant-numeric: tabular-nums; }
.ikun-ticket-conversation-origin { color: var(--ikun-accent); font-size: 11px; font-weight: 400; }
.ikun-ticket-conversation-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.ikun-ticket-status-select { width: 116px; }
.ikun-ticket-queue-hint { align-self: center; margin: 8px 0 0; padding: 3px 10px; border-radius: 12px; background: var(--ikun-nav-hover); color: var(--ikun-muted); font-size: 11px; }
.ikun-ticket-messages { flex: 1; min-height: 80px; overflow: auto; padding: 14px clamp(14px, 2vw, 26px); scrollbar-gutter: stable both-edges; overscroll-behavior: contain; }
.ikun-ticket-empty-message { display: grid; min-height: 100%; place-items: center; color: var(--ikun-muted); font-size: 13px; }
.ikun-ticket-message { display: flex; align-items: flex-start; gap: 8px; }
.ikun-ticket-message + .ikun-ticket-message { margin-block-start: 16px; }
.ikun-ticket-message.is-own { flex-direction: row-reverse; }
.ikun-ticket-message.is-event { justify-content: center; }
.ikun-ticket-message-event { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 6px 10px; padding: 4px 10px; border-radius: 12px; background: var(--ikun-nav-hover); color: var(--ikun-muted); font-size: 11px; }
.ikun-ticket-message-copy { display: flex; flex-direction: column; align-items: flex-start; max-width: min(calc(100% - 38px), 78%, 720px); min-width: 0; }
.is-own .ikun-ticket-message-copy { align-items: flex-end; }
.ikun-ticket-message-header { display: flex; align-items: baseline; flex-wrap: wrap; gap: 3px 8px; margin-block-end: 4px; font-size: 12px; }
.is-own .ikun-ticket-message-header { flex-direction: row-reverse; }
.ikun-ticket-message-header strong { font-weight: 500; }
.ikun-ticket-message-header time, .ikun-ticket-message-event time { color: var(--ikun-muted); font-size: 11px; white-space: nowrap; }
.ikun-ticket-avatar.ant-avatar { flex: none; margin-block-start: 2px; border: 1px solid var(--ikun-line); background: var(--ikun-nav-hover); color: var(--ikun-text); font-size: 12px; }
.is-own .ikun-ticket-avatar.ant-avatar { border-color: color-mix(in srgb, var(--ikun-accent) 20%, var(--ikun-line)); background: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-panel)); color: var(--ikun-accent); }
.ikun-ticket-message-body { width: fit-content; max-width: 100%; padding: 8px 11px; border: 1px solid var(--ikun-line); border-radius: 2px 9px 9px; background: var(--ikun-canvas); font-size: 14px; line-height: 1.65; overflow-wrap: anywhere; }
.is-own .ikun-ticket-message-body { border-color: color-mix(in srgb, var(--ikun-accent) 18%, var(--ikun-line)); border-radius: 9px 2px 9px 9px; background: color-mix(in srgb, var(--ikun-accent) 8%, var(--ikun-panel)); }
.ikun-ticket-message-body p { margin: 0; white-space: pre-wrap; }
.ikun-ticket-images { display: flex; flex-wrap: wrap; gap: 8px; }
.ikun-ticket-message-body p + .ikun-ticket-images { margin-block-start: 7px; }
.ikun-ticket-reply { max-height: 60%; overflow: auto; padding: 12px 16px; border-block-start: 1px solid var(--ikun-line); }
.ikun-ticket-message-header :deep(.ant-tag) { margin: 0; font-size: 11px; line-height: 16px; }
.ikun-ticket-message-header > span:not(.ant-tag) { color: var(--ikun-muted); font-size: 11px; }
@media (max-width: 900px) {
  .ikun-ticket-back { display: inline-flex; }
  .ikun-ticket-conversation-header { align-items: center; padding: 9px 12px; }
  .ikun-ticket-conversation-actions { width: 100%; justify-content: flex-end; }
  .ikun-ticket-messages { padding: 12px; }
  .ikun-ticket-message-copy { max-width: min(calc(100% - 38px), 86%); }
  .ikun-ticket-reply { padding: 10px 12px; }
}
</style>
