<script setup lang="ts">
import { computed } from 'vue'
import { GiftOutlined, ShareAltOutlined, CheckCircleOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import { lotteryMoney, lotteryTime, prizeNames, type LotteryActivity, type LotteryWin } from '@/api/lottery'
import LotteryOverview from './LotteryOverview.vue'
import { lotteryJoinWindow } from '@/utils/lotteryRegistration'
const props = defineProps<{ item: LotteryActivity; now: number; busy?: boolean }>()
defineEmits<{ claim: [win: LotteryWin]; share: [win: LotteryWin]; join: [item: LotteryActivity] }>()
const registrationLabel = computed(() => {
  const state = lotteryJoinWindow(props.item, props.now)
  if (state.due) return '本场报名已截止'
  if (!state.started) return '报名尚未开始'
  if (state.full) return '本场名额已满'
  if (!props.item.eligible) return props.item.eligibility_message || '暂未满足报名条件'
  return ''
})
const winnerColumns = [{ key: 'prize_key', label: '奖项' }, { key: 'user_name', label: '中奖用户' }, { key: 'amount', label: '奖金' }]
const winners = computed(() => (props.item.winners || []).map((winner, index) => ({ ...winner, rowKey: index })))
function prizeLabel(win: LotteryWin) { return prizeNames[win.prize_key] }
</script>

<template>
  <div class="lottery-detail">
    <LotteryOverview :item="item" />
    <div v-if="item.status === 'open'" class="lottery-detail-registration">
      <AntTag v-if="item.joined" color="success"><template #icon><CheckCircleOutlined /></template>已报名，等待开奖</AntTag>
      <span v-else-if="registrationLabel" class="lottery-muted" role="status">{{ registrationLabel }}</span>
      <AntButton v-else type="primary" :loading="busy" @click="$emit('join', item)">立即报名</AntButton>
    </div>
    <section v-if="item.status === 'drawn'" class="lottery-detail-result" :class="{ 'is-winner': item.my_win }" aria-live="polite">
      <template v-if="item.my_win">
        <GiftOutlined aria-hidden="true" />
        <span>{{ prizeNames[item.my_win.prize_key] }}</span>
        <strong><small>$</small>{{ lotteryMoney(item.my_win.amount) }}</strong>
        <span class="lottery-muted">{{ item.my_win.claimed_at ? '奖金已存入余额' : '待领取' }}</span>
        <div class="lottery-actions">
          <AntButton v-if="!item.my_win.claimed_at" type="primary" :loading="busy" @click="$emit('claim', item.my_win)">领取奖金</AntButton>
          <AntButton @click="$emit('share', item.my_win)"><template #icon><ShareAltOutlined aria-hidden="true" /></template>一键炫耀</AntButton>
        </div>
      </template>
      <template v-else><span>{{ item.joined ? '本次未中奖，期待下次好运' : '本场已开奖' }}</span></template>
    </section>
    <section v-if="item.status === 'drawn'" class="lottery-detail-winners">
      <header class="lottery-panel-heading"><h3>中奖名单</h3><small>{{ lotteryTime(item.drawn_at) }}</small></header>
      <DataTable :columns="winnerColumns" :data="winners" :sticky-first-column="false" row-key="rowKey" fluid>
        <template #cell-prize_key="{ row }">{{ prizeLabel(row) }}</template>
        <template #cell-user_name="{ value }">{{ value || '幸运用户' }}</template>
        <template #cell-amount="{ value }"><span class="lottery-money">${{ lotteryMoney(value) }}</span></template>
        <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="本场暂无中奖用户" /></template>
      </DataTable>
      <p v-if="(item.winners?.length || 0) >= 100" class="lottery-muted">展示前 100 位，个人结果以中奖记录为准。</p>
    </section>
  </div>
</template>
