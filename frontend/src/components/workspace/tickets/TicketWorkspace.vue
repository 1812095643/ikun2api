<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef, useId, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, PlusOutlined, CustomerServiceOutlined, BellOutlined, DeleteOutlined, InfoCircleOutlined, SearchOutlined, RobotOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import AntEmpty from 'ant-design-vue/es/empty'
import SupportContactsDialog from '@/components/common/SupportContactsDialog.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useTickets } from '@/composables/workspace/useTickets'
import { ticketError, type TicketDraft, type TicketImage } from '@/api/workspace'
import TicketList from './TicketList.vue'
import TicketComposer from './TicketComposer.vue'
import TicketConversation from './TicketConversation.vue'
import TicketNotificationDialog from './TicketNotificationDialog.vue'
import TicketAssistantDrawer from './TicketAssistantDrawer.vue'
import { assistant, type TicketSeatSettings } from '@/api/admin/assistant'

const props = defineProps<{ admin: boolean }>()
const { locale, t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()
const statusId = useId()
const supportContactsOpen = shallowRef(false)
const {
  api,
  filters,
  result,
  detail,
  selected,
  loading,
  detailLoading,
  busy,
  detailUnavailable,
  creating,
  loadList,
  loadDetail,
  select,
  back,
  create,
  reply,
  changeStatus,
  deleteTicket,
  cleanupEnded,
} = useTickets(props.admin)

const draft = reactive({ subject: '', category: 'general', priority: 'normal' })
const deleteImage = shallowRef<{ ticketId: number; image: TicketImage }>()
const notifying = shallowRef(false)
const deleteTarget = shallowRef<{ id: number; subject: string }>()
const aiDrawerOpen = shallowRef(false)
const aiSettings = shallowRef<TicketSeatSettings | null>(null)
const quota = computed(() => result.value?.quota)
const route = useRoute()
const subsiteRequest = computed(() => !props.admin && !selected.value && route.query?.intent === 'subsite')
// 只在取得建单额度时打开申请。刷新列表不得覆盖用户已经编辑的草稿。
watch([subsiteRequest, () => quota.value?.can_create], ([requested, allowed]) => {
  if (requested && allowed && !creating.value && !busy.value) {
    draft.subject = t('home.gateway.subject')
    draft.category = 'general'
    creating.value = true
  }
}, { immediate: true })
const resetsAt = computed(() => quota.value
  ? new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Shanghai' }).format(new Date(quota.value.resets_at))
  : '')
const statusOptions = [
  { value: '', label: '全部状态' },
  { value: 'open', label: '待处理' },
  { value: 'in_progress', label: '处理中' },
  { value: 'waiting_user', label: '待回复' },
  { value: 'resolved', label: '已解决' },
  { value: 'closed', label: '已关闭' },
]
const categoryOptions = [
  { value: 'general', label: '一般咨询' },
  { value: 'account', label: '账号问题' },
  { value: 'billing', label: '账单与充值' },
  { value: 'model', label: '模型使用' },
  { value: 'bug', label: '故障反馈' },
]
const unreadOptions = [
  { value: 'all', label: '全部' },
  { value: 'unread', label: '未读' },
]

async function loadAISeat() {
  if (!props.admin) return
  try {
    aiSettings.value = await assistant.supportSettings()
  } catch {
    aiSettings.value = null
  }
}
onMounted(() => { void loadAISeat() })

function refreshAfterReply() {
  void loadDetail()
  void loadList()
}

async function beginCreate() {
  if (busy.value || !quota.value?.can_create) return
  if (selected.value) await back()
  draft.subject = ''
  draft.category = 'general'
  creating.value = true
}

function setUnread(value: string | number) {
  filters.unread_only = value === 'unread'
  filters.page = 1
}

function refreshTickets() {
  void loadAISeat()
  void loadList()
  if (selected.value) void loadDetail()
}

async function submitNew(message: TicketDraft) {
  if (busy.value || !draft.subject.trim()) return false
  const success = await create({ ...draft, ...message, subject: draft.subject.trim() })
  if (success) draft.subject = ''
  return success
}

function confirmImageRemoval(image: TicketImage) {
  if (!detail.value) return
  deleteImage.value = { ticketId: detail.value.id, image }
}

async function removeImage() {
  const target = deleteImage.value
  if (!target || busy.value) return
  busy.value = true
  try {
    await api.deleteImage(target.ticketId, target.image.id)
    deleteImage.value = undefined
    if (selected.value === target.ticketId) await loadDetail(true)
  } catch (error) {
    app.showError(ticketError(error, '暂未确认图片是否已删除，请刷新工单后查看。'))
  } finally {
    busy.value = false
  }
}

async function confirmDelete() {
  const target = deleteTarget.value
  if (!target || busy.value) return
  const deleted = target.id ? await deleteTicket(target.id) : await cleanupEnded()
  if (deleted !== false && deleted !== null) deleteTarget.value = undefined
}

async function notificationSent(id: number) {
  notifying.value = false
  filters.page = 1
  filters.search = ''
  filters.status = ''
  filters.unread_only = false
  await select(id)
  await loadList()
}
</script>

<template>
  <div class="ikun-ticket-page">
    <section class="ikun-ticket-shell">
      <header class="ikun-ticket-toolbar">
        <div class="ikun-ticket-toolbar-info">
          <div class="ikun-ticket-toolbar-stats" v-if="result">
            <AntTag color="processing"><span class="ikun-ticket-stat-dot" />进行中 {{ result.stats.active }}</AntTag>
            <AntTag color="warning"><BellOutlined /> 未读 {{ result.stats.unread }}</AntTag>
            <AntTag v-if="admin" color="default">队列 {{ result.queue.total }}</AntTag>
          </div>
          <span v-if="!admin && quota" class="ikun-ticket-quota-inline" :class="{ 'is-full': !quota.can_create }" role="status">
            <InfoCircleOutlined aria-hidden="true" />
            <template v-if="quota.can_create">每日限 1 张 · 同问题继续原工单</template>
            <template v-else>今日名额已用 · 北京时间 {{ resetsAt }} 重置</template>
            <AntButton v-if="quota.ticket_id" type="link" size="small" @click="select(quota.ticket_id)">继续沟通</AntButton>
          </span>
        </div>
        <div class="ikun-ticket-toolbar-actions">
          <AntButton v-if="!admin" @click="supportContactsOpen = true">
            <template #icon><CustomerServiceOutlined aria-hidden="true" /></template>{{ t('common.contactSupport') }}
          </AntButton>
          <AntButton v-if="admin" :disabled="busy" @click="notifying = true">
            <template #icon><BellOutlined aria-hidden="true" /></template>通知用户
          </AntButton>
          <AntButton v-if="admin" :disabled="busy" @click="aiDrawerOpen = true">
            <template #icon><RobotOutlined aria-hidden="true" /></template>AI 坐席<span v-if="aiSettings?.enabled && aiSettings.assigned.ready" class="ikun-ticket-stat-dot" />
          </AntButton>
          <AntButton v-if="admin && result?.stats.ended" danger :disabled="busy"
            @click="deleteTarget = { id: 0, subject: '' }">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>清理已结束（{{ result.stats.ended }}）
          </AntButton>
          <AntButton v-if="!admin" type="primary" :disabled="busy || !quota?.can_create" @click="beginCreate">
            <template #icon><PlusOutlined aria-hidden="true" /></template>新建工单
          </AntButton>
          <AntButton :loading="loading" :disabled="busy" @click="refreshTickets">
            <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
          </AntButton>
        </div>
      </header>

    <div class="ikun-ticket-grid" :class="{ 'has-detail': selected || creating }">
      <aside class="ikun-ticket-sidebar">
        <div class="ikun-ticket-filters">
          <AntInput v-model:value="filters.search" class="ikun-ticket-search" :placeholder="admin ? '标题、邮箱或用户 ID' : '搜索工单标题'"
            :maxlength="300" allow-clear aria-label="搜索工单">
            <template #prefix><SearchOutlined aria-hidden="true" /></template>
          </AntInput>
          <AntSegmented class="ikun-ticket-unread-switch ikun-page-switcher" :value="filters.unread_only ? 'unread' : 'all'"
            :options="unreadOptions" aria-label="阅读状态" @change="setUnread" />
          <label class="sr-only" :for="statusId">筛选工单状态</label>
          <AntSelect :id="statusId" v-model:value="filters.status" :options="statusOptions"
            @change="filters.page = 1" />
        </div>
        <TicketList :result="result" :selected="creating ? 0 : selected" :loading="loading"
          :admin="admin" :busy="busy" @select="select" @page="filters.page = $event"
          @remove="deleteTarget = { id: $event.id, subject: $event.subject }" />
      </aside>

      <div class="ikun-ticket-main">
        <section v-if="creating" class="ikun-ticket-create">
          <header class="ikun-ticket-create-heading">
            <div>
              <h2>{{ subsiteRequest ? t('home.gateway.subject') : '新建工单' }}</h2>
              <p>{{ subsiteRequest ? t('home.gateway.applicationHint') : '写清遇到的问题和发生时间，支持附加截图。' }}</p>
            </div>
            <AntButton @click="back">返回列表</AntButton>
          </header>
          <label class="ikun-ticket-field">
            <span>标题</span>
            <AntInput v-model:value="draft.subject" :maxlength="300" placeholder="用一句话概括问题" />
          </label>
          <label class="ikun-ticket-field">
            <span>问题类型</span>
            <AntSelect v-model:value="draft.category" :options="categoryOptions" />
          </label>
          <TicketComposer :submit="submitNew" :busy="busy" :disabled="!draft.subject.trim() || !quota?.can_create"
            :placeholder="subsiteRequest ? t('home.gateway.applicationHint') : undefined"
            submit-label="提交工单" />
        </section>

        <div v-else-if="detailLoading" class="ikun-ticket-loading" role="status"><AntTag color="processing">正在读取对话</AntTag></div>
        <div v-else-if="detailUnavailable" class="ikun-ticket-detail-retry">
          <AntButton @click="back">返回列表</AntButton>
          <AntButton type="primary" @click="loadDetail()">重新读取</AntButton>
        </div>
        <TicketConversation v-else-if="detail" :key="detail.id" :ticket="detail" :admin="admin" :busy="busy"
          :viewer-id="auth.user?.id" :submit="reply" @back="back" @status="changeStatus" @remove-image="confirmImageRemoval"
          @remove="deleteTarget = { id: detail.id, subject: detail.subject }" :seat="aiSettings"
          @seat-changed="refreshAfterReply" />
        <div v-else class="ikun-ticket-placeholder">
          <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="admin ? '选择工单查看沟通记录' : '选择一张工单查看沟通记录'" />
        </div>
      </div>
    </div>
    </section>

    <SupportContactsDialog v-if="!admin" :open="supportContactsOpen" @close="supportContactsOpen = false" />
    <TicketNotificationDialog v-if="admin && notifying" @close="notifying = false" @sent="notificationSent" />
    <TicketAssistantDrawer v-if="admin && aiDrawerOpen" @close="aiDrawerOpen = false" @saved="aiDrawerOpen = false; loadAISeat()" />

    <AntModal v-if="deleteImage" :open="true" title="删除已阅图片" :width="420" :get-container="false" centered
      :confirm-loading="busy" ok-text="删除图片" cancel-text="保留图片"
      :ok-button-props="{ danger: true }" :cancel-button-props="{ disabled: busy }"
      :closable="!busy" :mask-closable="false" :keyboard="!busy"
      @cancel="deleteImage = undefined" @ok="removeImage">
      <div class="ikun-ticket-image-delete-content">
        <span class="ikun-ticket-image-delete-icon"><DeleteOutlined aria-hidden="true" /></span>
        <div class="ikun-ticket-image-delete-file">
          <strong :title="deleteImage.image.name">{{ deleteImage.image.name }}</strong>
          <span>{{ deleteImage.image.width }} × {{ deleteImage.image.height }}</span>
        </div>
      </div>
      <p class="ikun-ticket-image-delete-note">图片删除后无法恢复，聊天文字和删除记录会保留。</p>
    </AntModal>

    <AntModal v-if="deleteTarget" :open="true" :get-container="false" :title="deleteTarget.id ? '删除工单' : '清理已结束工单'"
      :confirm-loading="busy" ok-text="确认删除" cancel-text="取消" :ok-button-props="{ danger: true }"
      :mask-closable="!busy" :keyboard="!busy" @cancel="deleteTarget = undefined" @ok="confirmDelete">
      <p>{{ deleteTarget.id ? '将删除工单 #' + deleteTarget.id + '「' + deleteTarget.subject + '」及其全部对话和图片。' : '将删除全部 ' + (result?.stats.ended || 0) + ' 张已解决或已关闭工单及其对话、图片。' }}</p>
      <AntAlert type="warning" show-icon message="此操作无法恢复，请确认后继续。" />
    </AntModal>
  </div>
</template>

<style scoped>
.ikun-ticket-page {
  display: flex;
  flex-direction: column;
  height: max(470px, calc(100dvh - var(--ikun-header-height, 56px) - 2 * var(--ikun-space-y, 16px)));
  min-width: 0;
  gap: 10px;
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
}
.ikun-ticket-shell { display: flex; flex: 1; flex-direction: column; min-height: 0; min-width: 0; overflow: hidden; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.ikun-ticket-toolbar { display: flex; min-width: 0; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; padding: 10px 12px; border-block-end: 1px solid var(--ikun-line); }
.ikun-ticket-toolbar-info { display: flex; min-width: 0; flex: 1 1 320px; align-items: center; flex-wrap: wrap; gap: 6px 12px; }
.ikun-ticket-toolbar-stats, .ikun-ticket-toolbar-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.ikun-ticket-toolbar-stats :deep(.ant-tag) { display: inline-flex; align-items: center; gap: 5px; margin: 0; }
.ikun-ticket-page :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.ikun-ticket-page :deep(.ant-btn :is(.ant-btn-icon, .anticon)) { display: inline-flex; flex: none; align-items: center; justify-content: center; margin-inline: 0; line-height: 1; }
.ikun-ticket-page :deep(.ant-btn .anticon > svg) { display: block; }
.ikun-ticket-page :deep(.ant-btn:is(.ant-btn-text, .ant-btn-link)) { border-color: transparent; box-shadow: none; }
.ikun-ticket-page :deep(.ant-btn > :is(.ant-btn-icon, .anticon) + span) { margin-inline-start: 0; }
.ikun-ticket-quota-inline { display: inline-flex; min-width: 0; align-items: center; gap: 4px; color: var(--ikun-muted); font-size: 11px; }
.ikun-ticket-quota-inline.is-full { color: #ad6800; }
html.dark .ikun-ticket-quota-inline.is-full { color: #ffd666; }
.ikun-ticket-quota-inline :deep(.ant-btn) { padding-inline: 3px; font-size: 11px; }
.ikun-ticket-stat-dot { width: 6px; height: 6px; border-radius: 50%; background: #52c41a; }
.ikun-ticket-grid { display: grid; flex: 1; min-width: 0; min-height: 0; grid-template: minmax(0, 1fr) / clamp(244px, 27%, 330px) minmax(0, 1fr); overflow: hidden; }
.ikun-ticket-sidebar { display: flex; min-width: 0; min-height: 0; flex-direction: column; border-inline-end: 1px solid var(--ikun-line); }
.ikun-ticket-filters { display: grid; grid-template-columns: max-content minmax(0, 1fr); align-items: center; gap: 8px; padding: 10px 12px; border-block-end: 1px solid var(--ikun-line); }
.ikun-ticket-unread-switch { min-width: 0; }
.ikun-ticket-unread-switch.ant-segmented :deep(.ant-segmented-item-label) { min-height: 24px; line-height: 24px; padding-inline: 10px; }
.ikun-ticket-filters :deep(.ant-select) { min-width: 0; width: 100%; }
.ikun-ticket-search { grid-column: 1 / -1; }
.ikun-ticket-search :deep(.ant-input-prefix) { margin-inline-end: 6px; color: var(--ikun-muted); }
.ikun-ticket-main { min-width: 0; min-height: 0; overflow: hidden; }
.ikun-ticket-create { display: grid; align-content: start; overflow: auto; height: 100%; max-width: 760px; gap: 16px; margin-inline: auto; padding: clamp(16px, 3vw, 28px); }
.ikun-ticket-create-heading { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.ikun-ticket-create-heading h2 { margin: 0; font-size: 17px; font-weight: 500; }
.ikun-ticket-create-heading p { margin: 4px 0 0; color: var(--ikun-muted); font-size: 12px; }
.ikun-ticket-field { display: grid; gap: 7px; }
.ikun-ticket-field > span { font-size: 12px; }
.ikun-ticket-loading, .ikun-ticket-placeholder { display: grid; height: 100%; place-items: center; }
.ikun-ticket-placeholder :deep(.ant-empty-description) { color: var(--ikun-muted); font-size: 13px; }
.ikun-ticket-detail-retry { display: flex; height: 100%; flex-wrap: wrap; align-content: center; justify-content: center; gap: 8px; padding: 16px; }
.ikun-ticket-image-delete-content { display: flex; min-width: 0; align-items: center; gap: 12px; margin-block-start: 14px; padding: 10px 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-nav-hover); }
.ikun-ticket-image-delete-icon { display: grid; flex: none; width: 34px; height: 34px; place-items: center; border-radius: 7px; background: rgb(212 56 56 / 12%); color: #c3222d; }
:global(.dark .ikun-ticket-image-delete-icon) { color: #ff7875; }
.ikun-ticket-image-delete-file { display: grid; min-width: 0; gap: 3px; }
.ikun-ticket-image-delete-file strong { overflow: hidden; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.ikun-ticket-image-delete-file > span, .ikun-ticket-image-delete-note { color: var(--ikun-muted); font-size: 12px; }
.ikun-ticket-image-delete-note { margin: 10px 0 0; line-height: 1.6; }
@media (max-width: 900px) {
  .ikun-ticket-grid { grid-template-columns: minmax(0, 1fr); }
  .ikun-ticket-sidebar { border-inline-end: 0; }
  .ikun-ticket-main { display: none; }
  .ikun-ticket-grid.has-detail .ikun-ticket-sidebar { display: none; }
  .ikun-ticket-grid.has-detail .ikun-ticket-main { display: block; }
}
@media (max-width: 600px) {
  .ikun-ticket-toolbar { align-items: flex-start; padding: 9px; }
  .ikun-ticket-toolbar-info { flex-basis: 100%; }
  .ikun-ticket-toolbar-actions { width: 100%; justify-content: flex-end; }
}
</style>
