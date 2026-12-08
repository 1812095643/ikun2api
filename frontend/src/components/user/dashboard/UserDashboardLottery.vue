<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { RouterLink } from 'vue-router'
import { GiftOutlined, RightOutlined } from '@ant-design/icons-vue'
import { useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { lotteryAPI, type LotteryActivity } from '@/api/lottery'
import { lotteryJoinWindow } from '@/utils/lotteryRegistration'
import { formatDate } from '@/utils/format'

const MAX_PREVIEW_ACTIVITIES = 2
const { t, locale } = useI18n()
const items = shallowRef<LotteryActivity[]>([])
const loading = shallowRef(false)
const failed = shallowRef(false)
const now = shallowRef(Date.now())
let clockOffset = 0
let disposed = false

function isActive(item: LotteryActivity, timestamp: number) {
  const { started, due } = lotteryJoinWindow(item, timestamp)
  return item.status === 'open' && started && !due
}

const activeItems = computed(() => items.value
  .filter(item => isActive(item, now.value))
  .slice(0, MAX_PREVIEW_ACTIVITIES)
  .map(item => ({
    item,
    state: item.joined ? 'joined' : lotteryJoinWindow(item, now.value).full ? 'full' : 'open',
  })))
const money = computed(() => new Intl.NumberFormat(locale.value, {
  style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol', maximumFractionDigits: 8,
}))

function drawLabel(item: LotteryActivity) {
  if (item.spec.draw_mode === 'full' || !item.spec.draw_at) {
    return t('dashboard.lottery.drawWhenFull', { count: item.spec.capacity })
  }
  const date = formatDate(item.spec.draw_at, {
    timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }, locale.value)
  return item.spec.draw_mode === 'either'
    ? t('dashboard.lottery.drawWhenEither', { date, count: item.spec.capacity })
    : t('dashboard.lottery.drawAt', { date })
}

async function refresh() {
  if (loading.value) return
  loading.value = true
  failed.value = false
  const available: LotteryActivity[] = []
  try {
    for (let page = 1; !disposed; page++) {
      const result = await lotteryAPI.list(false, page, 'open')
      if (disposed) return
      const serverTime = Date.parse(result.server_time)
      if (Number.isFinite(serverTime)) clockOffset = serverTime - Date.now()
      now.value = Date.now() + clockOffset
      available.push(...result.items)
      // 尚未开始的活动同样属于 open，需要跳过这些记录才能正确判断空状态。
      if (!result.items.length || available.length >= result.total ||
          available.filter(item => isActive(item, now.value)).length >= MAX_PREVIEW_ACTIVITIES) break
    }
    items.value = available
  } catch {
    if (!disposed) failed.value = true
  } finally {
    if (!disposed) loading.value = false
  }
}

onMounted(refresh)
onScopeDispose(() => { disposed = true })
useIntervalFn(() => { now.value = Date.now() + clockOffset }, 30_000)
defineExpose({ refresh })
</script>

<template>
  <section class="dash-lottery" aria-labelledby="dashboard-lottery-heading" :aria-busy="loading">
    <div class="dash-lottery-head">
      <h4 id="dashboard-lottery-heading" class="dash-community-title">
        <GiftOutlined aria-hidden="true" />{{ t('dashboard.lottery.title') }}
      </h4>
      <RouterLink :to="{ name: 'WorkspaceLottery' }" class="dash-inline-action">
        {{ t('dashboard.lottery.viewAll') }}<RightOutlined aria-hidden="true" />
      </RouterLink>
    </div>
    <ul v-if="activeItems.length" class="dash-lottery-list">
      <li v-for="{ item, state } in activeItems" :key="item.id">
        <RouterLink class="dash-lottery-entry" :title="item.spec.title"
          :to="{ name: 'WorkspaceLottery', query: { activity: String(item.id) } }">
          <span class="dash-lottery-entry-head">
            <strong>{{ item.spec.title }}</strong>
            <span class="dash-lottery-state" :class="{ 'is-full': state === 'full' }">{{ t(`dashboard.lottery.${state}`) }}</span>
          </span>
          <span class="dash-lottery-meta">
            <span>{{ drawLabel(item) }}</span>
            <span v-if="Number(item.prize_total) > 0">{{ t('dashboard.lottery.prizePool', { amount: money.format(Number(item.prize_total)) }) }}</span>
          </span>
        </RouterLink>
      </li>
    </ul>
    <div v-else class="dash-lottery-placeholder" role="status">
      <span>{{ t(loading ? 'common.loading' : failed ? 'dashboard.lottery.unavailable' : 'dashboard.lottery.empty') }}</span>
      <button v-if="failed && !loading" type="button" class="dash-inline-action" @click="refresh">
        {{ t('common.refresh') }}
      </button>
    </div>
  </section>
</template>
