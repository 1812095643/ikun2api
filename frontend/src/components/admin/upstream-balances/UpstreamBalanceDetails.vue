<script setup lang="ts">
import { computed } from 'vue'
import { ExportOutlined, SettingOutlined, SyncOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import DataTable from '@/components/common/DataTable.vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { balanceComparisonLabel, balanceScopeLabel, formatBalanceTime, formatUpstreamBalance, type UpstreamBalance } from '@/api/upstreamBalances'
import { balanceThreshold, groupBalanceReadings, upstreamHasError } from '@/utils/upstreamBalanceList'

const props = defineProps<{ item: UpstreamBalance | null; refreshing?: boolean }>()
const emit = defineEmits<{ close: []; refresh: [id: string]; edit: [item: UpstreamBalance] }>()
const columns = [
  { key: 'source', label: '来源账号' }, { key: 'balance', label: '余额 / 额度', width: 123 },
  { key: 'scope', label: '口径', width: 111 }, { key: 'result', label: '查询结果', width: 178 },
]
const readings = computed(() => props.item ? groupBalanceReadings(props.item) : [])
const preparing = computed(() => !!(props.item?.queued || props.item?.checking))
</script>

<template>
  <AccountDrawer :show="!!item" title="余额明细" width="wide" @close="emit('close')">
    <template v-if="item">
      <section class="balance-detail-summary">
        <div class="identity">
          <span>{{ item.name }}</span>
          <a :href="item.url" target="_blank" rel="noopener noreferrer" :title="item.url">{{ item.url }} <ExportOutlined /></a>
        </div>
        <div class="summary-balance">
          <strong :class="{ low: item.alert.low }">{{ formatUpstreamBalance(item.snapshot.balance, item.snapshot.unit, item.snapshot.unlimited) }}</strong>
          <span class="meta">{{ balanceScopeLabel(item.snapshot.scope) === '—' ? '可用余额' : balanceScopeLabel(item.snapshot.scope) }}</span>
        </div>
        <div class="summary-meta">
          <AntBadge v-if="preparing" status="processing" :text="item.checking ? '查询中' : '已排队'" />
          <AntTag v-else-if="item.last_checked_at" :color="upstreamHasError(item) || item.snapshot.comparison === 'different' ? 'warning' : 'success'">{{ balanceComparisonLabel(item.snapshot.comparison) }}</AntTag>
          <AntTag v-if="item.alert.low" color="red">低余额 · 阈值 {{ balanceThreshold(item) }}</AntTag>
          <time :datetime="item.last_checked_at || undefined" :title="item.last_checked_at || undefined">{{ item.last_checked_at ? `最近查询 ${formatBalanceTime(item.last_checked_at)}` : '尚未查询' }}</time>
          <span v-if="item.config.monitor_enabled && item.next_check_at">下次 {{ formatBalanceTime(item.next_check_at) }}</span>
        </div>
      </section>
      <AntAlert v-if="item.snapshot.last_valid" type="info" class="detail-alert" show-icon
        :message="`上次有效余额 ${formatUpstreamBalance(item.snapshot.last_valid.balance, item.snapshot.last_valid.unit, item.snapshot.last_valid.unlimited)} · ${formatBalanceTime(item.snapshot.last_valid.at)}`" />
      <AntAlert v-if="item.snapshot.error" class="detail-alert" type="warning" show-icon :message="item.snapshot.error" />
      <div class="detail-table">
        <DataTable :columns="columns" :data="readings" :loading="preparing && !readings.length" row-key="index"
          :sticky-first-column="false" :sticky-actions-column="false" fluid>
          <template #cell-source="{ row }">
            <div v-for="(id, index) in row.account_ids" :key="id" class="reading-source">
              <RouterLink :to="{ path: '/admin/accounts', query: { account_id: String(id) } }" :title="`编辑账号 ${row.account_names[index]}`">
                <span class="meta">#{{ id }}</span> {{ row.account_names[index] }}
              </RouterLink>
              <AntTag v-if="id === item.config.preferred_account_id" color="blue">监控来源</AntTag>
            </div>
          </template>
          <template #cell-balance="{ row }"><span class="amount">{{ formatUpstreamBalance(row.balance, row.unit, row.unlimited) }}</span></template>
          <template #cell-scope="{ row }">{{ balanceScopeLabel(row.scope) }}<div v-if="row.owner" class="meta">{{ row.owner }}</div><div v-else-if="row.scope === 'wallet'" class="meta">归属待确认</div></template>
          <template #cell-result="{ row }"><span v-if="row.error" class="warning">{{ row.error }}</span><span v-else-if="row.conflict" class="warning">同一钱包读数不同</span><AntBadge v-else status="success" text="查询成功" /></template>
          <template #empty><AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="preparing ? '正在读取上游余额' : '查询后会在这里显示各个 Key 的读数'" /></template>
        </DataTable>
      </div>
      <p class="meta help">{{ item.token_configured && item.config.kind !== 'sub2api' ? '当前使用独立钱包令牌，模型 Key 的额度需在上游查看。' : '同一钱包只显示一次，独立钱包和未知归属分别展示。自动监控取同口径最低值。' }}</p>
      <AntAlert v-if="item.alert.error && item.alert.error !== item.snapshot.error" class="detail-alert" type="warning" show-icon :message="item.alert.error" />
      <p v-if="item.alert.last_sent" class="meta help">最近余额提醒 {{ formatBalanceTime(item.alert.last_sent) }}</p>
    </template>
    <template v-if="item" #footer>
      <AntButton @click="emit('edit', item)"><template #icon><SettingOutlined /></template>上游设置</AntButton>
      <AntButton type="primary" :loading="item.checking" :disabled="preparing || refreshing" @click="emit('refresh', item.id)">
        <template #icon><SyncOutlined /></template>{{ item.checking ? '查询中' : item.queued ? '已排队' : '查询余额' }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.balance-detail-summary { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 12px; align-items: center; margin-bottom: 14px; }
.identity, .summary-balance { display: grid; gap: 4px; min-width: 0; }
.identity > span { font-size: var(--ikun-text-md, 16px); }
.identity a { color: var(--ikun-accent); overflow-wrap: anywhere; }
.summary-balance { text-align: end; }
.summary-balance strong { font-size: 23px; font-weight: 500; white-space: nowrap; font-variant-numeric: tabular-nums; }
.summary-balance .low { color: var(--ikun-notice-text); }
.summary-meta { grid-column: 1 / -1; display: flex; align-items: center; flex-wrap: wrap; gap: 6px 10px; font-size: var(--ikun-text-xs); color: var(--ikun-muted); }
.summary-meta .ant-tag, .reading-source .ant-tag { margin: 0; }
.detail-alert { margin: 12px 0; }
.detail-table { border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); overflow: hidden; }
.detail-table :deep(.ant-table-content > table) { min-width: 548px !important; }
.reading-source { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.reading-source + .reading-source { margin-top: 4px; }
.reading-source a:hover { color: var(--ikun-accent); }
.amount { white-space: nowrap; font-variant-numeric: tabular-nums; }
.meta { color: var(--ikun-muted); font-size: var(--ikun-text-xs); }
.warning { color: var(--ikun-vendor-warning); }
.help { margin: 10px 0 0; }
@media (max-width: 767px) {
  .detail-table { border: 0; }
  .reading-source { justify-content: flex-end; }
}
@media (max-width: 380px) {
  .balance-detail-summary { grid-template-columns: minmax(0, 1fr); }
  .summary-balance { text-align: start; }
}
</style>
