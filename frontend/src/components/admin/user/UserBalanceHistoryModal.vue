<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI, type BalanceHistoryItem } from '@/api/admin'
import { formatDateTime } from '@/utils/format'
import type { AdminUser } from '@/types'

import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntPagination from 'ant-design-vue/es/pagination'
import UserBalanceModal from './UserBalanceModal.vue'
const adjusting = ref<'add' | 'subtract'>()
const busy = ref(false)
const failed = ref(false)
const props = defineProps<{ show: boolean; user: AdminUser | null; hideActions?: boolean; editable?: boolean; operation?: 'add' | 'subtract' }>()
const emit = defineEmits(['close', 'updated'])
const { t } = useI18n()

const history = ref<BalanceHistoryItem[]>([])
const loading = ref(false)
const currentPage = ref(1)
const total = ref(0)
const totalRecharged = ref(0)
const pageSize = 15
const typeFilter = ref('')
let requestVersion = 0

onUnmounted(() => { requestVersion++ })

const totalPages = computed(() => Math.ceil(total.value / pageSize) || 1)

// Type filter options
const typeOptions = computed(() => [
  { value: '', label: t('admin.users.allTypes') },
  { value: 'balance', label: t('admin.users.typeBalance') },
  { value: 'affiliate_balance', label: t('admin.users.typeAffiliateBalance') },
  { value: 'admin_balance', label: t('admin.users.typeAdminBalance') },
  { value: 'concurrency', label: t('admin.users.typeConcurrency') },
  { value: 'admin_concurrency', label: t('admin.users.typeAdminConcurrency') },
  { value: 'subscription', label: t('admin.users.typeSubscription') }
])

// Watch modal open
const loadHistory = async (page: number) => {
  if (!props.user) return
  const version = ++requestVersion
  failed.value = false
  loading.value = true
  currentPage.value = page
  try {
    const res = await adminAPI.users.getUserBalanceHistory(
      props.user.id,
      page,
      pageSize,
      typeFilter.value || undefined
    )
    if (version !== requestVersion) return
    history.value = res.items || []
    total.value = res.total || 0
    totalRecharged.value = res.total_recharged || 0
  } catch (error) {
    if (version !== requestVersion) return
    failed.value = true
    console.error('Failed to load balance history:', error)
  } finally {
    if (version === requestVersion) loading.value = false
  }
}

// Helper: check if admin type
const isAdminType = (type: string) => type === 'admin_balance' || type === 'admin_concurrency'

// Helper: check if balance type (includes admin_balance)
const isBalanceType = (type: string) => type === 'balance' || type === 'admin_balance' || type === 'affiliate_balance'

// Helper: check if subscription type
const isSubscriptionType = (type: string) => type === 'subscription'

// Icon name based on type
const getValueColor = (item: BalanceHistoryItem) => {
  if (isBalanceType(item.type)) {
    return item.value >= 0
      ? 'text-emerald-600 dark:text-emerald-400'
      : 'text-red-600 dark:text-red-400'
  }
  if (isSubscriptionType(item.type)) return 'text-purple-600 dark:text-purple-400'
  return item.value >= 0
    ? 'text-blue-600 dark:text-blue-400'
    : 'text-orange-600 dark:text-orange-400'
}

// Item title
const getItemTitle = (item: BalanceHistoryItem) => {
  switch (item.type) {
    case 'balance':
      return t('redeem.balanceAddedRedeem')
    case 'affiliate_balance':
      return t('redeem.balanceAddedAffiliate')
    case 'admin_balance':
      return item.value >= 0 ? t('redeem.balanceAddedAdmin') : t('redeem.balanceDeductedAdmin')
    case 'concurrency':
      return t('redeem.concurrencyAddedRedeem')
    case 'admin_concurrency':
      return item.value >= 0 ? t('redeem.concurrencyAddedAdmin') : t('redeem.concurrencyReducedAdmin')
    case 'subscription':
      return t('redeem.subscriptionAssigned')
    default:
      return t('common.unknown')
  }
}

// Format display value
const formatValue = (item: BalanceHistoryItem) => {
  if (isBalanceType(item.type)) {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}$${item.value.toFixed(2)}`
  }
  if (isSubscriptionType(item.type)) {
    const days = item.validity_days || Math.round(item.value)
    const groupName = item.group?.name || ''
    return groupName ? `${days}d - ${groupName}` : `${days}d`
  }
  // concurrency types
  const sign = item.value >= 0 ? '+' : ''
  return `${sign}${item.value}`
}
watch([() => props.show, () => props.user?.id], ([open]) => {
  requestVersion++
  history.value = []
  total.value = totalRecharged.value = 0
  typeFilter.value = ''
  adjusting.value = props.operation
  if (open && props.user) void loadHistory(1)
}, { immediate:true })
function updated(user: AdminUser) {
  emit('updated', user)
  typeFilter.value = ''
  void loadHistory(1)
}
</script>
<template>
  <BusinessDrawer :open="show" :busy="busy" :width="720" :title="t('admin.users.balanceHistoryTitle')" @close="emit('close')">
    <template v-if="user">
      <div class="summary">
        <div>{{ user.email }} <span v-if="user.deleted_at">{{ t('admin.usage.userDeletedBadge') }}</span><small>{{ user.username ? user.username + ' · ' : '' }}{{ t('admin.users.createdAt') }} {{ formatDateTime(user.created_at) }}</small></div>
        <div class="amount">${{ user.balance?.toFixed(2) || '0.00' }}<small>{{ t('admin.users.totalRecharged') }} ${{ totalRecharged.toFixed(2) }}</small></div>
      </div>
      <p v-if="user.notes">{{ user.notes }}</p>
      <div class="history-tools">
        <AntSelect v-model:value="typeFilter" :options="typeOptions" @change="loadHistory(1)" />
        <template v-if="editable && !hideActions && !user.deleted_at">
          <AntButton :disabled="busy" :danger="adjusting === 'subtract'" @click="adjusting = 'subtract'">{{ t('admin.users.withdraw') }}</AntButton>
          <AntButton :disabled="busy" type="primary" @click="adjusting = 'add'">{{ t('admin.users.deposit') }}</AntButton>
        </template>
      </div>
      <UserBalanceModal v-if="adjusting && editable && !hideActions && !user.deleted_at" :key="`${user.id}-${adjusting}`" show embedded :operation="adjusting" :user="user" @busy="busy = $event" @success="updated" @close="adjusting = undefined" />
      <AntSpin v-if="loading" />
      <AntAlert v-else-if="failed" type="warning" :message="t('admin.users.failedToLoad')"><template #action><AntButton size="small" @click="loadHistory(currentPage)">{{ t('common.refresh') }}</AntButton></template></AntAlert>
      <AntEmpty v-else-if="!history.length" :description="t('admin.users.noBalanceHistory')" />
      <div v-for="item in (!loading && !failed ? history : [])" :key="item.id" class="record">
        <div>{{ getItemTitle(item) }}<small v-if="item.notes">{{ item.notes }}</small><small>{{ formatDateTime(item.used_at || item.created_at) }}</small></div>
        <div :class="getValueColor(item)">{{ formatValue(item) }}<small>{{ isAdminType(item.type) ? t('redeem.adminAdjustment') : item.code.slice(0,8) + '…' }}</small></div>
      </div>
      <AntPagination v-if="totalPages > 1" size="small" :current="currentPage" :page-size="pageSize" :total="total" :show-size-changer="false" @change="loadHistory" />
    </template>
    <template #footer><AntButton :disabled="busy" @click="emit('close')">{{ t('common.close') }}</AntButton></template>
  </BusinessDrawer>
</template>
<style scoped>
.summary,.record,.history-tools { display:flex; justify-content:space-between; align-items:center; gap:10px; overflow-wrap:anywhere; }
.summary { flex-wrap:wrap; }
.summary small,.record small { display:block; color:var(--ikun-muted); font-size:13px; margin-top:3px; }
.summary .amount,.record > div:last-child { text-align:right; flex:none; font-variant-numeric:tabular-nums; }
.amount { font-size:20px; }
.history-tools { margin-block:18px; flex-wrap:wrap; }
.history-tools .ant-select { width:150px; margin-right:auto; }
.record { padding:12px 0; border-top:1px solid var(--ikun-line); }
section { padding-bottom:18px; }
</style>
