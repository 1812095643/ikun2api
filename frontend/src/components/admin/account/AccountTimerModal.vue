<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AntTag from 'ant-design-vue/es/tag'
import { CloseOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AccountDrawer from './AccountDrawer.vue'
import ScheduledTestsPanel from './ScheduledTestsPanel.vue'
import { schedulableTimersAPI, type TimerInput, type TimerAction, type TimerSnapshot, type TimerPreview, type SchedulableTimer } from '@/api/admin/schedulableTimers'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import type { Account } from '@/types'

const props = defineProps<{ account: Account | null; initialTab: 'tests' | 'timer'; embedded?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const app = useAppStore()
const tab = ref<'tests' | 'timer' | 'history'>('timer')
const tests = ref<InstanceType<typeof ScheduledTestsPanel>>()
const loading = ref(false)
const saving = ref(false)
const busy = computed(() => saving.value || !!tests.value?.busy)
const error = ref('')
const snapshot = ref<TimerSnapshot | null>(null)
const preview = ref<TimerPreview | null>(null)
const action = ref<TimerAction>('open')
function initialForm(): TimerInput {
  const date = new Date(Date.now() - new Date().getTimezoneOffset() * 60000).toISOString().slice(0, 10)
  return {
    mode: 'relative', hours: 1, minutes: 0, date, time: '08:00',
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC',
    weekdays_only: false, periods: [{ start: '08:00', end: '20:00' }],
  }
}
const form = ref(initialForm())
const modes = computed(() => ['relative', 'absolute', 'recurring'].map(value => ({ value, label: t(`accountTimer.${value}`) })))
const actions = computed(() => ['open', 'close'].map(value => ({ value, label: t(`accountTimer.${value}`) })))
const zones = ['Asia/Shanghai', 'Asia/Tokyo', 'America/New_York', 'America/Los_Angeles', 'Europe/London', 'UTC'].map(value => ({ value }))
const filterZone = (text: string, option?: { value?: unknown }) => String(option?.value).toLowerCase().includes(text.toLowerCase())
const pending = computed(() => snapshot.value?.tasks.filter(task => task.status === 'pending') ?? [])
const recurring = computed(() => snapshot.value?.recurring?.enabled ? snapshot.value.recurring : null)
const overwrite = computed(() => {
  if (form.value.mode === 'recurring') {
    if (pending.value.length) return t('accountTimer.replaceOneShot')
    return recurring.value ? t('accountTimer.replaceRecurring') : ''
  }
  if (recurring.value) return t('accountTimer.replaceRecurring')
  if (pending.value.some(task => task.action === action.value)) {
    return t('accountTimer.replaceAction', { action: t(`accountTimer.${action.value}`) })
  }
  return ''
})
const valid = computed(() => {
  if (!form.value.timezone?.trim()) return false
  if (form.value.mode === 'recurring') return !!form.value.periods?.every(period => period.start && period.end)
  if (form.value.mode === 'absolute') return !!(form.value.date && form.value.time)
  const { hours, minutes } = form.value
  return Number.isInteger(hours) && Number.isInteger(minutes) && hours >= 0 && minutes >= 0 && minutes < 60 && hours + minutes > 0
})
let epoch = 0
const reason = (value: string) => te(`accountTimer.reasons.${value}`) ? t(`accountTimer.reasons.${value}`) : t('accountTimer.invalid')
function failure(err: unknown) {
  const code = extractApiErrorCode(err)?.replace('TIMER_', '')
  const key = code === 'timezone' ? 'invalidTimezone' : code
  return key && te(`accountTimer.${key}`) ? t(`accountTimer.${key}`) : t('accountTimer.saveError')
}
async function load() {
  if (!props.account) return
  const current = ++epoch
  loading.value = true
  error.value = ''
  preview.value = null
  try {
    const data = await schedulableTimersAPI.list(props.account.id)
    if (current === epoch) {
      if (!Array.isArray(data?.tasks) || !Array.isArray(data.history)) throw new Error(t('accountTimer.loadError'))
      snapshot.value = data
    }
  } catch {
    if (current === epoch) {
      snapshot.value = null
      error.value = t('accountTimer.loadError')
    }
  } finally {
    if (current === epoch) loading.value = false
  }
}
function input(): TimerInput {
  const value = { ...form.value, timezone: form.value.timezone.trim() }
  if (value.mode !== 'absolute') { value.date = ''; value.time = '' }
  if (value.mode !== 'relative') { value.hours = 0; value.minutes = 0 }
  if (value.mode !== 'recurring') { value.weekdays_only = false; value.periods = [] }
  return value
}
function edit(task: SchedulableTimer) {
  action.value = task.action
  form.value = { ...form.value, mode: 'absolute', date: task.local_date || '', time: task.local_time || '', timezone: task.timezone }
}
function editRecurring() {
  const value = recurring.value
  if (!value) return
  form.value = { ...form.value, mode: 'recurring', weekdays_only: value.weekdays_only, timezone: value.timezone, periods: value.periods.map(period => ({ ...period })) }
}
async function save() {
  if (!props.account || !snapshot.value || busy.value || !valid.value) return
  saving.value = true
  error.value = ''
  try {
    if (!preview.value) {
      preview.value = await schedulableTimersAPI.preview(props.account.id, input())
      return
    }
    const selectedAction = form.value.mode === 'recurring' ? 'recurring' : action.value
    const version = selectedAction === 'recurring' ? snapshot.value.recurring?.version ?? 0 : snapshot.value.tasks.find(task => task.action === selectedAction)?.version ?? 0
    await schedulableTimersAPI.save(props.account.id, { ...input(), action: selectedAction, expected_version: version, confirmed_at: preview.value.execute_at })
    app.showSuccess(t('accountTimer.saved'))
    await load()
  } catch (err) {
    error.value = failure(err)
    preview.value = null
  } finally {
    saving.value = false
  }
}
async function cancel(selectedAction: TimerAction, version: number) {
  if (!props.account || busy.value) return
  saving.value = true
  error.value = ''
  try {
    await schedulableTimersAPI.cancel(props.account.id, selectedAction, version)
    app.showSuccess(t('accountTimer.cancelled'))
    await load()
  } catch (err) {
    error.value = failure(err)
  } finally {
    saving.value = false
  }
}
watch([form, action], () => {
  preview.value = null
  if (snapshot.value) error.value = ''
}, { deep: true })
watch(() => props.account?.id, () => {
  epoch++
  snapshot.value = null
  loading.value = false
  error.value = ''
  form.value = initialForm()
  action.value = 'open'
  tab.value = props.initialTab
}, { immediate: true })
watch(() => props.initialTab, value => { tab.value = value })
defineExpose({ busy, confirming: computed(() => !!tests.value?.confirming) })
// 两类计划按需读取，切换页签时保留当前账号的草稿。
watch([() => props.account?.id, tab], ([id, active]) => {
  if (id && active !== 'tests' && !snapshot.value && !loading.value) void load()
}, { immediate: true })
</script>

<template>
  <AccountDrawer :embedded="embedded" :show="!!account" :title="t('accountTimer.schedules')" :account="account" width="wide"
    :page="tab === 'tests' && tests?.editing ? 'editor' : tab" :busy="busy" :blocked="tests?.confirming" @close="emit('close')">
    <AntTabs v-if="account" :key="account.id" v-model:active-key="tab" class="schedule-tabs" :tab-bar-gutter="24">
      <AntTabPane key="timer" :tab="t('accountTimer.title')" :disabled="busy && tab !== 'timer'">
        <div v-if="snapshot && !loading" class="timer-layout">
          <section v-if="pending.length || recurring" class="pending-plans">
            <h3>{{ t('accountTimer.pending') }}</h3>
            <div v-if="recurring" class="pending-plan">
              <div>
                <span>{{ t('accountTimer.recurring') }}</span>
                <AntTag v-if="recurring.weekdays_only">{{ t('accountTimer.weekdays') }}</AntTag>
                <p>{{ recurring.periods.map(period => `${period.start}–${period.end}`).join(' · ') }} · {{ recurring.timezone }}</p>
              </div>
              <div class="pending-actions">
                <AntButton type="link" size="small" :disabled="busy" @click="editRecurring">{{ t('common.edit') }}</AntButton>
                <AntButton type="text" size="small" danger :disabled="busy" @click="cancel('recurring', recurring.version)">{{ t('accountTimer.cancel') }}</AntButton>
              </div>
            </div>
            <div v-for="task in pending" :key="task.action" class="pending-plan">
              <div>
                <span>{{ t(`accountTimer.${task.action}`) }}</span>
                <p>{{ task.local_date }} {{ task.local_time }} · {{ task.timezone }}</p>
              </div>
              <div class="pending-actions">
                <AntButton type="link" size="small" :disabled="busy" @click="edit(task)">{{ t('common.edit') }}</AntButton>
                <AntButton type="text" size="small" danger :disabled="busy" @click="cancel(task.action, task.version)">{{ t('accountTimer.cancel') }}</AntButton>
              </div>
            </div>
          </section>
          <div class="timer-field">
            <div class="timer-label">
              <span>{{ t('accountTimer.mode') }}</span>
              <span v-if="!pending.length && !recurring" class="timer-empty">{{ t('accountTimer.noPlan') }}</span>
            </div>
            <AntSegmented v-model:value="form.mode" block :disabled="busy" :options="modes" :aria-label="t('accountTimer.mode')" />
          </div>
          <div v-if="form.mode !== 'recurring'" class="timer-field">
            <span>{{ t('accountTimer.action') }}</span>
            <AntSegmented v-model:value="action" block :disabled="busy" :options="actions" :aria-label="t('accountTimer.action')" />
          </div>
          <div v-if="form.mode === 'relative'" class="timer-field">
            <span>{{ t('accountTimer.delay') }}</span>
            <div class="timer-pair">
              <AntInputNumber v-model:value="form.hours" :min="0" :max="Math.floor(snapshot.max_delay_minutes / 60)" :precision="0"
                :aria-label="t('accountTimer.hours')" :addon-after="t('accountTimer.hours')" :disabled="busy" />
              <AntInputNumber v-model:value="form.minutes" :min="0" :max="59" :precision="0"
                :aria-label="t('accountTimer.minutes')" :addon-after="t('accountTimer.minutes')" :disabled="busy" />
            </div>
          </div>
          <div v-else-if="form.mode === 'absolute'" class="timer-pair">
            <div class="timer-field">
              <label for="timer-date">{{ t('accountTimer.date') }}</label>
              <AntInput id="timer-date" v-model:value="form.date" type="date" :disabled="busy" />
            </div>
            <div class="timer-field">
              <label for="timer-time">{{ t('accountTimer.time') }}</label>
              <AntInput id="timer-time" v-model:value="form.time" type="time" :disabled="busy" />
            </div>
          </div>
          <div v-else class="timer-field">
            <div class="timer-label">
              <span>{{ t('accountTimer.period') }}</span>
              <div class="timer-weekdays">
                <label for="timer-weekdays">{{ t('accountTimer.weekdays') }}</label>
                <AntSwitch id="timer-weekdays" v-model:checked="form.weekdays_only" size="small" :disabled="busy" />
              </div>
            </div>
            <div v-for="(period, index) in form.periods" :key="index" class="timer-period">
              <AntInput v-model:value="period.start" type="time" :aria-label="t('connections.start')" :disabled="busy" />
              <span>–</span>
              <AntInput v-model:value="period.end" type="time" :aria-label="t('connections.end')" :disabled="busy" />
              <AntButton v-if="(form.periods?.length ?? 0) > 1" type="text" size="small" danger :aria-label="t('common.delete')"
                :disabled="busy" @click="form.periods?.splice(index, 1)"><CloseOutlined /></AntButton>
            </div>
            <AntButton v-if="(form.periods?.length ?? 0) < 8" type="dashed" :disabled="busy" @click="form.periods?.push({ start: '08:00', end: '20:00' })">
              <PlusOutlined />{{ t('accountTimer.addPeriod') }}
            </AntButton>
          </div>
          <div class="timer-field">
            <label for="timer-zone">{{ t('accountTimer.timezone') }}</label>
            <AntAutoComplete id="timer-zone" v-model:value="form.timezone" :options="zones" :filter-option="filterZone" :disabled="busy" />
          </div>
          <AntAlert v-if="error" type="error" show-icon :message="error">
            <template #action><AntButton size="small" :disabled="busy" @click="load">{{ t('common.refresh') }}</AntButton></template>
          </AntAlert>
        </div>
      </AntTabPane>
      <AntTabPane key="tests" :tab="t('admin.scheduledTests.title')" :disabled="busy && tab !== 'tests'">
        <ScheduledTestsPanel ref="tests" :account-id="account.id" />
      </AntTabPane>
      <AntTabPane key="history" :tab="t('accountTimer.timerHistory')" :disabled="busy">
        <template v-if="snapshot && !loading">
          <AntEmpty v-if="!snapshot.history.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('accountTimer.noHistory')" />
          <div v-for="(item, index) in snapshot.history" :key="index" class="timer-event">
            <div>
              {{ t(`accountTimer.${item.action.includes('close') ? 'close' : item.action.includes('open') ? 'open' : 'recurring'}`) }}
              <AntTag :color="item.result === 'executed' ? 'success' : item.result === 'failed' ? 'error' : 'default'">{{ t(`accountTimer.statuses.${item.result}`) }}</AntTag>
              <p v-if="item.reason">{{ reason(item.reason) }}</p>
            </div>
            <time>{{ formatDateTime(item.actual_at) }}</time>
          </div>
        </template>
      </AntTabPane>
    </AntTabs>
    <template v-if="tab !== 'tests'">
      <AntSpin v-if="loading" class="schedule-loading" />
      <AntAlert v-else-if="!snapshot && error" type="error" show-icon :message="error">
        <template #action><AntButton size="small" @click="load">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
    </template>
    <template #footer>
      <AntAlert v-if="tab === 'timer' && preview" class="timer-preview" :type="overwrite ? 'warning' : 'info'" show-icon
        :message="`${t('accountTimer.nextRun')} · ${t(`accountTimer.${preview.action || action}`)} · ${t('accountTimer.previewAt', { date: preview.local_date, time: preview.local_time, zone: preview.timezone })}`"
        :description="overwrite || undefined" />
      <template v-if="tab === 'tests' && tests?.editing">
        <AntButton :disabled="busy" @click="tests.cancelEdit()">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :loading="busy" :disabled="!tests.canSave" @click="tests.save()">{{ t('common.save') }}</AntButton>
      </template>
      <template v-else>
        <AntButton :disabled="busy" @click="emit('close')">{{ t('common.close') }}</AntButton>
        <AntButton v-if="tab === 'timer'" type="primary" :disabled="busy || loading || !snapshot || !valid" :loading="saving" @click="save">
          {{ preview ? t('accountTimer.save') : t('accountTimer.preview') }}
        </AntButton>
        <AntButton v-if="tab === 'tests' && tests && !tests.loading && !tests.loadFailed" type="primary" :disabled="busy" @click="tests.openEditor()">
          <PlusOutlined />{{ t('admin.scheduledTests.addPlan') }}
        </AntButton>
      </template>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.schedule-tabs { margin-top: -10px; }
.schedule-tabs :deep(.ant-tabs-nav) { margin-bottom: 22px; }
.schedule-loading { display: block; padding: 42px 0; }
.timer-layout { display: grid; gap: 24px; grid-template-columns: minmax(0, 1fr); }
.timer-label, .pending-plan, .timer-event { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
.pending-plans { border-bottom: 1px solid var(--ikun-line); padding-bottom: 10px; }
.pending-plans h3 { font-size: 15px; font-weight: 550; margin-bottom: 6px; }
.pending-plan, .timer-event { padding-block: 12px; font-variant-numeric: tabular-nums; }
.pending-plan + .pending-plan, .timer-event + .timer-event { border-top: 1px solid var(--ikun-line); }
.pending-plan p, .timer-event p, .timer-event time, .timer-empty { font-size: 13px; color: var(--ikun-muted); font-weight: 400; }
.pending-plan p, .timer-event p { margin-top: 4px; }
.pending-actions, .timer-weekdays { display: flex; align-items: center; gap: 8px; }
.pending-actions { margin-inline-start: auto; }
.timer-event .ant-tag, .pending-plan .ant-tag { margin-inline-start: 6px; }
.timer-field { display: grid; gap: 9px; grid-template-columns: minmax(0, 1fr); }
.timer-field > :first-child { font-weight: 500; }
.timer-field :deep(.ant-segmented) { background: var(--ikun-nav-hover); padding: 3px; }
.timer-field :deep(.ant-segmented-item-selected), .timer-field :deep(.ant-segmented-thumb) { color: var(--ikun-accent); background: var(--ikun-panel); }
.timer-field :deep(.ant-segmented-item-label) { padding-block: 3px; line-height: 24px; height: auto; white-space: normal; }
.timer-pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.timer-pair :deep(.ant-input-number) { width: 100%; }
.timer-period { display: flex; align-items: center; gap: 10px; }
.timer-period .ant-input { flex: 1; min-width: 0; }
.timer-preview { flex-basis: 100%; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
@media (max-width: 480px) {
  .timer-layout { gap: 19px; }
  .timer-period, .timer-pair { gap: 6px; }
  .timer-period .ant-input, .timer-pair .ant-input { padding-inline: 5px; }
  .timer-field :deep(.ant-segmented-item-label) { padding-inline: 4px; }
}
</style>
