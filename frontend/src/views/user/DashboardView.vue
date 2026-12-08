<script setup lang="ts">
import { nextTick, onMounted, shallowRef, useTemplateRef } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import CheckinUser from '@/components/checkin/CheckinUser.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardAnnouncements from '@/components/user/dashboard/UserDashboardAnnouncements.vue'
import UserDashboardLottery from '@/components/user/dashboard/UserDashboardLottery.vue'
import UserDashboardTeams from '@/components/user/dashboard/UserDashboardTeams.vue'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import UserPlatformUsage from '@/components/user/dashboard/UserPlatformUsage.vue'
import '@/styles/dashboard.css'
import type { TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const { t } = useI18n()
const authStore = useAuthStore()
const { menuVisible } = useMenuVisibility()
const route = useRoute()
const stats = shallowRef<UserStatsType | null>(null)
const loading = shallowRef(false)
const loadingCharts = shallowRef(false)
const chartsFailed = shallowRef(false)
let chartRequest = 0
const trendData = shallowRef<TrendDataPoint[]>([])
const modelStats = shallowRef<ModelStat[]>([])
const platformQuotas = shallowRef<PlatformQuotaItem[] | null>(null)
const lottery = shallowRef<InstanceType<typeof UserDashboardLottery> | null>(null)
const teams = useTemplateRef('teams')

const startDate = shallowRef(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = shallowRef(formatDateLocalInput(new Date()))
const granularity = shallowRef<'day' | 'hour'>('day')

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
  const request = ++chartRequest
  loadingCharts.value = true
  chartsFailed.value = false
  const range = { start_date: startDate.value, end_date: endDate.value }
  try {
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({ ...range, granularity: granularity.value }),
      usageAPI.getDashboardModels(range),
    ])
    if (request !== chartRequest) return
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch (error) {
    if (request !== chartRequest) return
    chartsFailed.value = true
    console.error('Failed to load charts:', error)
  } finally {
    if (request === chartRequest) loadingCharts.value = false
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
  void lottery.value?.refresh()
  void teams.value?.refresh()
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
    <div class="dash-page dash-page--personal">
      <section class="dash-section" aria-labelledby="personal-overview-heading">
        <div class="dash-section-head"><h2 id="personal-overview-heading">{{ t('dashboard.accountOverview') }}</h2></div>
        <UserDashboardStats v-if="stats" :stats="stats" :balance="authStore.user?.balance || 0" :is-simple="authStore.isSimpleMode" />
        <div v-else class="dash-panel dash-empty" :aria-busy="loading">
          <LoadingSpinner v-if="loading" />
          <span v-else role="status">{{ t('dashboard.dataUnavailable') }}</span>
        </div>
      </section>
      <UserDashboardCharts v-model:start-date="startDate" v-model:end-date="endDate" v-model:granularity="granularity"
        :loading="loadingCharts" :refreshing="loading" :failed="chartsFailed" :trend="trendData" :models="modelStats"
        @range-change="loadCharts" @granularity-change="loadCharts" @refresh="refreshAll" />
      <div class="dash-community" :class="{ 'dash-community--paired': menuVisible('/announcements') }">
        <CheckinUser id="checkin" class="scroll-mt-24" data-tour="dashboard-checkin">
          <template #extra>
            <UserDashboardLottery v-if="menuVisible('/lottery')" ref="lottery" />
          </template>
        </CheckinUser>
        <UserDashboardAnnouncements v-if="menuVisible('/announcements')" />
      </div>
      <div v-if="!authStore.isSimpleMode" class="dash-main-grid dash-personal-resources">
        <UserPlatformUsage v-if="stats" :stats="stats" :is-simple="false" :platform-quotas="platformQuotas" />
        <UserDashboardTeams v-if="menuVisible('/teams')" ref="teams" />
      </div>
    </div>
  </AppLayout>
</template>
