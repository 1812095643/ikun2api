<template>
  <div class="min-w-0" :class="flat ? '' : 'card overflow-hidden'">
    <div
      v-if="showIpGeoToolbar && currentPageIps.length"
      class="usage-ip-toolbar"
    >
      <span v-if="pendingIpCount > 0" class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('usage.ipGeo.pending', { count: pendingIpCount }) }}
      </span>
      <AntButton
        size="small" type="link" :loading="ipGeoBatchLoading"
        :disabled="ipGeoBatchLoading || pendingIpCount === 0"
        @click="handleBatchFetchIpGeo"
      >
        {{ ipGeoBatchLoading ? t('usage.ipGeo.batchFetching') : t('usage.ipGeo.batchFetch') }}
      </AntButton>
    </div>
    <div class="min-w-0">
      <DataTable
        class="usage-log-table"
        :columns="layoutColumns"
        :fixed-width="tableWidth"
        :estimate-row-height="68"
        :data="data"
        :loading="loading"
        :server-side-sort="serverSideSort"
        :default-sort-key="defaultSortKey"
        :default-sort-order="defaultSortOrder"
        @sort="(key, order) => $emit('sort', key, order)"
      >
        <template #cell-user="{ row }">
          <div class="usage-user-cell text-sm">
            <UsageUserMenu
              v-if="row.user?.email"
              :email="row.user.email"
              @select="action => action === 'balance' ? $emit('userClick', row.user_id, row.user.email) : $emit('userAction', action, row.user_id, row.user.email)"
            />
            <span v-else class="font-medium text-gray-900 dark:text-white">-</span>
            <div class="flex flex-wrap items-center gap-1 text-xs">
              <span class="text-gray-500 dark:text-gray-400">#{{ row.user_id }}</span>
              <span v-if="row.user?.deleted_at" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30">
                {{ t('admin.usage.userDeletedBadge') }}
              </span>
            </div>
          </div>
        </template>

        <template #cell-username="{ row }">
          <span v-if="row.user?.username?.trim()" class="text-sm text-gray-900 dark:text-white">{{ row.user.username.trim() }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-api_key="{ row }">
          <span class="text-sm text-gray-900 dark:text-white">{{ row.api_key?.name || '-' }}</span>
        </template>

        <template #cell-account="{ row }">
          <span class="text-sm text-gray-900 dark:text-white">{{ row.account?.name || '-' }}</span>
        </template>

        <template #cell-model="{ row }">
          <div class="space-y-0.5 text-xs">
            <div v-if="row.model_mapping_chain && row.model_mapping_chain.includes('→')" class="space-y-0.5">
              <div v-for="(step, i) in row.model_mapping_chain.split('→')" :key="i"
                   class="break-all"
                   :class="i === 0 ? 'font-medium text-gray-900 dark:text-white' : 'text-gray-500 dark:text-gray-400'"
                   :style="i > 0 ? `padding-left: ${i * 0.75}rem` : ''">
                <span v-if="i > 0" class="mr-0.5">↳</span>{{ step }}
              </div>
            </div>
            <div v-else-if="row.upstream_model && row.upstream_model !== row.model" class="space-y-0.5">
              <div class="break-all font-medium text-gray-900 dark:text-white">
                {{ row.model }}
              </div>
              <div class="break-all text-gray-500 dark:text-gray-400">
                <span class="mr-0.5">↳</span>{{ row.upstream_model }}
              </div>
            </div>
            <div v-else-if="row.response_model && row.response_model !== row.model" class="space-y-0.5">
              <div class="break-all font-medium text-gray-900 dark:text-white">
                {{ row.model }}
              </div>
              <div class="break-all text-gray-500 dark:text-gray-400" :title="t('usage.responseModel')">
                <span class="mr-0.5">↳</span>{{ row.response_model }}
              </div>
            </div>
            <span v-else class="font-medium text-gray-900 dark:text-white">{{ row.model }}</span>
            <div
              v-if="row.upstream_model_mismatch === true && row.upstream_response_model"
              class="break-all pl-3 text-[11px]"
              :class="isLikelyModelVariant(row) ? 'text-amber-600 dark:text-amber-400' : 'text-orange-600 dark:text-orange-400'"
              :title="modelAuditTitle(row)"
            >
              <span class="mr-1">↳ {{ t('usage.upstreamResponseModel') }}:</span>{{ row.upstream_response_model }}
              <span
                class="ml-1 inline-flex rounded px-1 py-px text-[10px] font-medium ring-1 ring-inset"
                :class="isLikelyModelVariant(row)
                  ? 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30'
                  : 'bg-orange-50 text-orange-700 ring-orange-200 dark:bg-orange-500/10 dark:text-orange-300 dark:ring-orange-500/30'"
              >
                {{ isLikelyModelVariant(row) ? t('usage.modelVariant') : t('usage.modelMismatch') }}
              </span>
            </div>
          </div>
        </template>

        <template #cell-reasoning_effort="{ row }">
          <div v-if="hasReasoningEffortMapping(row)" data-testid="reasoning-effort-cell" class="space-y-0.5 text-xs"
            :title="usesCodexUltraEffort(row.upstream_model || row.model, row.upstream_reasoning_effort) ? t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' }) : undefined">
            <div class="font-medium text-gray-900 dark:text-white">
              {{ formatReasoningEffort(row.reasoning_effort) }}
            </div>
            <div class="text-gray-500 dark:text-gray-400">
              <span class="mr-0.5">↳</span>{{ formatReasoningEffort(row.upstream_reasoning_effort) }}
            </div>
          </div>
          <span v-else data-testid="reasoning-effort-cell" class="text-sm text-gray-900 dark:text-white"
            :title="usesCodexUltraEffort(row.upstream_model || row.model, row.reasoning_effort) ? t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' }) : undefined">
            {{ formatReasoningEffort(row.reasoning_effort) }}
          </span>
          <HelpTooltip v-if="usesCodexUltraEffort(row.upstream_model || row.model, row.upstream_reasoning_effort || row.reasoning_effort)"
            trigger="click" :content="t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' })">
            <template #trigger>
              <button type="button" class="inline-flex h-6 w-6 items-center justify-center rounded text-gray-400 hover:text-primary-600 focus-visible:ring-2 focus-visible:ring-primary-500"
                :aria-label="t('openaiServiceTiers.ultraHelp')"><Icon name="infoCircle" size="sm" /></button>
            </template>
          </HelpTooltip>
        </template>

        <template #cell-endpoint="{ row }">
          <div class="space-y-0.5 text-xs">
            <div class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.inbound') }}:</span>
              <span class="ml-1">{{ row.inbound_endpoint?.trim() || '-' }}</span>
            </div>
            <div v-if="showUpstreamEndpoint" class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.upstream') }}:</span>
              <span class="ml-1">{{ row.upstream_endpoint?.trim() || '-' }}</span>
            </div>
          </div>
        </template>

        <template #cell-group="{ row }">
          <span v-if="row.group" class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium bg-indigo-100 text-indigo-800 dark:bg-indigo-900 dark:text-indigo-200">
            {{ row.group.name }}
          </span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-stream="{ row }">
          <div class="flex flex-wrap items-center gap-1">
            <span data-testid="request-type-badge" class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getRequestTypeBadgeClass(row)">
              {{ getRequestTypeLabel(row) }}
            </span>
            <span
              v-if="row.native_compaction_v2"
              data-testid="native-compaction-badge"
              class="inline-flex items-center rounded bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-800 dark:bg-teal-900 dark:text-teal-200"
            >
              {{ t('usage.nativeCompactionV2') }}
            </span>
          </div>
        </template>

        <template #cell-billing_mode="{ row }">
          <span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getBillingModeBadgeClass(getDisplayBillingMode(row))">
            {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
          </span>
        </template>

        <template #cell-tokens="{ row }">
          <!-- 图片生成请求（仅按次计费时显示图片格式） -->
          <div v-if="isImageUsage(row)" class="flex flex-wrap items-center gap-1.5">
            <svg class="h-4 w-4 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
            </svg>
            <span class="font-medium text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
            <span class="text-gray-400">({{ formatImageBillingSize(row, t) }})</span>
          </div>
          <!-- Token 请求 -->
          <UsageTokenCounts v-else :row="row" show-cache-rate>
            <template #details>
              <UsageDetailsTooltip :label="t('usage.tokenDetails')"
                :open="activeDetail?.kind === 'token' && activeDetail.id === row.id"
                @open-change="setActiveDetail(row.id, 'token', $event)">
                <UsageTokenDetails :row="row" />
              </UsageDetailsTooltip>
            </template>
          </UsageTokenCounts>
        </template>

        <template #cell-cost="{ row }">
          <div class="inline-flex flex-col items-start gap-0.5 text-sm leading-tight" data-testid="usage-cost-cell">
            <div class="flex flex-wrap items-center gap-1 leading-4">
              <span class="font-medium text-green-600 dark:text-green-400">${{ row.actual_cost?.toFixed(6) || '0.000000' }}</span>
              <span
                v-if="row.long_context_billing_applied"
                data-testid="long-context-billing-marker"
                class="inline-flex items-center rounded px-1 py-px text-[10px] font-semibold leading-tight bg-amber-100 text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/20 dark:text-amber-300 dark:ring-amber-500/30"
              >x2</span>
              <UsageDetailsTooltip :label="t('usage.costDetails')"
                :open="activeDetail?.kind === 'cost' && activeDetail.id === row.id"
                @open-change="setActiveDetail(row.id, 'cost', $event)">
                <UsageCostDetails :row="row" :show-account-billing="showAccountBilling" />
              </UsageDetailsTooltip>
            </div>
            <div v-if="showAccountBilling && row.account_rate_multiplier != null" class="text-[11px] leading-3 text-orange-500 dark:text-orange-400">
              A ${{ getAccountBilledCost(row).toFixed(6) }}
            </div>
            <UsageServiceTierBadge :row="row" />
          </div>
        </template>

        <template #cell-latency="{ row }">
          <UsageLatencyCell class="usage-log-latency" :row="row" />
        </template>

        <template #cell-created_at="{ value }">
          <time :datetime="value" class="text-xs tabular-nums text-gray-600 dark:text-gray-400">{{ formatDateTime(value) }}</time>
        </template>

        <template #cell-request_id="{ row }">
          <div v-if="row.request_id" class="flex min-w-0 items-center gap-1.5">
            <span class="min-w-0 break-all font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.request_id">
              {{ row.request_id }}
            </span>
            <button
              type="button"
              class="shrink-0 rounded p-0.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
              :class="copiedRequestId === row.request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyRequestId(row.request_id)"
            >
              <Icon :name="copiedRequestId === row.request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-upstream_request_id="{ row }">
          <div v-if="row.upstream_request_id" class="flex min-w-0 items-center gap-1.5">
            <span class="min-w-0 break-all font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.upstream_request_id">
              {{ row.upstream_request_id }}
            </span>
            <button
              type="button"
              class="shrink-0 rounded p-0.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
              :class="copiedRequestId === row.upstream_request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.upstream_request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyUpstreamRequestId(row.upstream_request_id)"
            >
              <Icon :name="copiedRequestId === row.upstream_request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-user_agent="{ row }">
          <span v-if="row.user_agent" class="block text-xs text-gray-600 dark:text-gray-400" :title="row.user_agent">{{ row.user_agent }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-ip_address="{ row }">
          <div v-if="row.ip_address">
            <span class="font-mono text-xs text-gray-600 dark:text-gray-400">{{ row.ip_address }}</span>
            <IpGeoCell class="usage-ip-geo" :ip="row.ip_address" />
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('usage.noRecords')" /></template>
      </DataTable>
    </div>
  </div>

</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import { useAppStore } from '@/stores/app'
import { formatDateTime, formatReasoningEffort, reasoningEffortValuesEqual } from '@/utils/format'
import { usesCodexUltraEffort } from '@/utils/ultraWorkflow'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import { getAccountBilledCost } from '@/utils/usagePricing'
import { resolveUsageRequestType } from '@/utils/usageRequestType'
import UsageTokenCounts from '@/components/usage/UsageTokenCounts.vue'
import UsageTokenDetails from '@/components/usage/UsageTokenDetails.vue'
import UsageCostDetails from '@/components/usage/UsageCostDetails.vue'
import UsageDetailsTooltip from '@/components/usage/UsageDetailsTooltip.vue'
import UsageLatencyCell from '@/components/usage/UsageLatencyCell.vue'
import UsageServiceTierBadge from '@/components/usage/UsageServiceTierBadge.vue'
import UsageUserMenu from './UsageUserMenu.vue'
import {
  getBillingModeLabel,
  getBillingModeBadgeClass,
  isImageUsage,
  getDisplayBillingMode,
} from '@/utils/billingMode'
import { formatImageBillingSize } from '@/utils/imageUsage'


import DataTable from '@/components/common/DataTable.vue'
import IpGeoCell from '@/components/common/IpGeoCell.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchBatch, getEntry } from '@/utils/ipGeoLookup'
import type { AdminUsageLog } from '@/types'
import type { Column } from '@/components/common/types'

interface Props {
  data: AdminUsageLog[]
  loading?: boolean
  columns: Column[]
  serverSideSort?: boolean
  defaultSortKey?: string
  defaultSortOrder?: 'asc' | 'desc'
  showAccountBilling?: boolean
  showUpstreamEndpoint?: boolean
  /** 嵌入统一卡片内使用：去掉自身卡片外观 */
  flat?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  loading: false,
  serverSideSort: false,
  defaultSortKey: '',
  defaultSortOrder: 'asc',
  showAccountBilling: true,
  showUpstreamEndpoint: true,
  flat: false
})
const emit = defineEmits<{
  userClick: [userID: number, email?: string]
  userAction: [action: 'usage' | 'notify', userID: number, email: string]
  sort: [key: string, order: 'asc' | 'desc']
  ipGeoBatchFailed: []
}>()
const { t } = useI18n()
const appStore = useAppStore()
const copiedRequestId = ref<string | null>(null)
const showAccountBilling = props.showAccountBilling
const showUpstreamEndpoint = props.showUpstreamEndpoint
const ipGeoBatchLoading = ref(false)

// 两端共用列宽，切换筛选、分页或遇到超长内容时不重新计算列的尺寸。
const USAGE_COLUMN_WIDTHS: Record<string, number> = {
  user: 192,
  username: 112,
  api_key: 112,
  account: 132,
  model: 144,
  reasoning_effort: 80,
  endpoint: 96,
  group: 84,
  stream: 64,
  billing_mode: 76,
  tokens: 192,
  cost: 128,
  latency: 108,
  created_at: 116,
  request_id: 208,
  upstream_request_id: 208,
  user_agent: 240,
  ip_address: 112,
}
const ADMIN_USAGE_COLUMN_WIDTHS: Record<string, number> = { endpoint: 160, ip_address: 124 }
const layoutColumns = computed(() => props.columns.map(column => ({
  ...column,
  width: (props.showUpstreamEndpoint ? ADMIN_USAGE_COLUMN_WIDTHS[column.key] : undefined)
    ?? USAGE_COLUMN_WIDTHS[column.key] ?? 128,
})))
const tableWidth = computed(() => layoutColumns.value.reduce((total, column) => total + column.width, 0))

const showIpGeoToolbar = computed(() => props.columns.some((col) => col.key === 'ip_address'))
const hasReasoningEffortMapping = (row: AdminUsageLog): boolean => {
  const requested = row.reasoning_effort?.trim() || ''
  const forwarded = row.upstream_reasoning_effort?.trim() || ''
  return requested !== '' && forwarded !== '' && !reasoningEffortValuesEqual(requested, forwarded)
}

const sentUpstreamModel = (row: AdminUsageLog): string => row.upstream_model?.trim() || row.model?.trim() || ''

const normalizeModelVariant = (model: string): string => model
  .trim()
  .toLowerCase()
  .replace(/-latest$/, '')
  .replace(/-\d{4}-\d{2}-\d{2}$/, '')
  .replace(/-\d{8}$/, '')

const isLikelyModelVariant = (row: AdminUsageLog): boolean => {
  const sent = sentUpstreamModel(row)
  const response = row.upstream_response_model?.trim() || ''
  return sent !== '' && response !== '' && normalizeModelVariant(sent) === normalizeModelVariant(response)
}

const modelAuditTitle = (row: AdminUsageLog): string => [
  `${t('usage.requestedModel')}: ${row.model || '-'}`,
  `${t('usage.sentUpstreamModel')}: ${sentUpstreamModel(row) || '-'}`,
  `${t('usage.upstreamResponseModel')}: ${row.upstream_response_model || '-'}`,
].join('\n')

const currentPageIps = computed(() =>
  Array.from(new Set(props.data.map((row) => row.ip_address).filter((ip): ip is string => Boolean(ip))))
)

const pendingIpCount = computed(() => {
  if (!showIpGeoToolbar.value) return 0
  return currentPageIps.value.filter((ip) => {
    const status = getEntry(ip).status
    return status === 'idle' || status === 'error'
  }).length
})

const handleBatchFetchIpGeo = async () => {
  ipGeoBatchLoading.value = true
  try {
    const ok = await fetchBatch(currentPageIps.value)
    if (!ok) emit('ipGeoBatchFailed')
  } finally {
    ipGeoBatchLoading.value = false
  }
}

const copyIdentifier = async (value: string, copiedMessage: string) => {
  try {
    await navigator.clipboard.writeText(value)
    copiedRequestId.value = value
    appStore.showSuccess(copiedMessage)
    window.setTimeout(() => {
      if (copiedRequestId.value === value) copiedRequestId.value = null
    }, 2000)
  } catch {
    appStore.showError(t('common.copyFailed'))
  }
}

const copyRequestId = (requestId: string) => copyIdentifier(requestId, t('admin.usage.requestIdCopied'))
const copyUpstreamRequestId = (upstreamRequestId: string) =>
  copyIdentifier(upstreamRequestId, t('admin.usage.upstreamRequestIdCopied'))

type DetailKind = 'token' | 'cost'
const activeDetail = ref<{ id: number; kind: DetailKind }>()

function setActiveDetail(id: number, kind: DetailKind, open: boolean) {
  if (open) activeDetail.value = { id, kind }
  else if (activeDetail.value?.kind === kind && activeDetail.value.id === id) activeDetail.value = undefined
}

const getRequestTypeLabel = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return t('usage.cyber')
  if (requestType === 'live') return t('usage.live')
  if (requestType === 'ws_v2') return t('usage.ws')
  if (requestType === 'stream') return t('usage.stream')
  if (requestType === 'sync') return t('usage.sync')
  return t('usage.unknown')
}

const getRequestTypeBadgeClass = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200'
  if (requestType === 'live') return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200'
  if (requestType === 'ws_v2') return 'bg-violet-100 text-violet-800 dark:bg-violet-900 dark:text-violet-200'
  if (requestType === 'stream') return 'bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-200'
  if (requestType === 'sync') return 'bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-200'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-900 dark:text-amber-200'
}



</script>

<style scoped>
.usage-ip-toolbar {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 8px;
  padding: 4px 10px;
  border-block-end: 1px solid var(--ikun-line, #e8e8e8);
}
.usage-log-table :deep(.ant-table-thead > tr > th) {
  padding: 10px 8px;
  line-height: 18px;
  overflow-wrap: anywhere;
}
.usage-log-table :deep(.ant-table-tbody > tr.ant-table-row > td) {
  padding: 7px 8px;
  vertical-align: middle;
  line-height: 18px;
}
.usage-log-table :deep(.usage-log-latency) { white-space: normal; }
.usage-log-table :deep(.usage-log-latency > .grid) {
  min-width: 0;
  grid-template-columns: max-content minmax(0, 1fr);
  column-gap: 4px;
}
.usage-log-table :deep(.usage-ip-geo > .truncate) {
  white-space: normal;
  overflow: visible;
  text-align: start;
}
.usage-user-cell {
  display: grid;
  min-width: 0;
  gap: 2px;
}
.usage-user-cell :deep(.user-email-menu),
.usage-user-cell :deep(.select-value) {
  min-width: 0;
}
.usage-user-cell :deep(.select-value),
.usage-user-cell :deep(.select-value > span) {
  white-space: normal;
  overflow: visible;
  overflow-wrap: anywhere;
  text-overflow: clip;
}
</style>
