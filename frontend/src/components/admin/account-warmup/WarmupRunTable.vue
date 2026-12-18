<script setup lang="ts">
import { ref, watch } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import { formatDateTime } from '@/utils/format'
import { warmupStatus, type WarmupRun } from '@/api/accountWarmup'

defineProps<{ items: WarmupRun[]; loading: boolean }>()
const emit = defineEmits<{ detailChange: [open: boolean] }>()
const detail = ref<WarmupRun | null>(null)
const columns = [
  { key: 'account_name', label: '账号 / 规则', width: 172 }, { key: 'status', label: '结果', width: 108 },
  { key: 'quota', label: '主动额度检查', width: 158 }, { key: 'window', label: '五小时窗口', width: 126 },
  { key: 'attempts', label: '请求 / Token', width: 132 }, { key: 'planned_at', label: '计划时间', width: 121 },
  { key: 'actions', label: '操作', width: 70 },
]
const time = (value?: string) => value ? formatDateTime(value) : '—'
const shortTime = (value?: string) => value ? formatDateTime(value, {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
}) : '—'
const color = (status: string) => status === 'success' ? 'success' : ['failed', 'unknown', 'rate_limited'].includes(status) ? 'warning' : 'default'
function confirmed(row: WarmupRun) { return row.snapshot?.results?.slice().reverse().find(result => result.window_confirmed) }
watch(detail, value => emit('detailChange', !!value))
</script>

<template>
  <DataTable :columns="columns" :data="items" :loading="loading" row-key="id" :expandable-actions="false" fluid>
    <template #cell-account_name="{ row }"><div>{{ row.account_name }}</div><p class="warmup-run-secondary">{{ row.rule_name }}</p></template>
    <template #cell-status="{ row }"><AntTag :color="color(row.status)">{{ warmupStatus[row.status] || row.status }}</AntTag><p v-if="row.reason" class="warmup-run-secondary">{{ row.reason }}</p></template>
    <template #cell-quota="{ row }"><div v-if="row.snapshot?.before">五小时 {{ row.snapshot.before.five_hour }}% · 周 {{ row.snapshot.before.seven_day }}%<p class="warmup-run-secondary" :title="time(row.snapshot.before.checked_at)">{{ shortTime(row.snapshot.before.checked_at) }}</p></div><span v-else class="warmup-run-secondary">尚未查询</span></template>
    <template #cell-window="{ row }"><div v-if="confirmed(row)" :title="time(confirmed(row)?.window_reset)">重置时间<p class="warmup-run-secondary">{{ shortTime(confirmed(row)?.window_reset) }}</p></div><span v-else class="warmup-run-secondary">{{ row.status === 'success' ? '请求成功，窗口待确认' : '未确认' }}</span></template>
    <template #cell-attempts="{ row }"><div>{{ row.attempts }} 次</div><span class="warmup-run-secondary">输入 {{ row.input_tokens }} / 输出 {{ row.output_tokens }}</span></template>
    <template #cell-planned_at="{ row }">
      <time :datetime="row.planned_at" :title="time(row.planned_at)">
        {{ formatDateTime(row.planned_at, { year: 'numeric', month: '2-digit', day: '2-digit' }) }}
        <span class="warmup-run-secondary block">{{ formatDateTime(row.planned_at, { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }) }}</span>
      </time>
    </template>
    <template #cell-actions="{ row }"><AntButton type="link" size="small" @click="detail = row">详情</AntButton></template>
    <template #empty><AntEmpty description="还没有热身执行记录" /></template>
  </DataTable>
  <AccountDrawer :show="!!detail" title="热身执行详情" width="wide" nested @close="detail = null">
    <div v-if="detail" class="warmup-run-detail">
      <div><h3>{{ detail.account_name }}</h3><p class="warmup-run-secondary">{{ detail.rule_name }}</p></div>
      <div><AntTag :color="color(detail.status)">{{ warmupStatus[detail.status] || detail.status }}</AntTag><p v-if="detail.reason">{{ detail.reason }}</p></div>
      <div><span class="warmup-run-secondary">计划时间</span><p>{{ time(detail.planned_at) }}</p></div>
      <div><span class="warmup-run-secondary">主动额度查询时间</span><p>{{ time(detail.snapshot?.before?.checked_at) }}</p></div>
      <div v-for="(result, index) in detail.snapshot?.results" :key="index" class="warmup-result">
        <div>第 {{ index + 1 }} 条 <AntTag :color="color(result.status)">{{ warmupStatus[result.status] || result.status }}</AntTag></div>
        <p class="warmup-run-secondary">{{ result.window_confirmed ? `上游确认窗口，${time(result.window_reset)} 重置` : '窗口未确认' }}</p>
      </div>
      <p class="warmup-run-secondary">本页用量属于管理员运维消耗。</p>
    </div>
    <template #footer><AntButton @click="detail = null">关闭</AntButton></template>
  </AccountDrawer>
</template>

<style scoped>
.warmup-run-secondary { color: var(--ikun-muted); font-size: 13px; line-height: 1.5; margin-top: 5px; }
.warmup-run-detail { display: grid; gap: 20px; }
.warmup-run-detail h3 { font-size: 16px; font-weight: 500; }
.warmup-result { padding-bottom: 16px; border-bottom: 1px solid var(--ikun-line); }
</style>
