<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import PromptAuditSettingsDrawer from './components/PromptAuditSettingsDrawer.vue'
import '@/styles/admin-audit.css'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import RuntimeOverview from './components/RuntimeOverview.vue'
import EventWorkspace from './components/EventWorkspace.vue'
import EventDetailDialog from './components/EventDetailDialog.vue'
import FilterDeleteDialog from './components/FilterDeleteDialog.vue'
import promptAuditAPI from './api'
import type {
  PromptAuditDraft,
  PromptAuditEndpointDraft,
  PromptAuditEvent,
  PromptAuditGroup,
  PromptAuditRuntime,
  PromptDeletePreview,
  PromptEventFilters,
  PromptEventPage,
  PromptLoadErrors,
  PromptProbeResult,
} from './types'
import { buildUpdateRequest, cloneData, configToDraft, draftFingerprint, emptyEventFilters } from './viewModel'

const { t } = useI18n()
const appStore = useAppStore()
const props = withDefaults(defineProps<{ settingsMode?: boolean; active?: boolean }>(), { active: true })
const settingsOpen = ref(false)
const runtimeOpen = ref(false)
let eventLoadRevision = 0
let eventListLoaded = false
let detailRevision = 0
let deletePreviewRevision = 0
const serverConfig = ref<PromptAuditDraft | null>(null)
const draft = ref<PromptAuditDraft | null>(null)
const runtime = ref<PromptAuditRuntime | null>(null)
const groups = ref<PromptAuditGroup[]>([])
const events = reactive<PromptEventPage>({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
const filters = ref<PromptEventFilters>(emptyEventFilters())
const appliedFilters = ref<PromptEventFilters>(emptyEventFilters())
const selectedEventIds = ref<number[]>([])
const activeEvent = ref<PromptAuditEvent | null>(null)
const showEventDetail = ref(false)
const probeResults = reactive<Record<string, PromptProbeResult>>({})
const probingIds = ref<string[]>([])
const showFilterDelete = ref(false)
const deletePreview = ref<PromptDeletePreview | null>(null)
const deletePreviewFilters = ref<PromptEventFilters | null>(null)
const showBlockingConfirmation = ref(false)
const deleteRequest = reactive<{ mode: '' | 'single' | 'batch'; ids: number[] }>({ mode: '', ids: [] })
const loading = reactive({ config: false, runtime: false, groups: false, events: false, saving: false, detail: false, deleting: false, previewing: false })
const loadErrors = reactive<PromptLoadErrors>({ config: '', runtime: '', groups: '', events: '' })
const dirty = computed(() => draftFingerprint(draft.value) !== draftFingerprint(serverConfig.value))

function errorMessage(error: unknown, fallbackKey: string): string {
  const code = extractApiErrorCode(error)
  if (code) {
    const key = `admin.promptAudit.errors.${code}`
    const translated = t(key)
    if (translated !== key) return translated
  }
  return extractApiErrorMessage(error, t(fallbackKey))
}

async function loadConfig() {
  if (loading.config) return
  loading.config = true
  loadErrors.config = ''
  try {
    const config = await promptAuditAPI.getConfig()
    serverConfig.value = configToDraft(config)
    draft.value = configToDraft(config)
  } catch (error) {
    loadErrors.config = errorMessage(error, 'admin.promptAudit.errors.loadConfig')
  } finally {
    loading.config = false
  }
}
async function loadRuntime() {
  if (loading.runtime) return
  loading.runtime = true
  loadErrors.runtime = ''
  try { runtime.value = await promptAuditAPI.getRuntime() }
  catch (error) { loadErrors.runtime = errorMessage(error, 'admin.promptAudit.errors.loadRuntime') }
  finally { loading.runtime = false }
}
async function loadGroups() {
  if (loading.groups) return
  loading.groups = true
  loadErrors.groups = ''
  try { groups.value = await promptAuditAPI.listGroups() }
  catch (error) { loadErrors.groups = errorMessage(error, 'admin.promptAudit.errors.loadGroups') }
  finally { loading.groups = false }
}
async function loadEvents() {
  eventListLoaded = true
  const revision = ++eventLoadRevision
  loading.events = true
  loadErrors.events = ''
  try {
    const result = await promptAuditAPI.listEvents(appliedFilters.value, events.page, events.page_size)
    if (revision !== eventLoadRevision) return
    Object.assign(events, result, { items: result.items ?? [] })
    selectedEventIds.value = []
  } catch (error) {
    if (revision === eventLoadRevision) loadErrors.events = errorMessage(error, 'admin.promptAudit.errors.loadEvents')
  } finally {
    if (revision === eventLoadRevision) loading.events = false
  }
}
function openSettings() {
  if (!serverConfig.value && !loading.config) void loadConfig()
  if (!groups.value.length || loadErrors.groups) void loadGroups()
  settingsOpen.value = true
}

function replaceDraft(value: PromptAuditDraft) { draft.value = cloneData(value) }
function setEnabled(value: boolean) {
  if (!draft.value) return
  replaceDraft({ ...draft.value, enabled: value, blocking_enabled: value ? draft.value.blocking_enabled : false })
}
function setBlocking(value: boolean) {
  if (!draft.value || !draft.value.enabled) return
  if (value && !draft.value.blocking_enabled) { showBlockingConfirmation.value = true; return }
  replaceDraft({ ...draft.value, blocking_enabled: value })
}
function confirmBlocking() {
  showBlockingConfirmation.value = false
  if (draft.value?.enabled) replaceDraft({ ...draft.value, blocking_enabled: true })
}
function resetDraft() {
  if (serverConfig.value) draft.value = cloneData(serverConfig.value)
  for (const id of Object.keys(probeResults)) delete probeResults[id]
}
function closeSettings() {
  resetDraft()
  settingsOpen.value = false
}
async function saveConfig() {
  if (!draft.value || !dirty.value || loading.saving || probingIds.value.length) return
  loading.saving = true
  try {
    const saved = await promptAuditAPI.updateConfig(buildUpdateRequest(draft.value))
    serverConfig.value = configToDraft(saved)
    draft.value = configToDraft(saved)
    appStore.showSuccess(t('admin.promptAudit.messages.saved'))
    await loadRuntime()
  } catch (error) {
    const code = extractApiErrorCode(error)
    appStore.showError(errorMessage(error, code === 'prompt_audit_config_conflict' ? 'admin.promptAudit.errors.prompt_audit_config_conflict' : 'admin.promptAudit.errors.saveConfig'))
  } finally {
    loading.saving = false
  }
}
async function runProbe(endpoint: PromptAuditEndpointDraft) {
  if (probingIds.value.includes(endpoint.id)) return
  probingIds.value = [...probingIds.value, endpoint.id]
  try {
    const result = await promptAuditAPI.probeEndpoint(endpoint)
    probeResults[endpoint.id] = result
    if (result.ok) appStore.showSuccess(t('admin.promptAudit.messages.probeSucceeded'))
    else appStore.showError(`${result.error_code || result.status}: ${result.message}`)
  } catch (error) {
    appStore.showError(errorMessage(error, 'admin.promptAudit.errors.probe'))
  } finally {
    probingIds.value = probingIds.value.filter((id) => id !== endpoint.id)
  }
}

function handleFiltersChanged(value: PromptEventFilters) {
  filters.value = cloneData(value)
  clearDeletePreview()
}
function applyEventFilters(value: PromptEventFilters) {
  filters.value = cloneData(value)
  appliedFilters.value = cloneData(value)
  events.page = 1
  selectedEventIds.value = []
  clearDeletePreview()
  void loadEvents()
}
function changePage(value: number) { events.page = value; void loadEvents() }
function changePageSize(value: number) { events.page_size = value; events.page = 1; void loadEvents() }
async function openEvent(id: number) {
  const revision = ++detailRevision
  showEventDetail.value = true
  loading.detail = true
  activeEvent.value = null
  try {
    const result = await promptAuditAPI.getEvent(id)
    if (revision === detailRevision) activeEvent.value = result
  } catch (error) {
    if (revision !== detailRevision) return
    appStore.showError(errorMessage(error, 'admin.promptAudit.errors.loadDetail'))
    showEventDetail.value = false
  } finally { if (revision === detailRevision) loading.detail = false }
}
function closeEventDetail() { detailRevision++; showEventDetail.value = false; activeEvent.value = null; loading.detail = false }
function requestSingleDelete(id: number) { deleteRequest.mode = 'single'; deleteRequest.ids = [id] }
function requestBatchDelete() { if (selectedEventIds.value.length) { deleteRequest.mode = 'batch'; deleteRequest.ids = [...selectedEventIds.value] } }
function clearDeleteRequest() { deleteRequest.mode = ''; deleteRequest.ids = [] }
async function confirmIDDelete() {
  const mode = deleteRequest.mode
  const ids = [...deleteRequest.ids]
  if (!mode || ids.length === 0 || loading.deleting || !props.active || props.settingsMode) return
  loading.deleting = true
  try {
    const result = mode === 'single' ? await promptAuditAPI.deleteEvent(ids[0]) : await promptAuditAPI.batchDeleteEvents(ids)
    clearDeleteRequest()
    appStore.showSuccess(t('admin.promptAudit.messages.deleted', { count: result.deleted_events }))
    await Promise.allSettled([loadEvents(), loadRuntime()])
  } catch (error) { appStore.showError(errorMessage(error, 'admin.promptAudit.errors.delete')) }
  finally { loading.deleting = false }
}
function clearDeletePreview() {
  deletePreviewRevision++
  deletePreview.value = null
  deletePreviewFilters.value = null
}
function requestFilterDeletePreview() {
  if (!props.active || props.settingsMode || loading.deleting) return
  clearDeletePreview()
  showFilterDelete.value = true
}
function closeFilterDelete() {
  showFilterDelete.value = false
  clearDeletePreview()
}
async function runFilterDeletePreview(value: PromptEventFilters) {
  if (loading.previewing || loading.deleting) return
  const revision = ++deletePreviewRevision
  loading.previewing = true
  try {
    const preview = await promptAuditAPI.previewDelete(value)
    if (revision !== deletePreviewRevision || !showFilterDelete.value) return
    deletePreview.value = preview
    deletePreviewFilters.value = cloneData(value)
  } catch (error) {
    if (revision !== deletePreviewRevision) return
    clearDeletePreview()
    appStore.showError(errorMessage(error, 'admin.promptAudit.errors.previewDelete'))
  } finally { loading.previewing = false }
}
async function confirmFilterDelete(filters?: PromptEventFilters) {
  if (loading.deleting || loading.previewing || !showFilterDelete.value || !props.active || props.settingsMode) return
  loading.deleting = true
  try {
    let preview = deletePreview.value
    let previewFilters = deletePreviewFilters.value ? cloneData(deletePreviewFilters.value) : null
    // 沿用已有的直接确认流程；实际删除必须使用服务端确认快照。
    if ((!preview || !previewFilters) && filters) {
      preview = await promptAuditAPI.previewDelete(filters)
      previewFilters = cloneData(filters)
    }
    if (!preview || !previewFilters || !preview.matched_count || !showFilterDelete.value || !props.active || props.settingsMode) return
    const result = await promptAuditAPI.deleteEventsByFilter(previewFilters, preview)
    closeFilterDelete()
    appStore.showSuccess(t('admin.promptAudit.messages.deleted', { count: result.deleted_events }))
    await Promise.allSettled([loadEvents(), loadRuntime()])
  } catch (error) {
    clearDeletePreview()
    appStore.showError(errorMessage(error, 'admin.promptAudit.errors.deleteConfirmation'))
  } finally { loading.deleting = false }
}
const eventsVisible = computed(() => props.active && !props.settingsMode)
watch(eventsVisible, visible => {
  if (visible && !eventListLoaded) void loadEvents()
  if (!visible) {
    closeEventDetail()
    if (!loading.deleting) {
      clearDeleteRequest()
      closeFilterDelete()
    }
  }
}, { immediate: true })
watch(() => props.active, active => {
  if (!active) {
    showBlockingConfirmation.value = false
    if (!loading.saving && !probingIds.value.length) closeSettings()
  }
})
onMounted(() => {
  void loadConfig()
  void loadRuntime()
})
onBeforeUnmount(() => { eventLoadRevision++; detailRevision++; deletePreviewRevision++ })
</script>

<template>
  <section class="audit-surface">
    <header class="audit-toolbar">
      <template v-if="settingsMode">
        <span class="audit-settings-title">{{ t('nav.promptAudit') }}</span>
        <span class="audit-form-note">{{ t('admin.securityAudit.promptModels') }}</span>
      </template>
      <AntTag v-if="runtime || serverConfig" :color="(runtime?.effective_mode ?? serverConfig?.effective_mode) === 'off' ? 'default' : 'processing'">
        {{ t('admin.promptAudit.mode.' + (runtime?.effective_mode ?? serverConfig?.effective_mode)) }}
      </AntTag>
      <div class="audit-actions audit-toolbar-end">
        <AntButton v-if="settingsMode" :aria-expanded="runtimeOpen" @click="runtimeOpen = !runtimeOpen">{{ t('admin.securityAudit.runtime') }}</AntButton>
        <AntButton v-else :loading="loading.events" @click="loadEvents">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
        </AntButton>
        <AntButton type="primary" data-test="tab-config" :loading="loading.config && !settingsOpen" @click="openSettings">
          <template #icon><SettingOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.settings') }}
        </AntButton>
      </div>
    </header>
    <template v-if="settingsMode">
      <div v-if="serverConfig" class="audit-provider-list">
        <AntTag v-for="endpoint in serverConfig.endpoints" :key="endpoint.id" :color="endpoint.enabled ? 'processing' : 'default'">
          {{ endpoint.name || endpoint.id }}<span v-if="endpoint.model"> · {{ endpoint.model }}</span>
        </AntTag>
        <AntButton v-if="!serverConfig.endpoints.length" @click="openSettings">
          Qwen3Guard · {{ t('admin.promptAudit.pool.empty') }}
        </AntButton>
      </div>
      <div v-if="runtimeOpen" class="audit-runtime">
        <RuntimeOverview :runtime="runtime" :loading="loading.runtime" :error="loadErrors.runtime" @refresh="loadRuntime" />
      </div>
    </template>
    <div v-show="!settingsMode">
      <AntAlert v-if="serverConfig?.enabled && !serverConfig.store_pass_events" data-test="pass-events-disabled-notice"
        class="audit-alert" type="info" show-icon :message="t('admin.promptAudit.events.passEventsDisabled')">
        <template #action><AntButton size="small" @click="openSettings">{{ t('admin.promptAudit.events.openConfiguration') }}</AntButton></template>
      </AntAlert>
      <EventWorkspace
        :events="events.items" :total="events.total" :page="events.page" :page-size="events.page_size"
        :filters="filters" :selected-ids="selectedEventIds" :loading="loading.events" :error="loadErrors.events" :deleting="loading.deleting" :active="eventsVisible"
        @filters-change="handleFiltersChanged" @search="applyEventFilters" @selection="selectedEventIds = $event"
        @page="changePage" @page-size="changePageSize" @view="openEvent" @delete="requestSingleDelete"
        @batch-delete="requestBatchDelete" @preview-delete="requestFilterDeletePreview"
      />
    </div>
    <PromptAuditSettingsDrawer
      :open="active && settingsOpen" :draft="draft" :groups="groups" :probe-results="probeResults" :probing-ids="probingIds"
      :configuration-error="loadErrors.config" :groups-error="loadErrors.groups" :loading="loading.config"
      :saving="loading.saving" :confirming="showBlockingConfirmation" :dirty="dirty"
      @close="closeSettings" @retry="loadConfig" @reset="resetDraft" @save="saveConfig" @update:draft="replaceDraft"
      @enabled="setEnabled" @blocking="setBlocking" @probe="runProbe"
    />
    <AuditConfirmDrawer :open="active && showBlockingConfirmation" :title="t('admin.promptAudit.blockingConfirm.title')"
      :message="t('admin.promptAudit.blockingConfirm.message')" :confirm-text="t('admin.promptAudit.blockingConfirm.confirm')"
      @confirm="confirmBlocking" @close="showBlockingConfirmation = false" />
    <AuditConfirmDrawer :open="eventsVisible && deleteRequest.mode !== ''" :busy="loading.deleting" :title="t('admin.promptAudit.events.deleteConfirmTitle')"
      :message="t('admin.promptAudit.events.deleteConfirmMessage', { count: deleteRequest.ids.length })" :confirm-text="t('common.delete')"
      @confirm="confirmIDDelete" @close="clearDeleteRequest" />
    <FilterDeleteDialog :show="eventsVisible && showFilterDelete" :initial-filters="appliedFilters" :preview="deletePreview"
      :previewing="loading.previewing" :deleting="loading.deleting" @close="closeFilterDelete"
      @preview="runFilterDeletePreview" @confirm="confirmFilterDelete" @criteria-change="clearDeletePreview" />
    <EventDetailDialog :show="eventsVisible && showEventDetail" :event="activeEvent" :loading="loading.detail" @close="closeEventDetail" />
  </section>
</template>
