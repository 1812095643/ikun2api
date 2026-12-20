<script setup lang="ts">
import { ReloadOutlined, SettingOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTag from 'ant-design-vue/es/tag'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { computed, onBeforeUnmount, shallowRef, ref, watch } from 'vue'
import { useDocumentVisibility } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import DataTable from '@/components/common/DataTable.vue'
import { opsMonitorAPI, type IncidentQuery, type MonitorHealth, type MonitorIncident, type MonitorRule } from '@/api/admin/opsMonitor'
import OpsIncidentDetail from './OpsIncidentDetail.vue'
import OpsAlertEventsCard from './OpsAlertEventsCard.vue'
import OpsIncidentStatus from './OpsIncidentStatus.vue'
import OpsIncidentHealth from './OpsIncidentHealth.vue'
import { incidentTime } from '../utils/incidentPresentation'

const props = withDefaults(defineProps<{
  filters: IncidentQuery
  refreshToken?: number
  active?: boolean
  timeRange?: string
}>(), { active: true, timeRange: '1h' })
const emit = defineEmits<{ settings: []; changeTime: [value: string]; clearScope: [] }>()
const { t, te } = useI18n(), route = useRoute(), router = useRouter()
const items = ref<MonitorIncident[]>([]), health = shallowRef<MonitorHealth | null>(null), rules = ref<MonitorRule[]>([])
const loading = shallowRef(false), error = shallowRef(''), status = shallowRef('active'), severity = shallowRef(''), rule = shallowRef('')
const healthError = shallowRef(''), updatesPending = shallowRef(false)
const model = shallowRef('')
const modelDraft = shallowRef('')
const legacy = shallowRef(false), selectedID = shallowRef(''), hasMore = shallowRef(false), next = shallowRef<{ before_time: number; before_id: string } | null>(null)
const cursors = ref<({ before_time: number; before_id: string } | undefined)[]>([undefined]), page = shallowRef(0)
const visibility = useDocumentVisibility()
let request: AbortController | null = null, sequence = 0
const columns = computed(() => [
  { key: 'severity', width: 75 }, { key: 'title', width: 210 }, { key: 'scope', width: 175 },
  { key: 'impact', width: 195 }, { key: 'status', width: 110 }, { key: 'last_fault', width: 155 }
].map(col => ({ ...col, label: t(`admin.ops.enhanced.columns.${col.key}`) })))
const statusOptions = computed(() => ['', 'active', 'acknowledged', 'silenced', 'recovering', 'resolved', 'closed'].map(value => ({ value, label: value ? t(`admin.ops.enhanced.status.${value}`) : t('admin.groups.allStatus') })))
const severityOptions = computed(() => [{ value: '', label: t('admin.ops.workspace.allSeverities') }, ...['P0', 'P1', 'P2', 'P3'].map(value => ({ value, label: value }))])
const ruleOptions = computed(() => [{ value: '', label: t('admin.ops.workspace.allRules') }, ...rules.value.map(r => ({ value: r.id, label: `${r.id} · ${te(`admin.ops.enhanced.rules.${r.id}`) ? t(`admin.ops.enhanced.rules.${r.id}`) : r.title}` }))])
const pendingOnly = computed(() => ['active', 'acknowledged', 'silenced', 'recovering'].includes(status.value))
const viewOptions = computed(() => [
  { value: 'live', label: t('admin.ops.workspace.liveEvents') },
  { value: 'legacy', label: t('admin.ops.enhanced.legacy') }
])
const timeOptions = computed(() => [
  ...['5m', '30m', '1h', '6h', '24h'].map(value => ({ value, label: t('admin.ops.timeRange.' + value) })),
  ...(props.timeRange === 'custom' ? [{ value: 'custom', label: t('admin.ops.timeRange.custom') }] : [])
])
const scoped = computed(() => !!(props.filters.platform || props.filters.group_id))

async function load(reset = false) {
  if (reset) { page.value = 0; cursors.value = [undefined]; updatesPending.value = false }
  if (legacy.value || !props.active) return
  request?.abort(); const current = ++sequence; request = new AbortController(); loading.value = true; error.value = ''
  try {
    const params = { ...props.filters, model: model.value.trim() || props.filters.model, status: status.value || undefined, severity: severity.value || undefined, rule: rule.value || undefined, ...cursors.value[page.value] }
    const signal = request.signal
    await Promise.allSettled([
      opsMonitorAPI.incidents(params, signal).then(result => {
        if (current !== sequence) return
        items.value = result.items; hasMore.value = result.has_more; next.value = { before_time: result.before_time, before_id: result.before_id }
      }).catch(e => { if (current === sequence && !signal.aborted) error.value = e?.message || t('admin.ops.enhanced.loadError') })
        .finally(() => { if (current === sequence) loading.value = false }),
      opsMonitorAPI.health(signal).then(snapshot => { if (current === sequence) { health.value = snapshot; healthError.value = '' } })
        .catch(() => { if (current === sequence && !signal.aborted) healthError.value = t('admin.ops.enhanced.healthUnavailable') })
    ])
  } catch (e: any) { if (current === sequence && e?.code !== 'ERR_CANCELED') error.value = e?.message || t('admin.ops.enhanced.loadError') }
  finally { if (current === sequence) loading.value = false }
}
function updateModelDraft(value: string) {
  modelDraft.value = value
  if (!value) model.value = ''
}
function changePage(direction: number) { if (direction > 0 && next.value) cursors.value[page.value + 1] = next.value; page.value += direction; void load() }
function open(item: MonitorIncident) {
  selectedID.value = item.id
  void router.replace({ query: { ...route.query, tab: 'incidents', incident: item.id } })
}
function close() {
  selectedID.value = ''
  const query = { ...route.query }
  delete query.incident
  void router.replace({ query: { ...query, tab: 'incidents' } })
}
watch(() => props.filters, () => void load(true), { deep: true, immediate: true })
watch(() => props.refreshToken, () => {
  if (!props.active || legacy.value || visibility.value !== 'visible') return
  if (page.value > 0) updatesPending.value = true
  else if (!loading.value) void load()
})
watch([model, status, severity, rule], () => void load(true))
watch([() => props.active, legacy], ([active, history]) => {
  if (active && !history) void load()
  else {
    sequence++
    request?.abort()
    loading.value = false
  }
})
watch(() => route.query.incident, id => { selectedID.value = typeof id === 'string' ? id : '' }, { immediate: true })
void opsMonitorAPI.config().then(data => { rules.value = data.rules }).catch(() => undefined)
onBeforeUnmount(() => { ++sequence; request?.abort() })
</script>

<template>
  <section class="ops-surface ops-list-pane" :aria-label="t('admin.ops.enhanced.title')">
    <header class="ops-list-header">
      <AntSegmented :value="legacy ? 'legacy' : 'live'" :options="viewOptions" :aria-label="t('admin.ops.enhanced.title')"
        @update:value="legacy = $event === 'legacy'" />
      <div class="ops-row">
        <AntButton v-if="!legacy" type="text" size="small" :loading="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="load()">
          <template #icon><ReloadOutlined /></template>
        </AntButton>
        <AntButton @click="emit('settings')">
          <template #icon><SettingOutlined /></template>{{ t('admin.ops.workspace.eventSettings') }}
        </AntButton>
      </div>
    </header>
    <OpsAlertEventsCard v-if="legacy" :active="active" />
    <template v-else>
      <div class="ops-list-filters">
        <div class="ops-incident-filters">
          <AntSelect v-model:value="status" :options="statusOptions" :aria-label="t('admin.ops.enhanced.state')" />
          <AntSelect v-model:value="severity" :options="severityOptions" :aria-label="t('admin.ops.enhanced.severity')" />
          <AntSelect v-model:value="rule" :options="ruleOptions" :aria-label="t('admin.ops.workspace.allRules')"
            show-search option-filter-prop="label" :dropdown-match-select-width="false" />
          <AntInput :value="modelDraft" @update:value="updateModelDraft" @blur="model = modelDraft.trim()" @press-enter="model = modelDraft.trim()"
            allow-clear :placeholder="t('admin.ops.enhanced.model')" :aria-label="t('admin.ops.enhanced.model')" :maxlength="256" />
          <AntSelect v-if="!pendingOnly" :value="timeRange" :options="timeOptions" :aria-label="t('admin.ops.systemLogs.timeRange')"
            @update:value="emit('changeTime', String($event))" />
        </div>
        <div v-if="scoped" class="ops-row">
          <AntTag v-if="filters.platform">{{ filters.platform.toUpperCase() }}</AntTag>
          <AntTag v-if="filters.group_id">{{ t('admin.ops.enhanced.group') }} #{{ filters.group_id }}</AntTag>
          <AntButton size="small" type="link" @click="emit('clearScope')">{{ t('admin.ops.workspace.clearScope') }}</AntButton>
        </div>
        <div class="ops-row ops-incident-status">
          <OpsIncidentHealth :health="health" :error="healthError" />
          <span v-if="!pendingOnly" class="ops-caption">{{ t('admin.ops.enhanced.historyScopeHint') }}</span>
          <AntButton type="link" v-if="updatesPending" @click="load(true)">{{ t('admin.ops.enhanced.returnLatest') }}</AntButton>
        </div>
        <AntAlert v-if="error" type="error" show-icon :message="error" />
      </div>
      <DataTable :columns="columns" :data="items" :loading="loading" row-key="id" clickable-rows fluid @row-click="open">
        <template #cell-severity="{ row }"><AntTag :color="row.severity === 'P0' ? 'error' : row.severity === 'P1' ? 'warning' : 'default'">{{ row.severity }}</AntTag></template>
        <template #cell-title="{ row }"><AntButton type="link" class="ops-table-link" @click.stop="open(row)">{{ te(`admin.ops.enhanced.rules.${row.rule_id}`) ? t(`admin.ops.enhanced.rules.${row.rule_id}`) : row.explanation.conclusion }}</AntButton>
          <div class="ops-caption">{{ row.rule_id }} · {{ row.id.slice(0, 8) }}</div></template>
        <template #cell-scope="{ row }">
          <span v-if="!row.model && !row.platform && !row.group_id && !row.sample?.account_id" class="ops-caption">—</span>
          <div v-if="row.model" class="ops-wrap">{{ row.model }}</div>
          <span v-if="row.platform" class="ops-caption">{{ row.platform }}</span>
          <div v-if="row.group_id" class="ops-caption">
            <RouterLink :to="{ path: '/admin/groups', query: { group_id: row.group_id } }" class="text-primary-600" @click.stop>{{ row.group_name || t('admin.ops.enhanced.missingObject') }}</RouterLink> #{{ row.group_id }}
          </div>
          <RouterLink v-if="row.sample?.account_id" :to="{ path: '/admin/accounts', query: { account_id: row.sample.account_id } }" class="text-xs text-primary-600" @click.stop>
            {{ row.sample_account_name || t('admin.ops.enhanced.missingObject') }} #{{ row.sample.account_id }} · {{ t('admin.ops.enhanced.sampleAccount') }}
          </RouterLink>
        </template>
        <template #cell-impact="{ row }"><span class="ops-caption">{{ t('admin.ops.enhanced.impact', { requests: row.request_count, accounts: row.account_count, users: row.user_count }) }}</span></template>
        <template #cell-status="{ row }"><OpsIncidentStatus :item="row" /></template>
        <template #cell-last_fault="{ row }"><span class="whitespace-nowrap text-xs tabular-nums">{{ incidentTime(row.last_fault || row.first_seen) }}</span></template>
      </DataTable>
      <footer v-if="hasMore || page" class="ops-row ops-list-footer">
        <span class="ops-caption">{{ t('connections.page', { page: page + 1 }) }}</span>
        <AntButton size="small" :disabled="page === 0 || loading" @click="changePage(-1)">{{ t('admin.ops.enhanced.previous') }}</AntButton>
        <AntButton size="small" :disabled="!hasMore || loading" @click="changePage(1)">{{ t('admin.ops.enhanced.next') }}</AntButton>
      </footer>
    </template>
    <OpsIncidentDetail v-if="active && selectedID" :id="selectedID" :refresh-token="refreshToken" @close="close" @changed="load()" />
  </section>
</template>
