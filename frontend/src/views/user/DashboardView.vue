<script setup lang="ts">
import { nextTick, onMounted, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import CheckinUser from '@/components/checkin/CheckinUser.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import type { TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const authStore = useAuthStore()
const route = useRoute()
const stats = shallowRef<UserStatsType | null>(null)
const loading = shallowRef(false)
const loadingCharts = shallowRef(false)
const trendData = shallowRef<TrendDataPoint[]>([])
const modelStats = shallowRef<ModelStat[]>([])
const platformQuotas = shallowRef<PlatformQuotaItem[] | null>(null)

const startDate = shallowRef(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = shallowRef(formatDateLocalInput(new Date()))
const granularity = shallowRef('day')

async function loadStats() {
  loading.value = true
  try {
    await authStore.refreshUser()
    stats.value = await usageAPI.getDashboardStats()
  } catch (error) {
    console.error('Failed to load dashboard stats:', error)
  } finally {
    loading.value = false
  }
}

async function loadCharts() {
  loadingCharts.value = true
  const range = { start_date: startDate.value, end_date: endDate.value }
  try {
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({ ...range, granularity: granularity.value === 'hour' ? 'hour' : 'day' }),
      usageAPI.getDashboardModels(range),
    ])
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch (error) {
    console.error('Failed to load charts:', error)
  } finally {
    loadingCharts.value = false
  }
}

async function loadPlatformQuotas() {
  try {
    const data = await getMyPlatformQuotas()
    platformQuotas.value = data.platform_quotas ?? []
  } catch (error) {
    console.warn('Failed to load platform quotas:', error)
    platformQuotas.value = []
  }
}

function refreshAll() {
  void loadCharts()
  void loadPlatformQuotas()
  return loadStats()
}

onMounted(async () => {
  const openCheckin = route.hash === '#checkin'
  await refreshAll()
  if (!openCheckin) return
  // 概况异步加载后会把签到区向下推，等布局更新后再对齐旧链接的锚点。
  await nextTick()
  if (route.name === 'Dashboard' && route.hash === '#checkin') {
    document.getElementById('checkin')?.scrollIntoView({ block: 'start', inline: 'nearest' })
  }
})
</script>

<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading && !stats" class="flex items-center justify-center py-12"><LoadingSpinner /></div>
      <UserDashboardStats
        v-if="stats"
        :stats="stats"
        :balance="authStore.user?.balance || 0"
        :is-simple="authStore.isSimpleMode"
        :platform-quotas="platformQuotas"
      />
      <CheckinUser id="checkin" class="scroll-mt-24" data-tour="dashboard-checkin" />
      <UserDashboardCharts
        v-if="stats"
        v-model:startDate="startDate"
        v-model:endDate="endDate"
        v-model:granularity="granularity"
        :loading="loadingCharts"
        :trend="trendData"
        :models="modelStats"
        @date-range-change="loadCharts"
        @granularity-change="loadCharts"
        @refresh="refreshAll"
      />
    </div>
  </AppLayout>
</template>
