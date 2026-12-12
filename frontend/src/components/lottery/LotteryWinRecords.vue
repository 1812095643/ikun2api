<script setup lang="ts">
import { computed } from 'vue'
import { ShareAltOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import { lotteryMoney, lotteryTime, prizeNames, type LotteryWin } from '@/api/lottery'

defineProps<{ items: LotteryWin[]; busy: number | null; loading?: boolean }>()
defineEmits<{ claim: [win: LotteryWin]; share: [win: LotteryWin]; detail: [id: number] }>()
const columns = computed(() => [
  { key: 'title', label: '中奖活动' }, { key: 'prize_key', label: '奖项' },
  { key: 'amount', label: '中奖金额' }, { key: 'created_at', label: '中奖时间' },
  { key: 'claimed_at', label: '到账情况' }, { key: 'actions', label: '操作' },
])
function prizeLabel(win: LotteryWin) { return prizeNames[win.prize_key] }
</script>

<template>
  <DataTable :columns="columns" :data="items" :loading="loading" row-key="id" :sticky-first-column="false">
    <template #cell-title="{ row }"><AntButton class="lottery-table-title" type="link" @click="$emit('detail', row.lottery_id)">{{ row.title }}</AntButton></template>
    <template #cell-prize_key="{ row }">{{ prizeLabel(row) }}</template>
    <template #cell-amount="{ value }"><strong class="lottery-money">+ ${{ lotteryMoney(value) }}</strong></template>
    <template #cell-created_at="{ value }">{{ lotteryTime(value) }}</template>
    <template #cell-claimed_at="{ row }">
      <AntTag :color="row.claimed_at ? 'success' : 'warning'">{{ row.claimed_at ? '已到账' : '待领取' }}</AntTag>
      <small v-if="row.claimed_at" class="lottery-table-meta">{{ lotteryTime(row.claimed_at) }}<span v-if="row.redeem_id"> · 流水 #{{ row.redeem_id }}</span></small>
    </template>
    <template #cell-actions="{ row }"><div class="lottery-table-actions">
      <AntButton v-if="!row.claimed_at" type="primary" size="small" :loading="busy === row.id" :disabled="busy !== null" @click="$emit('claim', row)">领取奖金</AntButton>
      <AntButton size="small" @click="$emit('share', row)"><template #icon><ShareAltOutlined aria-hidden="true" /></template>一键炫耀</AntButton>
    </div></template>
    <template #empty><div class="lottery-console-empty">暂无中奖记录</div></template>
  </DataTable>
</template>
