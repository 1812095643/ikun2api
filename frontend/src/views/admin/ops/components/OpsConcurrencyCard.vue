<script setup lang="ts">
import AntCard from 'ant-design-vue/es/card'
import AntButton from 'ant-design-vue/es/button'
import { computed, onScopeDispose, ref, watch } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntEmpty from 'ant-design-vue/es/empty'
import AntProgress from 'ant-design-vue/es/progress'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsAccountAvailabilityStatsResponse, type OpsConcurrencyStatsResponse, type OpsUserConcurrencyStatsResponse } from '@/api/admin/ops'

interface Props {
  platformFilter?: string
  groupIdFilter?: number | null
  refreshToken: number
}

const props = withDefaults(defineProps<Props>(), {
  platformFilter: '',
  groupIdFilter: null
})

const { t } = useI18n()

const loading = ref(false)
const errorMessage = ref('')
const concurrency = ref<OpsConcurrencyStatsResponse | null>(null)
const availability = ref<OpsAccountAvailabilityStatsResponse | null>(null)
const userConcurrency = ref<OpsUserConcurrencyStatsResponse | null>(null)

// 用户视图开关
const showByUser = ref(false)

const realtimeEnabled = computed(() => {
  if (showByUser.value) return userConcurrency.value?.enabled ?? true
  return (concurrency.value?.enabled ?? true) && (availability.value?.enabled ?? true)
})

function safeNumber(n: unknown): number {
  return typeof n === 'number' && Number.isFinite(n) ? n : 0
}

// 计算显示维度
const displayDimension = computed<'platform' | 'group' | 'account' | 'user'>(() => {
  if (showByUser.value) {
    return 'user'
  }
  if (typeof props.groupIdFilter === 'number' && props.groupIdFilter > 0) {
    return 'account'
  }
  if (props.platformFilter) {
    return 'group'
  }
  return 'platform'
})

// 平台/分组汇总行数据
interface SummaryRow {
  key: string
  name: string
  platform?: string
  // 账号统计
  total_accounts: number
  available_accounts: number
  rate_limited_accounts: number
  error_accounts: number
  // 并发统计
  total_concurrency: number
  used_concurrency: number
  waiting_in_queue: number
  // 计算字段
  availability_percentage: number
  concurrency_percentage: number
}

// 账号详细行数据
interface AccountRow {
  key: string
  name: string
  platform: string
  group_name: string
  // 并发
  current_in_use: number
  max_capacity: number
  waiting_in_queue: number
  load_percentage: number
  // 状态
  is_available: boolean
  is_rate_limited: boolean
  rate_limit_remaining_sec?: number
  is_overloaded: boolean
  overload_remaining_sec?: number
  has_error: boolean
  error_message?: string
}

// 用户行数据
interface UserRow {
  key: string
  user_id: number
  user_email: string
  username: string
  current_in_use: number
  max_capacity: number
  waiting_in_queue: number
  load_percentage: number
}

// 平台维度汇总
const platformRows = computed((): SummaryRow[] => {
  const concStats = concurrency.value?.platform || {}
  const availStats = availability.value?.platform || {}

  const platforms = new Set([...Object.keys(concStats), ...Object.keys(availStats)])

  return Array.from(platforms).map(platform => {
    const conc = concStats[platform] || {}
    const avail = availStats[platform] || {}

    const totalAccounts = safeNumber(avail.total_accounts)
    const availableAccounts = safeNumber(avail.available_count)
    const totalConcurrency = safeNumber(conc.max_capacity)
    const usedConcurrency = safeNumber(conc.current_in_use)

    return {
      key: platform,
      name: platform.toUpperCase(),
      platform,
      total_accounts: totalAccounts,
      available_accounts: availableAccounts,
      rate_limited_accounts: safeNumber(avail.rate_limit_count),

      error_accounts: safeNumber(avail.error_count),
      total_concurrency: totalConcurrency,
      used_concurrency: usedConcurrency,
      waiting_in_queue: safeNumber(conc.waiting_in_queue),
      availability_percentage: totalAccounts > 0 ? Math.round((availableAccounts / totalAccounts) * 100) : 0,
      concurrency_percentage: totalConcurrency > 0 ? Math.round((usedConcurrency / totalConcurrency) * 100) : 0
    }
  }).sort((a, b) => b.concurrency_percentage - a.concurrency_percentage)
})

// 分组维度汇总
const groupRows = computed((): SummaryRow[] => {
  const concStats = concurrency.value?.group || {}
  const availStats = availability.value?.group || {}

  const groupIds = new Set([...Object.keys(concStats), ...Object.keys(availStats)])

  const rows = Array.from(groupIds)
    .map(gid => {
      const conc = concStats[gid] || {}
      const avail = availStats[gid] || {}

      // 只显示匹配的平台
      if (props.platformFilter && conc.platform !== props.platformFilter && avail.platform !== props.platformFilter) {
        return null
      }

      const totalAccounts = safeNumber(avail.total_accounts)
      const availableAccounts = safeNumber(avail.available_count)
      const totalConcurrency = safeNumber(conc.max_capacity)
      const usedConcurrency = safeNumber(conc.current_in_use)

      return {
        key: gid,
        name: String(conc.group_name || avail.group_name || `Group ${gid}`),
        platform: String(conc.platform || avail.platform || ''),
        total_accounts: totalAccounts,
        available_accounts: availableAccounts,
        rate_limited_accounts: safeNumber(avail.rate_limit_count),
  
        error_accounts: safeNumber(avail.error_count),
        total_concurrency: totalConcurrency,
        used_concurrency: usedConcurrency,
        waiting_in_queue: safeNumber(conc.waiting_in_queue),
        availability_percentage: totalAccounts > 0 ? Math.round((availableAccounts / totalAccounts) * 100) : 0,
        concurrency_percentage: totalConcurrency > 0 ? Math.round((usedConcurrency / totalConcurrency) * 100) : 0
      }
    })
    .filter((row): row is NonNullable<typeof row> => row !== null)

  return rows.sort((a, b) => b.concurrency_percentage - a.concurrency_percentage)
})

// 账号维度详细
const accountRows = computed((): AccountRow[] => {
  const concStats = concurrency.value?.account || {}
  const availStats = availability.value?.account || {}

  const accountIds = new Set([...Object.keys(concStats), ...Object.keys(availStats)])

  const rows = Array.from(accountIds)
    .map(aid => {
      const conc = concStats[aid] || {}
      const avail = availStats[aid] || {}

      // 只显示匹配的分组
      if (typeof props.groupIdFilter === 'number' && props.groupIdFilter > 0) {
        if (conc.group_id !== props.groupIdFilter && avail.group_id !== props.groupIdFilter) {
          return null
        }
      }

      return {
        key: aid,
        name: String(conc.account_name || avail.account_name || `Account ${aid}`),
        platform: String(conc.platform || avail.platform || ''),
        group_name: String(conc.group_name || avail.group_name || ''),
        current_in_use: safeNumber(conc.current_in_use),
        max_capacity: safeNumber(conc.max_capacity),
        waiting_in_queue: safeNumber(conc.waiting_in_queue),
        load_percentage: safeNumber(conc.load_percentage),
        is_available: avail.is_available || false,
        is_rate_limited: avail.is_rate_limited || false,
        rate_limit_remaining_sec: avail.rate_limit_remaining_sec,
        is_overloaded: avail.is_overloaded || false,
        overload_remaining_sec: avail.overload_remaining_sec,
        has_error: avail.has_error || false,
        error_message: avail.error_message || ''
      }
    })
    .filter((row): row is NonNullable<typeof row> => row !== null)

  return rows.sort((a, b) => {
    // 优先显示异常账号
    if (a.has_error !== b.has_error) return a.has_error ? -1 : 1
    if (a.is_rate_limited !== b.is_rate_limited) return a.is_rate_limited ? -1 : 1
    // 然后按负载排序
    return b.load_percentage - a.load_percentage
  })
})

// 用户维度详细
const userRows = computed((): UserRow[] => {
  const userStats = userConcurrency.value?.user || {}

  return Object.keys(userStats)
    .map(uid => {
      const u = userStats[uid] || {}
      return {
        key: uid,
        user_id: safeNumber(u.user_id),
        user_email: u.user_email || `User ${uid}`,
        username: u.username || '',
        current_in_use: safeNumber(u.current_in_use),
        max_capacity: safeNumber(u.max_capacity),
        waiting_in_queue: safeNumber(u.waiting_in_queue),
        load_percentage: safeNumber(u.load_percentage)
      }
    })
    .sort((a, b) => b.current_in_use - a.current_in_use || b.load_percentage - a.load_percentage)
})

type ConcurrencyRow = {
  key: string
  title: string
  platform?: string
  secondary?: string
  capacity: number
  used: number
  percent: number
  queued: number
  summary?: SummaryRow
  account?: AccountRow
}

function capacityRow(row: UserRow | AccountRow) {
  return { key: row.key, capacity: row.max_capacity, used: row.current_in_use, percent: row.load_percentage, queued: row.waiting_in_queue }
}

const rows = computed<ConcurrencyRow[]>(() => {
  if (displayDimension.value === 'user') return userRows.value.map(row => ({
    ...capacityRow(row), title: row.username || row.user_email, secondary: row.username ? row.user_email : undefined
  }))
  if (displayDimension.value === 'account') return accountRows.value.map(row => ({
    ...capacityRow(row), title: row.name, platform: row.platform, secondary: row.group_name, account: row
  }))
  return (displayDimension.value === 'group' ? groupRows.value : platformRows.value).map(row => ({
    key: row.key, title: row.name, platform: row.platform, capacity: row.total_concurrency,
    used: row.used_concurrency, percent: row.concurrency_percentage, queued: row.waiting_in_queue, summary: row
  }))
})

const scopeLabel = computed(() => t({
  platform: 'admin.ops.concurrency.byPlatform',
  group: 'admin.ops.concurrency.byGroup',
  account: 'admin.ops.concurrency.byAccount',
  user: 'admin.ops.concurrency.byUser'
}[displayDimension.value]))
const scopeOptions = computed(() => [
  { value: 'pool', label: t('admin.ops.concurrency.accountPool') },
  { value: 'user', label: t('admin.ops.concurrency.byUser') }
])

function loadColor(percent: number) {
  if (percent >= 90) return 'var(--ikun-notice-dot)'
  if (percent >= 70) return '#d48806'
  return 'var(--ikun-balance-text)'
}
function formatDuration(seconds: number) {
  if (seconds < 60) return `${Math.max(0, Math.round(seconds))}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`
  return `${Math.floor(seconds / 3600)}h`
}
function accountLabel(row: AccountRow) {
  if (row.is_available) return t('admin.ops.accountAvailability.available')
  if (row.is_rate_limited) return t('admin.ops.concurrency.rateLimitedFor', { time: formatDuration(row.rate_limit_remaining_sec ?? 0) })
  if (row.is_overloaded) return t('admin.ops.concurrency.overloadedFor', { time: formatDuration(row.overload_remaining_sec ?? 0) })
  if (row.has_error) return t('admin.ops.accountAvailability.accountError')
  return t('admin.ops.accountAvailability.unavailable')
}
function accountTone(row: AccountRow) {
  if (row.is_available) return 'success'
  if (row.is_rate_limited || row.is_overloaded) return 'warning'
  return row.has_error ? 'error' : 'default'
}

let sequence = 0
async function loadData() {
  const current = ++sequence
  loading.value = true
  errorMessage.value = ''
  try {
    if (showByUser.value) {
      const data = await opsAPI.getUserConcurrencyStats()
      if (current === sequence) userConcurrency.value = data
    } else {
      const [concData, availData] = await Promise.all([
        opsAPI.getConcurrencyStats(props.platformFilter, props.groupIdFilter),
        opsAPI.getAccountAvailabilityStats(props.platformFilter, props.groupIdFilter)
      ])
      if (current === sequence) {
        concurrency.value = concData
        availability.value = availData
      }
    }
  } catch (err: any) {
    if (current === sequence) errorMessage.value = err?.response?.data?.detail || t('admin.ops.concurrency.loadFailed')
  } finally {
    if (current === sequence) loading.value = false
  }
}

watch([showByUser, () => props.refreshToken], loadData, { immediate: true })
onScopeDispose(() => { sequence++ })
</script>

<template>
  <AntCard class="ops-chart ops-concurrency-card" size="small">
    <header class="ops-row ops-concurrency-head">
      <h3>{{ t('admin.ops.concurrency.title') }}</h3>
      <AntButton type="text" size="small" :loading="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="loadData">
        <template #icon><ReloadOutlined /></template>
      </AntButton>
    </header>
    <div class="ops-row ops-concurrency-tools">
      <AntSegmented :value="showByUser ? 'user' : 'pool'" :options="scopeOptions" size="small"
        :aria-label="t('admin.ops.concurrency.title')" @update:value="showByUser = $event === 'user'" />
      <span class="ops-caption">{{ scopeLabel }} · {{ t('admin.ops.concurrency.totalRows', { count: rows.length }) }}</span>
    </div>
    <AntAlert v-if="errorMessage" type="warning" show-icon :message="errorMessage" />
    <div v-else-if="!realtimeEnabled || !rows.length" class="ops-concurrency-empty">
      <AntSpin v-if="loading" />
      <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
        :description="t(realtimeEnabled ? 'admin.ops.concurrency.empty' : 'admin.ops.concurrency.disabledHint')" />
    </div>
    <ul v-else class="ops-concurrency-list">
      <li v-for="row in rows" :key="row.key" class="ops-concurrency-row">
        <div class="ops-load-header">
          <PlatformBrandIcon v-if="row.platform" :platform="row.platform" :size="16" />
          <span class="ops-wrap">{{ row.title }}</span>
          <span class="ops-load-count">{{ row.used }} / {{ row.capacity }} <small>{{ Math.round(row.percent) }}%</small></span>
        </div>
        <AntProgress class="ops-load-bar" :percent="Math.min(100, Math.max(0, row.percent))" :show-info="false"
          :stroke-width="4" :stroke-color="loadColor(row.percent)" status="normal" />
        <div v-if="row.secondary || row.summary || row.account || row.queued" class="ops-row ops-load-meta">
          <span v-if="row.secondary" class="ops-wrap">{{ row.secondary }}</span>
          <template v-if="row.summary">
            <span>{{ t('admin.ops.accountAvailability.available') }} {{ row.summary.available_accounts }} / {{ row.summary.total_accounts }} · {{ row.summary.availability_percentage }}%</span>
            <AntTag v-if="row.summary.rate_limited_accounts" color="warning">{{ t('admin.ops.concurrency.rateLimited', { count: row.summary.rate_limited_accounts }) }}</AntTag>
            <AntTag v-if="row.summary.error_accounts" color="error">{{ t('admin.ops.concurrency.errorAccounts', { count: row.summary.error_accounts }) }}</AntTag>
          </template>
          <AntTag v-if="row.account" :color="accountTone(row.account)" :title="row.account.error_message">{{ accountLabel(row.account) }}</AntTag>
          <AntTag v-if="row.queued" color="processing">{{ t('admin.ops.concurrency.queued', { count: row.queued }) }}</AntTag>
        </div>
      </li>
    </ul>
  </AntCard>
</template>
