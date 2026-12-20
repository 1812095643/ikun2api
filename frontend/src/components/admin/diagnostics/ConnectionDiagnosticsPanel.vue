<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { ArrowLeftOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import ConnectionTimeline from './ConnectionTimeline.vue'
import { useConnectionDiagnostics } from '@/composables/useConnectionDiagnostics'
import type { ConnectionQuery } from '@/api/admin/connectionDiagnostics'
import { formatTraceDuration } from './tracePresentation'

const props = defineProps<{ initial: ConnectionQuery; fromPlatform?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const { result, selected, loading, detailLoading, error, detailError, cursors, load, open, close } = useConnectionDiagnostics()
const start = shallowRef(dayjs())
const end = shallowRef(dayjs())
const draft = ref<ConnectionQuery>({ ...props.initial })
const applied = shallowRef<ConnectionQuery>()
const invalidRange = ref(false)
const inheritedRangeCapped = ref(false)
const MAX_RANGE_MS = 7 * 86400000
const states = ['completed', 'failed', 'client_disconnected', 'downstream_write_failed', 'incomplete', 'unknown', 'websocket_closed']
const stateOptions = computed(() => [{ value: '', label: t('connections.all') }, ...states.map(value => ({ value, label: t('connections.states.' + value) }))])
const transportOptions = computed(() => ['all', 'http', 'websocket'].map(key => ({ value: key === 'all' ? '' : key, label: t('connections.' + key) })))
const columns = computed<Column[]>(() => [
  { key: 'started_at', label: t('connections.time'), width: 148 },
  { key: 'request_id', label: t('connections.request'), width: 225 },
  { key: 'account_id', label: t('connections.account'), width: 85 },
  { key: 'model', label: t('connections.model'), width: 152 },
  { key: 'state', label: t('connections.state'), width: 115 },
  { key: 'first_byte_ms', label: t('connections.firstByte'), width: 108, align: 'right' },
  { key: 'first_token_ms', label: t('connections.firstToken'), width: 84, align: 'right' },
  { key: 'total_ms', label: t('connections.duration'), width: 90, align: 'right' }
])
const dropped = computed(() => (result.value?.health?.dropped ?? 0) + (result.value?.health?.write_failed ?? 0))
const stateLabel = (value: string) => te('connections.states.' + value) ? t('connections.states.' + value) : t('connections.states.unknown')
const stateColor = (state: string) => ['completed', 'websocket_closed'].includes(state) ? 'success' : state === 'unknown' ? 'default' : 'warning'

function normalizeId(value?: number) {
  return value && Number.isSafeInteger(value) && value > 0 ? value : undefined
}

async function search(direct = false) {
  invalidRange.value = !start.value?.isBefore(end.value) || end.value.diff(start.value) > MAX_RANGE_MS
  if (invalidRange.value) return
  if (!direct) inheritedRangeCapped.value = false
  const query = {
    ...draft.value,
    start_time: start.value.toISOString(), end_time: end.value.toISOString(),
    request_id: draft.value.request_id?.trim() || undefined,
    model: draft.value.model?.trim() || undefined,
    state: draft.value.state || undefined, transport: draft.value.transport || undefined,
    account_id: normalizeId(draft.value.account_id), user_id: normalizeId(draft.value.user_id),
    group_id: normalizeId(draft.value.group_id)
  }
  applied.value = query
  await load(query)
  if (direct && applied.value === query && query.request_id && result.value?.items?.length === 1 && !result.value.next_cursor) {
    void open(result.value.items[0])
  }
}
function reset() {
  end.value = dayjs()
  start.value = end.value.subtract(1, 'hour')
  draft.value = { start_time: start.value.toISOString(), end_time: end.value.toISOString() }
  void search()
}
function page(direction: 'previous' | 'next') {
  if (applied.value) void load(applied.value, direction)
}
watch(() => props.initial, initial => {
  close()
  start.value = dayjs(initial.start_time)
  end.value = dayjs(initial.end_time)
  inheritedRangeCapped.value = end.value.diff(start.value) > MAX_RANGE_MS
  if (inheritedRangeCapped.value) start.value = end.value.subtract(MAX_RANGE_MS, 'millisecond')
  draft.value = { ...initial }
  void search(true)
}, { immediate: true })
onScopeDispose(() => { applied.value = undefined })
</script>

<template>
  <BusinessDrawer open :title="t(selected ? 'connections.detail' : 'connections.title')" :width="1100" class="ops-drawer" @close="emit('close')">
    <div v-if="selected" class="ops-field-stack">
      <div class="ops-row">
        <AntButton type="text" @click="close">
          <template #icon><ArrowLeftOutlined /></template>{{ t('admin.ops.errorDetail.backToList') }}
        </AntButton>
        <AntTag :color="stateColor(selected.state)">{{ stateLabel(selected.state) }}</AntTag>
        <span class="ops-wrap">{{ selected.model }} · {{ selected.transport?.toUpperCase() }} {{ selected.path }}</span>
        <span v-if="selected.status">HTTP {{ selected.status }}</span>
        <span class="ops-caption">{{ new Date(selected.started_at).toLocaleString() }}</span>
      </div>
      <AntSpin v-if="detailLoading" />
      <AntAlert v-else-if="detailError" show-icon type="error" :message="t('connections.loadError')">
        <template #action><AntButton size="small" @click="open(selected)">{{ t('connections.refresh') }}</AntButton></template>
      </AntAlert>
      <ConnectionTimeline v-else :row="selected" />
    </div>
    <div v-show="!selected" class="ops-field-stack">
      <form class="ops-field-stack" :aria-label="t('admin.ops.connectionFilters')" @submit.prevent="search()">
        <div class="trace-time">
          <label>{{ t('connections.start') }}<AntDatePicker v-model:value="start" show-time :allow-clear="false" /></label>
          <label>{{ t('connections.end') }}<AntDatePicker v-model:value="end" show-time :allow-clear="false" /></label>
          <label>{{ t('connections.request') }}<AntInput v-model:value="draft.request_id" :aria-label="t('connections.request')" allow-clear :maxlength="128" /></label>
        </div>
        <div class="ops-fields">
          <label>{{ t('connections.state') }}<AntSelect :value="draft.state ?? ''" @update:value="draft.state = String($event)" :options="stateOptions" :dropdown-match-select-width="false" /></label>
          <label>{{ t('connections.transport') }}<AntSelect :value="draft.transport ?? ''" @update:value="draft.transport = String($event)" :options="transportOptions" /></label>
          <label>{{ t('connections.model') }}<AntInput v-model:value="draft.model" allow-clear :maxlength="256" /></label>
          <label>{{ t('connections.account') }}<AntInputNumber v-model:value="draft.account_id" :min="1" :precision="0" :controls="false" /></label>
          <label>{{ t('connections.user') }}<AntInputNumber v-model:value="draft.user_id" :min="1" :precision="0" :controls="false" /></label>
          <label>{{ t('connections.group') }}<AntInputNumber v-model:value="draft.group_id" :min="1" :precision="0" :controls="false" /></label>
        </div>
        <div v-if="inheritedRangeCapped" class="ops-caption">{{ t('admin.ops.connectionRangeCapped') }}</div>
        <div class="ops-row">
          <span v-if="fromPlatform" class="ops-caption">{{ t('admin.ops.connectionScope') }}</span>
          <span v-if="dropped" class="text-amber-600">{{ t('connections.dropped', { count: dropped }) }}</span>
          <AntButton class="ml-auto" @click="reset">{{ t('common.reset') }}</AntButton>
          <AntButton type="primary" html-type="submit" :loading="loading"><template #icon><SearchOutlined /></template>{{ t('connections.search') }}</AntButton>
        </div>
      </form>
      <AntAlert v-if="invalidRange || error" show-icon :type="invalidRange ? 'warning' : 'error'" :message="t(invalidRange ? 'connections.invalidRange' : 'connections.loadError')" />
      <DataTable v-if="!error && !invalidRange" :data="result?.items ?? []" :columns="columns" :loading="loading" row-key="trace_id" clickable-rows @row-click="open">
        <template #cell-started_at="{ row }">{{ new Date(row.started_at).toLocaleString() }}</template>
        <template #cell-request_id="{ row }">
          <AntButton type="link" class="ops-wrap" @click.stop="open(row)">{{ row.request_id || row.trace_id }}</AntButton>
          <div class="ops-caption ops-wrap">{{ row.transport === 'websocket' ? 'WS' : 'HTTP' }} · {{ row.path }}</div>
        </template>
        <template #cell-account_id="{ row }">{{ row.account_id || '—' }}</template>
        <template #cell-model="{ row }"><span class="ops-wrap">{{ row.model || '—' }}</span></template>
        <template #cell-state="{ row }"><AntTag :color="stateColor(row.state)">{{ stateLabel(row.state) }}</AntTag></template>
        <template #cell-first_byte_ms="{ row }">{{ formatTraceDuration(row.first_byte_ms) }}</template>
        <template #cell-first_token_ms="{ row }"><span :class="{ 'text-amber-600': row.first_token_ms >= 5000 }">{{ formatTraceDuration(row.first_token_ms) }}</span></template>
        <template #cell-total_ms="{ row }">{{ formatTraceDuration(row.total_ms) }}</template>
        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('connections.empty')" /></template>
      </DataTable>
      <footer v-if="result && !invalidRange && (result.next_cursor || cursors.length > 1)" class="ops-row ops-pagination">
        <span class="ops-caption">{{ t('connections.page', { page: cursors.length }) }}</span>
        <AntButton :disabled="loading || cursors.length <= 1" @click="page('previous')">{{ t('connections.previous') }}</AntButton>
        <AntButton :disabled="loading || !result.next_cursor" @click="page('next')">{{ t('connections.next') }}</AntButton>
      </footer>
    </div>
  </BusinessDrawer>
</template>

<style scoped>
.trace-time { display: grid; gap: 12px; grid-template-columns: 225px 225px minmax(0, 1fr); }
@media (max-width: 750px) {
  .trace-time { grid-template-columns: minmax(0, 1fr); }
}
</style>
