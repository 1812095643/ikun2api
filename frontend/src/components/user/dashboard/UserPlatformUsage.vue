<script setup lang="ts">
import { computed } from 'vue'
import { AppstoreOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { PlatformDashboardStats, UserDashboardStats as UserStatsType } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'
import { formatCompactNumber, formatCostFixed, formatNumber } from '@/utils/format'

interface PlatformUsageRow {
  platform: string
  total_actual_cost: number
  today_actual_cost: number
  total_requests: number
  total_tokens: number
  isOther?: boolean
  quota?: PlatformQuotaItem
}

const props = defineProps<{
  stats: UserStatsType
  isSimple: boolean
  platformQuotas?: PlatformQuotaItem[] | null
}>()
const { t } = useI18n()

const PLATFORM_LABELS: Record<string, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
  openai_bps: 'OpenAI BPS',
  gemini: 'Gemini',
  antigravity: 'Antigravity',
  grok: 'Grok',
  kimi: 'Kimi',
  zhipu: 'Zhipu GLM',
  deepseek: 'DeepSeek',
  minimax: 'MiniMax',
  typesafe: 'TypeSafe / Jev',
}

const platformLabel = (p: string) => PLATFORM_LABELS[p] ?? p

// 无法归属平台的消费计入“其他”，与账户总金额保持一致。
const OTHER_THRESHOLD = 0.0001
const platformRows = computed<PlatformUsageRow[]>(() => {
  // 建立 by_platform Map
  const byPlat = new Map<string, PlatformDashboardStats>()
  for (const item of props.stats?.by_platform ?? []) byPlat.set(item.platform, item)

  // 三档限额均为空时，只展示该平台已有用量。
  const byQuota = new Map<string, PlatformQuotaItem>()
  for (const q of props.platformQuotas ?? []) byQuota.set(q.platform, q)

  // 展示范围 = 有用量的平台 ∪ 至少配置了一档限额的平台。
  // 三档全空的限额记录等价于不限额，不单独展示。
  const platforms = new Set<string>(byPlat.keys())
  for (const [platform, q] of byQuota) {
    if (hasAnyLimit(q)) platforms.add(platform)
  }

  const PLATFORM_ORDER = ['anthropic', 'openai', 'openai_bps', 'gemini', 'antigravity', 'grok', 'typesafe']
  const rows: PlatformUsageRow[] = []

  for (const p of platforms) {
    const stat = byPlat.get(p)
    rows.push({
      platform: p,
      total_actual_cost: stat?.total_actual_cost ?? 0,
      today_actual_cost: stat?.today_actual_cost ?? 0,
      total_requests: stat?.total_requests ?? 0,
      total_tokens: stat?.total_tokens ?? 0,
      quota: byQuota.get(p),
    })
  }

  // 排序：按 PLATFORM_ORDER，未知平台按名称排序
  rows.sort((a, b) => {
    const ai = PLATFORM_ORDER.indexOf(a.platform)
    const bi = PLATFORM_ORDER.indexOf(b.platform)
    if (ai === -1 && bi === -1) return a.platform.localeCompare(b.platform)
    if (ai === -1) return 1
    if (bi === -1) return -1
    return ai - bi
  })

  // __other__ 补差逻辑：只对 by_platform 有 usage 数据的总和计算
  const total = props.stats?.total_actual_cost ?? 0
  const today = props.stats?.today_actual_cost ?? 0
  const sumTotal = rows.reduce((s, c) => s + c.total_actual_cost, 0)
  const sumToday = rows.reduce((s, c) => s + c.today_actual_cost, 0)
  const diffTotal = Math.max(0, total - sumTotal)
  const diffToday = Math.max(0, today - sumToday)

  if (diffTotal > OTHER_THRESHOLD || diffToday > OTHER_THRESHOLD) {
    rows.push({
      platform: '__other__',
      total_actual_cost: diffTotal,
      today_actual_cost: diffToday,
      total_requests: 0,
      total_tokens: 0,
      isOther: true,
    })
  }

  return rows
})

// 标题右侧的平台计数 = 实际渲染的平台数，不含"其他"差额卡。
const platformCount = computed(() => platformRows.value.filter((c) => !c.isOther).length)

const quotaWindows = ['daily', 'weekly', 'monthly'] as const

function hasAnyLimit(quota: PlatformQuotaItem | undefined): boolean {
  return quotaWindows.some(window => quota?.[`${window}_limit_usd`] != null)
}

function describeQuota(quota: PlatformQuotaItem | undefined) {
  if (!quota) return []
  return quotaWindows.flatMap(window => {
    const limit = quota[`${window}_limit_usd`]
    if (limit == null) return []
    const used = quota[`${window}_usage_usd`] ?? 0
    const percent = limit > 0 ? Math.min(100, Math.max(0, Math.round(used / limit * 100))) : 100
    return [{ window, limit, used, percent, reset: quota[`${window}_window_resets_at`] }]
  })
}

// 配额金额以两位小数显示。
const usdFormatter = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
function formatUsd(n: number): string {
  if (!Number.isFinite(n)) return '0.00'
  return usdFormatter.format(n)
}

function formatResetTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}
</script>

<template>
  <section v-if="!isSimple && platformRows.length" class="dash-panel dash-platforms" aria-labelledby="platform-usage-heading">
    <div class="dash-panel-head">
      <h3 id="platform-usage-heading">{{ t('dashboard.platformSpend') }}</h3>
      <span class="dash-panel-hint">{{ t('dashboard.platformCount', { count: platformCount }) }}</span>
    </div>
    <div class="dash-platform-columns" aria-hidden="true">
      <span>{{ t('dashboard.platformLabel') }}</span><span>{{ t('dashboard.todayActual') }}</span>
      <span>{{ t('dashboard.totalActual') }}</span><span>{{ t('dashboard.totalRequests') }}</span><span>{{ t('dashboard.totalTokens') }}</span>
    </div>
    <div v-for="item in platformRows" :key="item.platform" class="dash-platform-row" data-testid="platform-card" :data-platform="item.platform">
      <div class="dash-platform-line">
        <strong class="dash-platform-name">
          <span class="dash-platform-mark" aria-hidden="true">
            <AppstoreOutlined v-if="item.isOther" />
            <PlatformBrandIcon v-else :platform="item.platform" />
          </span>
          <span>{{ item.isOther ? t('dashboard.platformOther') : platformLabel(item.platform) }}</span>
        </strong>
        <div><span>{{ t('dashboard.todayActual') }}</span><span>${{ formatCostFixed(item.today_actual_cost) }}</span></div>
        <div><span>{{ t('dashboard.totalActual') }}</span><span>${{ formatCostFixed(item.total_actual_cost) }}</span></div>
        <div><span>{{ t('dashboard.totalRequests') }}</span><span>{{ item.isOther ? '—' : formatNumber(item.total_requests) }}</span></div>
        <div><span>{{ t('dashboard.totalTokens') }}</span><span>{{ item.isOther ? '—' : formatCompactNumber(item.total_tokens) }}</span></div>
      </div>
      <div v-if="hasAnyLimit(item.quota) && !item.isOther" class="dash-platform-quotas"
        role="group" :aria-label="t('dashboard.platformQuota.title')">
        <div v-for="quota in describeQuota(item.quota)" :key="quota.window">
          <div class="dash-quota-heading">
            <span>{{ t(`dashboard.platformQuota.${quota.window}`) }}</span>
            <span v-if="quota.limit === 0" class="dash-quota-value">{{ t('dashboard.platformQuota.disabled') }}</span>
            <span v-else class="dash-quota-value">${{ formatUsd(quota.used) }} / ${{ formatUsd(quota.limit) }}</span>
          </div>
          <div class="dash-quota-bar" aria-hidden="true">
            <div :style="{ width: `${quota.percent}%` }"
              :class="quota.percent >= 95 ? 'quota-critical' : quota.percent >= 75 ? 'quota-warning' : 'quota-available'" />
          </div>
          <span v-if="quota.limit > 0 && quota.reset">{{ t('dashboard.platformQuota.resetsAt', { time: formatResetTime(quota.reset) }) }}</span>
        </div>
      </div>
    </div>
  </section>
</template>
