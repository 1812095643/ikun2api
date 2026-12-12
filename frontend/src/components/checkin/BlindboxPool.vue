<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ClockCircleOutlined, GiftOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import { checkinMoney } from '@/api/checkin'
import type { BlindboxStatus, BlindboxTier } from '@/api/blindbox'

const props = defineProps<{ status: BlindboxStatus; busy: boolean }>()
defineEmits<{ buy: [] }>()
const router = useRouter()
const tick = shallowRef(0)
const observedAt = shallowRef(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
watch(() => props.status.server_time, () => { observedAt.value = Date.now() })
const remaining = computed(() => {
  void tick.value
  const seconds = Math.max(0, Math.floor((Date.parse(props.status.round.draw_at) - Date.parse(props.status.server_time) - (Date.now() - observedAt.value)) / 1000))
  return `${String(Math.floor(seconds / 3600)).padStart(2, '0')}:${String(Math.floor(seconds / 60) % 60).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
})
const percent = (count: number) => props.status.round.count ? `${((count * 100) / props.status.round.count).toFixed(1)}%` : '—'
const needsCheckin = computed(() => props.status.enabled && props.status.round.status === 'open' && remaining.value !== '00:00:00' && !props.status.eligibility.checked_in)
const columns = [
  { key: 'amount', label: '返还金额' }, { key: 'result', label: '收益类型' },
  { key: 'count', label: '份数' }, { key: 'probability', label: '每份概率' },
]
function tierLabel(tier: BlindboxTier) { return tier.result === 'win' ? '盈利' : tier.result === 'even' ? '保本' : '亏损' }
function tierColor(tier: BlindboxTier) { return tier.result === 'win' ? 'success' : tier.result === 'even' ? 'processing' : 'default' }
onMounted(() => { timer = setInterval(() => { tick.value++ }, 1000) })
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <section class="lottery-user-surface blindbox-pool" aria-label="当前盲盒奖池">
    <header class="lottery-panel-heading blindbox-pool-header">
      <div><h3>本场奖池</h3><small>{{ status.round.date }} · {{ status.round.spec.draw_time }} 开奖</small></div>
      <span class="blindbox-countdown"><ClockCircleOutlined aria-hidden="true" />{{ status.round.status === 'settled' ? '已开奖' : remaining === '00:00:00' ? '等待结算' : remaining }}</span>
    </header>
    <dl class="blindbox-metrics">
      <div><dt>奖池金额</dt><dd>{{ checkinMoney(status.round.total_paid) }}</dd></div>
      <div><dt>参与人数</dt><dd>{{ status.participants }}<small>人</small></dd></div>
      <div><dt>售出份数</dt><dd>{{ status.round.count }}<small>份</small></dd></div>
    </dl>
    <div class="blindbox-purchase">
      <div><p>今日消费 <strong>{{ checkinMoney(status.eligibility.usage_amount) }}</strong></p>
        <small>可购 {{ status.eligibility.limit }} · 已购 {{ status.eligibility.bought }} · 剩余 {{ status.eligibility.remaining }} 份</small>
      </div>
      <AntButton v-if="needsCheckin" @click="router.push({ name: 'Dashboard', hash: '#checkin' })">去签到</AntButton>
      <AntButton v-else type="primary" :loading="busy" :disabled="!status.eligibility.can_buy || remaining === '00:00:00'" @click="$emit('buy')">
        <template #icon><GiftOutlined aria-hidden="true" /></template>{{ status.eligibility.can_buy ? `${checkinMoney(status.round.spec.price)} / 份 · 参与` : status.eligibility.reason }}
      </AntButton>
    </div>
    <header class="lottery-panel-heading blindbox-probability-header">
      <h4>奖励与概率</h4><div><span>亏损 {{ percent(status.plan.lose) }}</span><span>保本 {{ percent(status.plan.even) }}</span><span class="lottery-money">盈利 {{ percent(status.plan.win) }}</span></div>
    </header>
    <DataTable :columns="columns" :data="status.plan.tiers" row-key="amount" fluid :sticky-first-column="false">
      <template #cell-amount="{ value }"><strong>{{ checkinMoney(value) }}</strong></template>
      <template #cell-result="{ row }"><AntTag :color="tierColor(row)">{{ tierLabel(row) }}</AntTag></template>
      <template #cell-probability="{ value }">{{ value }}%</template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="等待首份参与后生成奖池" /></template>
    </DataTable>
    <p class="blindbox-probability-note">概率随份数变化，以截止时公示为准，每份同概率随机分配。</p>
    <AntCollapse class="blindbox-rules" ghost>
      <AntCollapsePanel key="rules" header="参与规则">
        <ol>
          <li>当天完成签到且有已入账的模型消费。每 {{ status.eligibility.usage_per_chance }} 额度消费可购 1 份，不足一份按一份计算，盲盒支出不计入模型消费。</li>
          <li>每份 {{ checkinMoney(status.round.spec.price) }}，开奖前截止，以服务器时间为准。本场最多 10,000 份。</li>
          <li>购买余额全部组成奖池并返还。每份 {{ checkinMoney(status.round.spec.minimum) }} 至 {{ checkinMoney(status.round.spec.maximum) }}，目标 30% 保本，其余亏损或盈利，实际比例见公示。单份参与原额返还。</li>
          <li>开奖后自动到账，开盒仅展示结果。奖励不计入充值资格或邀请返利，同一笔购买重试不会重复扣款。</li>
          <li>首份购买后锁定本场售价、奖励及开奖时间。参与榜公示份数，中奖榜仅展示整场净赚用户。</li>
        </ol>
      </AntCollapsePanel>
    </AntCollapse>
  </section>
</template>
