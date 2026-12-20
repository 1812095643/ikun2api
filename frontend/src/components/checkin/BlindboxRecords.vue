<script setup lang="ts">
import { computed } from 'vue'
import { GiftOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPagination from 'ant-design-vue/es/pagination'
import DataTable from '@/components/common/DataTable.vue'
import { checkinMoney } from '@/api/checkin'
import type { BlindboxEntry, BlindboxEntryPage } from '@/api/blindbox'

const props = withDefaults(defineProps<{ history: BlindboxEntryPage; loading: boolean; opening?: number | null; admin?: boolean }>(), { opening: null, admin: false })
defineEmits<{ page: [value: number]; open: [value: BlindboxEntry] }>()
const columns = computed(() => [
  ...(props.admin ? [{ key: 'username', label: '用户' }] : []),
  { key: 'date', label: '场次日期' }, { key: 'ordinal', label: '份数' },
  { key: 'paid', label: '支付余额' }, { key: 'reward', label: '返还余额' },
  { key: 'result', label: '净收益' }, ...(!props.admin ? [{ key: 'actions', label: '操作' }] : []),
])
function profit(entry: BlindboxEntry) {
  if (entry.reward === null) return '—'
  const value = Number(entry.reward) - Number(entry.paid)
  return `${value > 0 ? '+' : value < 0 ? '−' : ''}${checkinMoney(Math.abs(value).toFixed(2))}`
}
</script>

<template>
  <section class="lottery-user-surface lottery-blindbox-records" aria-label="盲盒参与记录">
    <header class="lottery-panel-heading"><h3>{{ admin ? '全部参与记录' : '我的盲盒' }}</h3><small>{{ history.total }} 条记录</small></header>
    <DataTable :columns="columns" :data="history.items" :loading="loading" row-key="id" :sticky-first-column="false">
      <template #cell-username="{ row }">{{ row.username || '用户' }} <small class="reward-inline-muted">#{{ row.user_id }}</small></template>
      <template #cell-ordinal="{ value }">第 {{ value }} 份</template>
      <template #cell-paid="{ value }">{{ checkinMoney(value) }}</template>
      <template #cell-reward="{ row }">{{ row.reward === null ? '等待开奖' : admin || row.opened_at ? checkinMoney(row.reward) : '已到账 · 待开盒' }}</template>
      <template #cell-result="{ row }"><span :class="{ 'lottery-money': (admin || row.opened_at) && Number(row.reward) > Number(row.paid) }">{{ admin || row.opened_at ? profit(row) : '—' }}</span></template>
      <template #cell-actions="{ row }">
        <AntButton size="small" :loading="opening === row.id" :disabled="row.reward === null || opening !== null" @click="$emit('open', row)">
          <template #icon><GiftOutlined aria-hidden="true" /></template>{{ row.opened_at ? '查看' : '开盲盒' }}
        </AntButton>
      </template>
      <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="还没有盲盒参与记录" /></template>
    </DataTable>
    <AntPagination v-if="history.total > history.page_size" :total="history.total" :current="history.page" :page-size="history.page_size"
      :show-size-changer="false" :disabled="loading" size="small" show-less-items @change="$emit('page', $event)" />
  </section>
</template>
