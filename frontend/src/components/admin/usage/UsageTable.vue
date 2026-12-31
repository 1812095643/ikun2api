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
        ref="usageTable"
        class="usage-log-table"
        :class="{ 'usage-log-table-fit': !columnLayout.overflowing }"
        :columns="columnLayout.columns"
        :fixed-width="columnLayout.width || undefined"
        :sticky-first-column="columnLayout.overflowing && columns.length > 1"
        :estimate-row-height="67"
        :data="data"
        :loading="loading"
        :server-side-sort="serverSideSort"
        :default-sort-key="defaultSortKey"
        :default-sort-order="defaultSortOrder"
        @sort="(key, order) => $emit('sort', key, order)"
      >
        <template #cell-user="{ row }">
          <div class="usage-user-cell text-sm" :title="row.user?.email">
            <UsageUserMenu
              v-if="row.user?.email"
              :email="row.user.email"
              @select="action => action === 'balance' ? $emit('userClick', row.user_id, row.user.email) : $emit('userAction', action, row.user_id, row.user.email)"
            />
            <span v-else class="font-medium text-gray-900 dark:text-white">-</span>
            <div class="usage-log-user-meta flex items-center gap-1 text-xs">
              <span class="usage-log-one-line text-gray-500 dark:text-gray-400">#{{ row.user_id }}</span>
              <span v-if="row.user?.deleted_at" class="usage-log-one-line rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30">
                {{ t('admin.usage.userDeletedBadge') }}
              </span>
            </div>
          </div>
        </template>

        <template #cell-username="{ row }">
          <span v-if="row.user?.username?.trim()" class="usage-log-text text-sm text-gray-900 dark:text-white"
            :title="row.user.username.trim()">{{ row.user.username.trim() }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-api_key="{ row }">
          <span class="usage-log-text text-sm text-gray-900 dark:text-white" :title="row.api_key?.name">{{ row.api_key?.name || '-' }}</span>
        </template>

        <template #cell-account="{ row }">
          <span class="usage-log-text text-sm text-gray-900 dark:text-white" :title="row.account?.name">{{ row.account?.name || '-' }}</span>
        </template>

        <template #cell-model="{ row }">
          <div class="usage-log-model text-xs" :title="modelTitle(row)">
            <div class="usage-log-text font-medium text-gray-900 dark:text-white"
              :class="{'usage-log-two-lines': mappedModel(row) || hasModelAudit(row), 'usage-log-one-line': mappedModel(row) && hasModelAudit(row)}">
              {{ row.model_mapping_chain?.includes('→') ? row.model_mapping_chain.split('→', 1)[0] : row.model }}
            </div>
            <div v-if="mappedModel(row)" class="usage-log-one-line text-gray-500 dark:text-gray-400">
              <span class="mr-0.5">↳</span>{{ mappedModel(row) }}
            </div>
            <div
              v-if="hasModelAudit(row)"
              class="usage-log-model-audit text-[11px]"
              :class="isLikelyModelVariant(row) ? 'text-amber-600 dark:text-amber-400' : 'text-orange-600 dark:text-orange-400'"
            >
              <span class="usage-log-one-line">↳ {{ row.upstream_response_model }}</span>
              <span
                class="usage-log-one-line rounded px-1 py-px text-[10px] font-medium ring-1 ring-inset"
                :class="isLikelyModelVariant(row)
                  ? 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30'
                  : 'bg-orange-50 text-orange-700 ring-orange-200 dark:bg-orange-500/10 dark:text-orange-300 dark:ring-orange-500/30'"
                :title="t(isLikelyModelVariant(row) ? 'usage.modelVariant' : 'usage.modelMismatch')"
              >
                {{ isLikelyModelVariant(row) ? t('usage.modelVariant') : t('usage.modelMismatch') }}
              </span>
            </div>
          </div>
        </template>

        <template #cell-reasoning_effort="{ row }">
          <div class="usage-log-reasoning" data-testid="reasoning-effort-cell">
            <div v-if="hasReasoningEffortMapping(row)" class="min-w-0 text-xs"
              :title="usesCodexUltraEffort(row.upstream_model || row.model, row.upstream_reasoning_effort) ? t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' }) : undefined">
              <div class="usage-log-one-line font-medium text-gray-900 dark:text-white">
                {{ formatReasoningEffort(row.reasoning_effort) }}
              </div>
              <div class="usage-log-one-line text-gray-500 dark:text-gray-400">
                <span class="mr-0.5">↳</span>{{ formatReasoningEffort(row.upstream_reasoning_effort) }}
              </div>
            </div>
            <span v-else class="usage-log-text text-sm text-gray-900 dark:text-white"
              :title="usesCodexUltraEffort(row.upstream_model || row.model, row.reasoning_effort) ? t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' }) : undefined">
              {{ formatReasoningEffort(row.reasoning_effort) }}
            </span>
            <HelpTooltip v-if="usesCodexUltraEffort(row.upstream_model || row.model, row.upstream_reasoning_effort || row.reasoning_effort)"
              trigger="click" :content="t('openaiServiceTiers.ultraWorkflowHint', { effort: 'xhigh' })">
              <template #trigger>
                <button type="button" class="inline-flex size-4 shrink-0 items-center justify-center rounded text-gray-400 hover:text-primary-600 focus-visible:ring-2 focus-visible:ring-primary-500"
                  :aria-label="t('openaiServiceTiers.ultraHelp')"><Icon name="infoCircle" size="sm" /></button>
              </template>
            </HelpTooltip>
          </div>
        </template>

        <template #cell-endpoint="{ row }">
          <div class="usage-log-endpoints text-xs text-gray-700 dark:text-gray-300">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.inbound') }}:</span>
            <span class="usage-log-one-line" :title="row.inbound_endpoint?.trim()">{{ row.inbound_endpoint?.trim() || '-' }}</span>
            <template v-if="showUpstreamEndpoint">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.upstream') }}:</span>
              <span class="usage-log-one-line" :title="row.upstream_endpoint?.trim()">{{ row.upstream_endpoint?.trim() || '-' }}</span>
            </template>
          </div>
        </template>

        <template #cell-group="{ row }">
          <span v-if="row.group" class="usage-log-group items-center rounded px-2 py-px text-xs font-medium bg-indigo-100 text-indigo-800 dark:bg-indigo-900 dark:text-indigo-200">
            <span class="usage-log-text" :title="row.group.name">{{ row.group.name }}</span>
          </span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-stream="{ row }">
          <div class="usage-log-request-type">
            <span data-testid="request-type-badge" class="usage-log-badge rounded px-2 py-0.5 text-xs font-medium"
              :class="getRequestTypeBadgeClass(row)" :title="getRequestTypeLabel(row)">
              {{ getRequestTypeLabel(row) }}
            </span>
            <span
              v-if="row.native_compaction_v2"
              data-testid="native-compaction-badge"
              class="usage-log-badge rounded bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-800 dark:bg-teal-900 dark:text-teal-200"
              :title="t('usage.nativeCompactionV2')"
            >
              {{ t('usage.nativeCompactionV2') }}
            </span>
          </div>
        </template>

        <template #cell-billing_mode="{ row }">
          <span class="usage-log-badge rounded px-2 py-0.5 text-xs font-medium" :class="getBillingModeBadgeClass(getDisplayBillingMode(row))"
            :title="getBillingModeLabel(getDisplayBillingMode(row), t)">
            {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
          </span>
        </template>

        <template #cell-tokens="{ row }">
          <!-- 图片生成请求（仅按次计费时显示图片格式） -->
          <div v-if="isImageUsage(row)" class="usage-log-image-count flex items-center gap-1.5">
            <svg class="size-4 shrink-0 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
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
          <div class="usage-log-cost flex flex-col items-start gap-0.5 text-sm leading-tight" data-testid="usage-cost-cell">
            <div class="usage-log-cost-main flex items-center gap-1 leading-4">
              <span class="shrink-0 font-medium text-green-600 dark:text-green-400">{{ usageCostText(row.actual_cost) }}</span>
              <span
                v-if="row.long_context_billing_applied"
                data-testid="long-context-billing-marker"
                class="inline-flex shrink-0 items-center rounded px-1 py-px text-[10px] font-semibold leading-tight bg-amber-100 text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/20 dark:text-amber-300 dark:ring-amber-500/30"
              >x2</span>
              <UsageDetailsTooltip :label="t('usage.costDetails')"
                :open="activeDetail?.kind === 'cost' && activeDetail.id === row.id"
                @open-change="setActiveDetail(row.id, 'cost', $event)">
                <UsageCostDetails :row="row" :show-account-billing="showAccountBilling" />
              </UsageDetailsTooltip>
            </div>
            <div v-if="showAccountBilling && row.account_rate_multiplier != null" class="text-[11px] leading-4 text-orange-500 dark:text-orange-400">
              A {{ usageCostText(getAccountBilledCost(row)) }}
            </div>
            <UsageServiceTierBadge :row="row" />
          </div>
        </template>

        <template #cell-latency="{ row }">
          <UsageLatencyCell :row="row" compact />
        </template>

        <template #cell-created_at="{ value }">
          <time :datetime="value" :title="formatDateTime(value)" class="usage-log-text text-xs tabular-nums text-gray-600 dark:text-gray-400">{{ formatDateTime(value) }}</time>
        </template>

        <template #cell-request_id="{ row }">
          <div v-if="row.request_id" class="flex min-w-0 items-center gap-1.5">
            <span class="usage-log-text font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.request_id">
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
            <span class="usage-log-text font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.upstream_request_id">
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
          <span v-if="row.user_agent" class="usage-log-text text-xs text-gray-600 dark:text-gray-400" :title="row.user_agent">{{ row.user_agent }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-ip_address="{ row }">
          <div v-if="row.ip_address">
            <span class="usage-log-ip-address text-xs tabular-nums text-gray-600 dark:text-gray-400" :title="row.ip_address">{{ row.ip_address }}</span>
            <IpGeoCell class="usage-ip-geo" :ip="row.ip_address" wrap-location />
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('usage.noRecords')" /></template>
      </DataTable>
    </div>
  </div>

</template>

<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useElementSize, useEventListener } from '@vueuse/core'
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
import { createUsageTextMeasurer, fitUsageColumns, measureUsageValueColumns, usageCostText } from './usageColumnLayout'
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
const ipGeoBatchLoading = ref(false)

const usageTable = useTemplateRef<InstanceType<typeof DataTable>>('usageTable')
const viewport = computed(() => usageTable.value?.tableWrapperEl)
const { width: viewportWidth } = useElementSize(viewport)
const textMeasurer = shallowRef<ReturnType<typeof createUsageTextMeasurer>>()

function refreshTextMeasurer() {
  textMeasurer.value = viewport.value ? createUsageTextMeasurer(viewport.value) : undefined
}
watch(viewport, refreshTextMeasurer, { flush: 'post' })
useEventListener(document.fonts, 'loadingdone', refreshTextMeasurer)

const protectedWidths = computed(() => measureUsageValueColumns(props.data, {
  columns: props.columns,
  showAccountBilling: props.showAccountBilling,
  showUpstreamEndpoint: props.showUpstreamEndpoint,
  measure: textMeasurer.value,
  t,
}))
const columnLayout = computed(() =>
  fitUsageColumns(props.columns, viewportWidth.value, props.showUpstreamEndpoint, protectedWidths.value)
)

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

const GEMINI_THINKING_TIER_SUFFIX = /-(minimal|low|medium|high|xhigh|max|tiered)$/

const normalizeAuditModelName = (model: string): string => model.trim().toLowerCase().replace(/^models\//, '')

// Mirrors geminiAuditBaseModelAliases in the backend: Antigravity routes Helium as
// gemini-helium-<tier> but reports gemini-4-helium in modelVersion.
const GEMINI_AUDIT_BASE_MODEL_ALIASES: Record<string, string> = {
  'gemini-helium': 'gemini-helium',
  'gemini-4-helium': 'gemini-helium',
}

const canonicalGeminiAuditBaseModel = (model: string): string => GEMINI_AUDIT_BASE_MODEL_ALIASES[model] ?? model

// Antigravity reports the base Gemini model (gemini-4-neon) for tier IDs such as
// gemini-4-neon-high. The backend no longer flags this pair; this keeps rows recorded
// before that fix classified as a variant rather than a different model.
const isGeminiThinkingTierBaseResponse = (sent: string, response: string): boolean => {
  const sentName = normalizeAuditModelName(sent)
  if (!sentName.startsWith('gemini-') || !GEMINI_THINKING_TIER_SUFFIX.test(sentName)) return false
  const base = sentName.replace(GEMINI_THINKING_TIER_SUFFIX, '')
  return base !== 'gemini' &&
    canonicalGeminiAuditBaseModel(base) === canonicalGeminiAuditBaseModel(normalizeAuditModelName(response))
}

const isLikelyModelVariant = (row: AdminUsageLog): boolean => {
  const sent = sentUpstreamModel(row)
  const response = row.upstream_response_model?.trim() || ''
  if (sent === '' || response === '') return false
  return normalizeModelVariant(sent) === normalizeModelVariant(response) ||
    isGeminiThinkingTierBaseResponse(sent, response)
}

const hasModelAudit = (row: AdminUsageLog) => row.upstream_model_mismatch === true && !!row.upstream_response_model

function mappedModel(row: AdminUsageLog) {
  if (row.model_mapping_chain?.includes('→')) return row.model_mapping_chain.split('→').slice(1).join(' → ')
  if (row.upstream_model && row.upstream_model !== row.model) return row.upstream_model
  return row.response_model !== row.model ? row.response_model : undefined
}

function modelTitle(row: AdminUsageLog) {
  if (!mappedModel(row) && !hasModelAudit(row)) return row.model
  return [
    `${t('usage.requestedModel')}: ${row.model || '-'}`,
    row.model_mapping_chain?.includes('→') ? row.model_mapping_chain : null,
    row.upstream_model || hasModelAudit(row) ? `${t('usage.sentUpstreamModel')}: ${sentUpstreamModel(row) || '-'}` : null,
    row.response_model ? `${t('usage.responseModel')}: ${row.response_model}` : null,
    hasModelAudit(row) ? `${t('usage.upstreamResponseModel')}: ${row.upstream_response_model}` : null,
  ].filter(Boolean).join('\n')
}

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
.usage-log-table-fit :deep(.ant-table-content > table) {
  width: 100% !important;
}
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
  box-sizing: border-box;
  height: 67px;
  padding: 6px 8px;
  vertical-align: middle;
  line-height: 17px;
}

.usage-log-text,
.usage-user-cell :deep(.select-value > span) {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  min-width: 0;
  overflow: hidden;
  white-space: normal;
  overflow-wrap: anywhere;
  line-height: 17px;
}
.usage-log-two-lines,
.usage-user-cell :deep(.select-value > span) {
  -webkit-line-clamp: 2;
}
.usage-log-one-line,
.usage-log-badge {
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.usage-log-badge,
.usage-log-group { width: fit-content; max-width: 100%; }
.usage-log-cost {
  width: max-content;
  max-width: 100%;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.usage-log-image-count { white-space: nowrap; }
.usage-log-endpoints { display: grid; grid-template-columns: max-content minmax(0, 1fr); column-gap: 5px; white-space: nowrap; }
.usage-log-ip-address { display: block; line-height: 16px; white-space: nowrap; overflow-x: auto; }
.usage-log-table :deep(.data-table-mobile-field .usage-token-line) {
  flex-wrap: wrap;
  height: auto;
  min-height: 16px;
}
.usage-log-table :deep(.data-table-mobile-field .usage-token-ttl),
.usage-log-table :deep(.data-table-mobile-field .usage-log-image-count),
.usage-log-table :deep(.data-table-mobile-field .usage-log-cost-main) { flex-wrap: wrap; }
.usage-log-table :deep(.data-table-mobile-field .usage-token-write) { max-width: 100%; flex-wrap: wrap; }
.usage-log-group { display: flex; }
.usage-log-model { line-height: 16px; }
.usage-log-model-audit,
.usage-log-reasoning {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 4px;
}
.usage-log-model-audit > :last-child {
  flex: 0 0 auto;
  max-width: 55%;
  line-height: 14px;
}
.usage-log-request-type {
  display: grid;
  gap: 2px;
}
.usage-log-table :deep(.usage-ip-geo) {
  min-width: 0;
  margin-block-start: 0;
  line-height: 17px;
}

.usage-user-cell {
  display: grid;
  min-width: 0;
  line-height: 17px;
}
.usage-user-cell :deep(.user-email-menu),
.usage-user-cell :deep(.select-value) {
  min-width: 0;
}
.usage-user-cell :deep(.select-trigger) { border-width: 0; }
.usage-log-user-meta { line-height: 16px; }
</style>
