<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ReloadOutlined, TrophyOutlined, WalletOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import BlindboxSection from '@/components/checkin/BlindboxSection.vue'
import LotteryUserActivityCard from './LotteryUserActivityCard.vue'
import LotteryWinRecords from './LotteryWinRecords.vue'
import LotteryShareDialog from './LotteryShareDialog.vue'
import LotteryDetail from './LotteryDetail.vue'
import LotteryHistory from './LotteryHistory.vue'
import { useLottery } from '@/composables/workspace/useLottery'
import { lotteryMoney } from '@/api/lottery'
import { useAppStore } from '@/stores/app'
import { useNavigationStore } from '@/stores/navigation'
import { lotteryLinkActivity } from '@/utils/lotteryRegistration'

type LotteryTab = 'activities' | 'participations' | 'wins' | 'blindbox'
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const notices = useNavigationStore()
const pendingBoxes = computed(() => notices.personal?.unopened_boxes ?? 0)
const tab = computed<LotteryTab>(() => {
  const value = route.query.tab
  return value === 'participations' || value === 'wins' || value === 'blindbox' ? value : 'activities'
})
const {
  items, wins, total, winTotal, winAmount, page, winPage, historyRevision, filter,
  loading, busy, error, feedback, detail, detailId, detailLoading, detailError,
  share, now, joinedID, pending, load, join, claim, openDetail, closeDetail,
  openShare, changeFilter,
} = useLottery()

const tabs = computed(() => [
  { value: 'activities', label: '抽奖大厅' },
  { value: 'participations', label: '我的参与' },
  { value: 'wins', label: pending.value ? `中奖记录 · ${pending.value} 待领取` : '中奖记录' },
  { value: 'blindbox', label: pendingBoxes.value ? `每日盲盒 · ${pendingBoxes.value}` : '每日盲盒' },
])
const filters = [{ value: 'open', label: '正在报名' }, { value: 'drawn', label: '往期活动' }]

watch(error, (message) => {
  if (!message) return
  app.showError(message)
  error.value = ''
})
watch(feedback, (message) => { if (message) app.showSuccess(message) })
watch(detailError, (message) => { if (message) app.showError(message) })
watch(() => route.query.activity, (value, previous) => {
  const id = lotteryLinkActivity(value)
  if (id !== null) void openDetail(id)
  else if (previous !== undefined) closeDetail()
}, { immediate: true })

function closeActivityDetail() {
  closeDetail()
  if (route.query.activity !== undefined) void router.replace({ query: { ...route.query, activity: undefined } })
}

function changeTab(value: string | number) {
  const nextTab = tabs.value.find(item => item.value === value)?.value
  if (!nextTab || nextTab === tab.value) return
  void router.replace({ query: { ...route.query, tab: nextTab === 'activities' ? undefined : nextTab } })
}

function changePage(value: number, history = false) {
  if (history) winPage.value = value
  else page.value = value
  void load()
}
</script>

<template>
  <section class="lottery-area lottery-console">
    <header class="lottery-console-toolbar">
      <AntSegmented class="ikun-page-switcher lottery-page-switcher" :value="tab" :options="tabs"
        aria-label="抽奖页面" data-tour="lottery-tabs" @change="changeTab" />
      <div v-if="tab === 'activities' || tab === 'wins'" class="lottery-console-tools">
        <AntSegmented v-if="tab === 'activities'" class="lottery-filter-switcher" :value="filter"
          :options="filters" aria-label="活动状态" @change="changeFilter(String($event))" />
        <span v-if="tab === 'activities'" class="lottery-count">{{ total }} 场活动</span>
        <AntButton :loading="loading" @click="load()">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>刷新
        </AntButton>
      </div>
    </header>

    <template v-if="tab === 'activities'">
      <div v-if="loading && !items.length" class="lottery-activity-grid" aria-label="正在读取活动" aria-busy="true">
        <div v-for="index in 2" :key="index" class="lottery-user-surface lottery-card-skeleton">
          <AntSkeleton active :paragraph="{ rows: 5 }" />
        </div>
      </div>
      <AntEmpty v-else-if="!items.length" class="lottery-user-surface lottery-console-empty"
        :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="filter === 'open' ? '暂无进行中的活动' : '暂无往期活动'" />
      <div v-else class="lottery-activity-grid" :aria-busy="loading">
        <LotteryUserActivityCard v-for="item in items" :key="item.id" :item="item" :now="now"
          :busy="busy === item.id" :disabled="busy !== null" :confirmed="joinedID === item.id"
          @join="join(item)" @detail="openDetail(item.id)" />
      </div>
      <AntPagination v-if="total > 12" class="lottery-console-pagination" :current="page" :total="total"
        :page-size="12" :disabled="loading" :show-size-changer="false" show-less-items @change="changePage($event)" />
    </template>

    <LotteryHistory v-else-if="tab === 'participations'" :revision="historyRevision" :busy="busy"
      @detail="openDetail" @claim="claim" @share="openShare" />

    <template v-else-if="tab === 'wins'">
      <div class="lottery-win-metrics">
        <div class="lottery-user-surface lottery-win-metric">
          <TrophyOutlined aria-hidden="true" /><span>累计中奖</span><strong>{{ winTotal }}<small>次</small></strong>
        </div>
        <div class="lottery-user-surface lottery-win-metric">
          <WalletOutlined aria-hidden="true" /><span>中奖总额</span><strong><small>$</small>{{ lotteryMoney(winAmount) }}</strong>
        </div>
      </div>
      <div class="lottery-user-surface lottery-records-surface">
        <LotteryWinRecords :items="wins" :busy="busy" :loading="loading" @claim="claim" @share="openShare" @detail="openDetail" />
        <AntPagination v-if="winTotal > 20" class="lottery-console-pagination" :current="winPage" :total="winTotal"
          :page-size="20" :disabled="loading" :show-size-changer="false" show-less-items @change="changePage($event, true)" />
      </div>
    </template>

    <BlindboxSection v-else />

    <AntDrawer :open="detailId !== null" :title="detail?.spec.title || '活动详情'" width="min(100%, 660px)"
      root-class-name="lottery-user-drawer" :aria-label="detail?.spec.title || '活动详情'" role="dialog" aria-modal="true"
      destroy-on-close :body-style="{ padding: '20px' }" @close="closeActivityDetail">
      <AntSkeleton v-if="detailLoading" active :paragraph="{ rows: 7 }" />
      <AntEmpty v-else-if="detailError" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂时无法读取活动">
        <AntButton v-if="detailId !== null" @click="openDetail(detailId)">重新读取</AntButton>
      </AntEmpty>
      <LotteryDetail v-else-if="detail" :item="detail" :now="now" :busy="busy !== null" @join="join" @claim="claim" @share="openShare" />
    </AntDrawer>
    <LotteryShareDialog :win="share" @close="share = null" />
  </section>
</template>
