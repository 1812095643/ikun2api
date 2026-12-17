<template>
  <UsageDrawer :open="show" :title="t('admin.usage.cleanup.title')" :busy="submitting || canceling" @close="handleClose">
    <div class="usage-cleanup-content">
      <AntAlert type="warning" show-icon :message="t('admin.usage.cleanup.warning')" />
      <p class="usage-cleanup-scope break-words text-sm text-gray-600 dark:text-gray-300">{{ cleanupScope }}</p>
      <UsageDateRange :start-date="localStartDate" :end-date="localEndDate" date-only @change="setRange" />
      <UsageFilters v-if="show" v-model="localFilters" mode="cleanup" :model-options="modelOptions" />
      <AntCard size="small" :title="t('admin.usage.cleanup.recentTasks')">
        <template #extra>
          <AntButton size="small" :loading="tasksLoading" @click="loadTasks">
            <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
          </AntButton>
        </template>
        <AntSpin :spinning="tasksLoading">
          <AntEmpty v-if="!tasks.length && !tasksLoading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.usage.cleanup.noTasks')" />
          <AntList v-else :data-source="tasks" size="small">
            <template #renderItem="{ item: task }">
              <AntListItem>
                <div class="usage-cleanup-task">
                  <div class="usage-cleanup-task-line">
                    <span :class="statusClass(task.status)" class="rounded-full px-2 py-0.5 text-xs font-semibold">{{ statusLabel(task.status) }}</span>
                    <span class="text-xs text-gray-400">#{{ task.id }}</span>
                    <time class="ml-auto text-xs text-gray-400">{{ formatDateTime(task.created_at) }}</time>
                    <AntButton v-if="canCancel(task)" danger type="text" size="small" :disabled="canceling"
                      @click="openCancelConfirm(task)">{{ t('admin.usage.cleanup.cancel') }}</AntButton>
                  </div>
                  <div class="usage-cleanup-task-line text-xs text-gray-500 dark:text-gray-400">
                    <span>{{ t('admin.usage.cleanup.range') }}: {{ formatRange(task) }}</span>
                    <span>{{ t('admin.usage.cleanup.deletedRows') }}: {{ task.deleted_rows.toLocaleString() }}</span>
                  </div>
                  <p v-if="task.error_message" class="text-xs text-rose-500">{{ task.error_message }}</p>
                </div>
              </AntListItem>
            </template>
          </AntList>
        </AntSpin>
        <UsagePagination v-if="tasksTotal > tasksPageSize" :total="tasksTotal" :page="tasksPage" :page-size="tasksPageSize"
          fixed-size :loading="tasksLoading" @update:page="handleTaskPageChange" />
      </AntCard>
    </div>
    <template #footer>
      <div class="usage-cleanup-actions">
        <AntButton :disabled="submitting || canceling" @click="handleClose">{{ t('common.cancel') }}</AntButton>
        <AntButton danger type="primary" :loading="submitting" :disabled="canceling || !cleanupPayload" @click="openConfirm">
          {{ t('admin.usage.cleanup.submit') }}
        </AntButton>
      </div>
    </template>
  </UsageDrawer>
  <AntModal :open="confirmVisible" :title="t('admin.usage.cleanup.confirmTitle')" centered :mask-closable="false"
    :ok-text="t('admin.usage.cleanup.confirmSubmit')" :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }"
    @ok="submitCleanup" @cancel="confirmVisible = false">
    <p class="break-words text-sm text-gray-700 dark:text-gray-200">{{ t('admin.usage.cleanup.confirmMessage') }}</p>
    <p class="usage-cleanup-scope mt-3 break-words text-sm text-gray-600 dark:text-gray-300">{{ cleanupScope }}</p>
  </AntModal>
  <AntModal :open="cancelConfirmVisible" :title="t('admin.usage.cleanup.cancelConfirmTitle')" centered :mask-closable="false"
    :ok-text="t('admin.usage.cleanup.cancelConfirm')" :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }"
    @ok="cancelTask" @cancel="cancelConfirmVisible = false">
    {{ t('admin.usage.cleanup.cancelConfirmMessage') }}
  </AntModal>
</template>

<script setup lang="ts">
import { computed, ref, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCard from 'ant-design-vue/es/card'
import AntEmpty from 'ant-design-vue/es/empty'
import AntList, { ListItem as AntListItem } from 'ant-design-vue/es/list'
import AntModal from 'ant-design-vue/es/modal'
import AntSpin from 'ant-design-vue/es/spin'
import UsageDrawer from '@/components/usage/UsageDrawer.vue'
import UsageDateRange from '@/components/usage/UsageDateRange.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageFilters from '@/components/admin/usage/UsageFilters.vue'
import { adminUsageAPI } from '@/api/admin/usage'
import type { AdminUsageQueryParams, UsageCleanupTask, CreateUsageCleanupTaskRequest } from '@/api/admin/usage'
import { requestTypeLabelKey } from '@/utils/errorBadges'
import { requestTypeToLegacyStream, resolveUsageRequestType } from '@/utils/usageRequestType'
import { isUsageCalendarDate } from '@/utils/usageDateRange'

interface Props {
  show: boolean
  filters: AdminUsageQueryParams
  startDate: string
  endDate: string
  modelOptions?: string[]
}

const props = defineProps<Props>()
const emit = defineEmits(['close'])

const { t } = useI18n()
const appStore = useAppStore()

const localFilters = ref<AdminUsageQueryParams>({})
const localStartDate = ref('')
const localEndDate = ref('')

const tasks = ref<UsageCleanupTask[]>([])
const tasksLoading = ref(false)
const tasksPage = ref(1)
const tasksPageSize = ref(5)
const tasksTotal = ref(0)
const submitting = ref(false)
const confirmVisible = ref(false)
const cancelConfirmVisible = ref(false)
const canceling = ref(false)
const cancelTarget = ref<UsageCleanupTask | null>(null)
let pollTimer: number | null = null
let taskRequestId = 0

function setRange(range: { startDate: string; endDate: string }) {
  localStartDate.value = range.startDate
  localEndDate.value = range.endDate
}

const resetFilters = () => {
  const { user_id, api_key_id, account_id, group_id, model, request_type, stream, billing_type } = props.filters
  localFilters.value = { user_id, api_key_id, account_id, group_id, model, request_type, stream, billing_type }
  // 清理接口以整天为单位，精确时段由管理员重新选定清理日期。
  const isWholeDayRange = isUsageCalendarDate(props.startDate) && isUsageCalendarDate(props.endDate)
  localStartDate.value = isWholeDayRange ? props.startDate : ''
  localEndDate.value = isWholeDayRange ? props.endDate : ''
  localFilters.value.start_date = localStartDate.value
  localFilters.value.end_date = localEndDate.value
  tasksPage.value = 1
  tasksTotal.value = 0
}

const startPolling = () => {
  stopPolling()
  pollTimer = window.setInterval(() => {
    loadTasks()
  }, 10000)
}

const stopPolling = () => {
  taskRequestId++
  if (pollTimer !== null) {
    window.clearInterval(pollTimer)
    pollTimer = null
  }
}

const handleClose = () => {
  stopPolling()
  confirmVisible.value = false
  cancelConfirmVisible.value = false
  canceling.value = false
  cancelTarget.value = null
  submitting.value = false
  emit('close')
}

const statusLabel = (status: string) => {
  const map: Record<string, string> = {
    pending: t('admin.usage.cleanup.status.pending'),
    running: t('admin.usage.cleanup.status.running'),
    succeeded: t('admin.usage.cleanup.status.succeeded'),
    failed: t('admin.usage.cleanup.status.failed'),
    canceled: t('admin.usage.cleanup.status.canceled')
  }
  return map[status] || status
}

const statusClass = (status: string) => {
  const map: Record<string, string> = {
    pending: 'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-200',
    running: 'bg-blue-100 text-blue-700 dark:bg-blue-500/20 dark:text-blue-200',
    succeeded: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-200',
    failed: 'bg-rose-100 text-rose-700 dark:bg-rose-500/20 dark:text-rose-200',
    canceled: 'bg-gray-200 text-gray-600 dark:bg-dark-600 dark:text-gray-300'
  }
  return map[status] || 'bg-gray-100 text-gray-600'
}

const formatDateTime = (value?: string | null) => {
  if (!value) return '--'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

const formatRange = (task: UsageCleanupTask) => {
  const start = formatDateTime(task.filters.start_time)
  const end = formatDateTime(task.filters.end_time)
  return `${start} ~ ${end}`
}

const getUserTimezone = () => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone
  } catch {
    return 'UTC'
  }
}

const loadTasks = async () => {
  if (!props.show) return
  const requestId = ++taskRequestId
  tasksLoading.value = true
  try {
    const res = await adminUsageAPI.listCleanupTasks({
      page: tasksPage.value,
      page_size: tasksPageSize.value
    })
    if (requestId !== taskRequestId) return
    tasks.value = res.items || []
    tasksTotal.value = res.total || 0
    if (res.page) {
      tasksPage.value = res.page
    }
    if (res.page_size) {
      tasksPageSize.value = res.page_size
    }
  } catch (error) {
    if (requestId !== taskRequestId) return
    console.error('Failed to load cleanup tasks:', error)
    appStore.showError(t('admin.usage.cleanup.loadFailed'))
  } finally {
    if (requestId === taskRequestId) tasksLoading.value = false
  }
}

const handleTaskPageChange = (page: number) => {
  tasksPage.value = page
  loadTasks()
}

const openConfirm = () => {
  if (!cleanupPayload.value) return
  confirmVisible.value = true
}

const canCancel = (task: UsageCleanupTask) => {
  return task.status === 'pending' || task.status === 'running'
}

const openCancelConfirm = (task: UsageCleanupTask) => {
  cancelTarget.value = task
  cancelConfirmVisible.value = true
}

const cleanupPayload = computed<CreateUsageCleanupTaskRequest | null>(() => {
  if (!localStartDate.value || !localEndDate.value) return null
  // 网页对话的 -1 仅用于查询，清理接口会忽略它，不能放大为全部密钥。
  if (localFilters.value.api_key_id === -1) return null
  const payload: CreateUsageCleanupTaskRequest = {
    start_date: localStartDate.value,
    end_date: localEndDate.value,
    timezone: getUserTimezone()
  }

  if (localFilters.value.user_id && localFilters.value.user_id > 0) {
    payload.user_id = localFilters.value.user_id
  }
  if (localFilters.value.api_key_id && localFilters.value.api_key_id > 0) {
    payload.api_key_id = localFilters.value.api_key_id
  }
  if (localFilters.value.account_id && localFilters.value.account_id > 0) {
    payload.account_id = localFilters.value.account_id
  }
  if (localFilters.value.group_id && localFilters.value.group_id > 0) {
    payload.group_id = localFilters.value.group_id
  }
  if (localFilters.value.model) {
    payload.model = localFilters.value.model
  }
  if (localFilters.value.request_type) {
    payload.request_type = localFilters.value.request_type
    const legacyStream = requestTypeToLegacyStream(localFilters.value.request_type)
    if (legacyStream !== null && legacyStream !== undefined) {
      payload.stream = legacyStream
    }
  } else if (localFilters.value.stream !== null && localFilters.value.stream !== undefined) {
    payload.stream = localFilters.value.stream
  }
  if (localFilters.value.billing_type !== null && localFilters.value.billing_type !== undefined) {
    payload.billing_type = localFilters.value.billing_type
  }

  return payload
})

const cleanupScope = computed(() => {
  if (localFilters.value.api_key_id === -1) return t('admin.usage.cleanup.webChatFilter')
  const payload = cleanupPayload.value
  if (!payload) return t('admin.usage.cleanup.missingRange')
  const billingTypes = [t('admin.usage.billingTypeBalance'), t('admin.usage.billingTypeSubscription')]
  const hasRequestType = payload.request_type != null || payload.stream != null
  return [
    `${t('admin.usage.cleanup.range')}: ${payload.start_date} – ${payload.end_date} (${payload.timezone})`,
    `${t('usage.model')}: ${payload.model?.trim() || t('admin.usage.allModels')}`,
    payload.user_id && `${t('admin.usage.userFilter')} #${payload.user_id}`,
    payload.api_key_id && `${t('usage.apiKeyFilter')} #${payload.api_key_id}`,
    payload.account_id && `${t('admin.usage.account')} #${payload.account_id}`,
    payload.group_id && `${t('admin.usage.group')} #${payload.group_id}`,
    hasRequestType && `${t('usage.type')}: ${t(requestTypeLabelKey(resolveUsageRequestType(payload)))}`,
    payload.billing_type != null && `${t('admin.usage.billingType')}: ${billingTypes[payload.billing_type] ?? payload.billing_type}`
  ].filter(Boolean).join(' · ')
})

const submitCleanup = async () => {
  const payload = cleanupPayload.value
  if (!payload) {
    confirmVisible.value = false
    return
  }
  submitting.value = true
  confirmVisible.value = false
  try {
    await adminUsageAPI.createCleanupTask(payload)
    appStore.showSuccess(t('admin.usage.cleanup.submitSuccess'))
    loadTasks()
  } catch (error) {
    console.error('Failed to create cleanup task:', error)
    appStore.showError(t('admin.usage.cleanup.submitFailed'))
  } finally {
    submitting.value = false
  }
}

const cancelTask = async () => {
  const task = cancelTarget.value
  if (!task) {
    cancelConfirmVisible.value = false
    return
  }
  canceling.value = true
  cancelConfirmVisible.value = false
  try {
    await adminUsageAPI.cancelCleanupTask(task.id)
    appStore.showSuccess(t('admin.usage.cleanup.cancelSuccess'))
    loadTasks()
  } catch (error) {
    console.error('Failed to cancel cleanup task:', error)
    appStore.showError(t('admin.usage.cleanup.cancelFailed'))
  } finally {
    canceling.value = false
    cancelTarget.value = null
  }
}

watch(
  () => props.show,
  (show) => {
    if (show) {
      resetFilters()
      startPolling()
      loadTasks()
    } else {
      stopPolling()
      confirmVisible.value = false
      cancelConfirmVisible.value = false
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  stopPolling()
})
</script>

<style scoped>
.usage-cleanup-content { display: grid; gap: 14px; }
.usage-cleanup-content > :deep(.ant-picker) { width: min(100%, 290px); }
.usage-cleanup-task { display: grid; gap: 4px; width: 100%; min-width: 0; overflow-wrap: anywhere; }
.usage-cleanup-task-line { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
.usage-cleanup-actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
