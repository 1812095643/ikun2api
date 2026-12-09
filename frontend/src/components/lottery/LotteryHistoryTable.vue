<script setup lang="ts">
import { computed } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import { ShareAltOutlined } from '@ant-design/icons-vue'
import DataTable from '@/components/common/DataTable.vue'
import { lotteryMoney, participationNames, prizeNames, type LotteryParticipation, type LotteryWin } from '@/api/lottery'

const props = defineProps<{ items: LotteryParticipation[]; manage: boolean; busy: number | null; fixedActivity?: boolean; loading: boolean }>()
const emit = defineEmits<{ detail: [id: number]; claim: [win: LotteryWin]; share: [win: LotteryWin] }>()
const showDrawnColumns = computed(() => !props.fixedActivity || props.items.some(item => item.activity_status === 'drawn'))
const columns = computed(() => [
  ...(!props.fixedActivity ? [{ key: 'title', label: '活动' }] : []),
  ...(props.manage ? [{ key: 'username', label: '参与用户' }] : []),
  { key: 'joined_at', label: '报名时间' },
  { key: 'result', label: '参与结果' },
  ...(showDrawnColumns.value ? [
    { key: 'amount', label: '奖项 / 金额' },
    { key: 'drawn_at', label: '开奖时间' },
    { key: 'claimed_at', label: '到账情况' },
  ] : []),
  ...(!props.manage ? [{ key: 'actions', label: '操作' }] : []),
])
function recordTime(value: string | null) {
  return value ? new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
  }).format(new Date(value)) : '—'
}
function resultLabel(item: LotteryParticipation) { return participationNames[item.result] }
function resultColor(item: LotteryParticipation) {
  return item.result === 'won' ? 'success' : item.result === 'pending' ? 'processing' : 'default'
}
function prizeLabel(item: LotteryParticipation) { return item.prize_key ? prizeNames[item.prize_key] : '' }
function winAction(item: LotteryParticipation, action: 'claim' | 'share') {
  if (!item.win_id || !item.prize_key) return
  const win: LotteryWin = {
    id: item.win_id, lottery_id: item.lottery_id, title: item.title, user_id: item.user_id,
    user_email: item.email, user_name: item.username, prize_key: item.prize_key, amount: item.amount,
    created_at: item.drawn_at || item.joined_at, claimed_at: item.claimed_at, redeem_id: item.redeem_id || undefined,
  }
  if (action === 'claim') emit('claim', win)
  else emit('share', win)
}
</script>

<template>
  <DataTable class="lottery-participation-table" :columns="columns" :data="items" :loading="loading" row-key="id" :sticky-first-column="false">
    <template #cell-title="{ row }">
      <AntButton type="link" class="lottery-table-title" @click="emit('detail', row.lottery_id)">{{ row.title }}</AntButton>
      <small class="lottery-table-meta">活动 #{{ row.lottery_id }} · 报名 #{{ row.id }}</small>
    </template>
    <template #cell-username="{ row }"><span>{{ row.username || '用户' }} <small>#{{ row.user_id }}</small></span><small class="lottery-table-meta">{{ row.email }}</small></template>
    <template #cell-joined_at="{ value }">{{ recordTime(value) }}</template>
    <template #cell-result="{ row }"><AntTag :color="resultColor(row)">{{ resultLabel(row) }}</AntTag></template>
    <template #cell-amount="{ row }">
      <template v-if="row.prize_key"><strong class="lottery-money">${{ lotteryMoney(row.amount) }}</strong><small class="lottery-table-meta">{{ prizeLabel(row) }}</small></template>
      <span v-else class="lottery-muted">—</span>
    </template>
    <template #cell-drawn_at="{ value }">{{ recordTime(value) }}</template>
    <template #cell-claimed_at="{ row }">
      <template v-if="row.win_id"><AntTag :color="row.claimed_at ? 'success' : 'warning'">{{ row.claimed_at ? '已到账' : '待领取' }}</AntTag>
        <small v-if="row.claimed_at" class="lottery-table-meta">{{ recordTime(row.claimed_at) }}<span v-if="row.redeem_id"> · 流水 #{{ row.redeem_id }}</span></small>
      </template><span v-else class="lottery-muted">—</span>
    </template>
    <template #cell-actions="{ row }">
      <div class="lottery-table-actions">
        <AntButton v-if="row.win_id && !row.claimed_at" type="primary" size="small" :loading="busy === row.win_id" :disabled="busy !== null" @click="winAction(row, 'claim')">领取奖金</AntButton>
        <AntButton v-if="row.win_id" size="small" @click="winAction(row, 'share')"><template #icon><ShareAltOutlined aria-hidden="true" /></template>炫耀</AntButton>
        <AntButton v-else type="link" size="small" @click="emit('detail', row.lottery_id)">活动详情</AntButton>
      </div>
    </template>
  </DataTable>
</template>
