<script setup lang="ts">
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import { DownloadOutlined, SafetyCertificateOutlined, SaveOutlined } from '@ant-design/icons-vue'
import DataTable from '@/components/common/DataTable.vue'
import { formatTime } from '@/api/workspace'
import { runLabels, type LoginRun } from '@/api/relogin'
import type { Column } from '@/components/common/types'

defineProps<{ runs: LoginRun[]; busy: boolean; loading?: boolean }>()
const emit = defineEmits<{ verify: [run: LoginRun]; apply: [run: LoginRun]; export: [run: LoginRun] }>()
const columns: Column[] = [
  { key: 'email', label: '账号' }, { key: 'trigger', label: '来源' }, { key: 'status', label: '结果' }, { key: 'started_at', label: '开始时间' },
  { key: 'description', label: '说明' }, { key: 'actions', label: '操作', align: 'center' }
]
const colors: Record<string, 'warning' | 'processing' | 'success' | 'error'> = {
  running: 'processing', challenge: 'warning', applied: 'success', success: 'success', apply_failed: 'error', failed: 'error'
}
</script>

<template>
  <DataTable :columns="columns" :data="runs" row-key="id" :loading="loading" :expandable-actions="false">
    <template #cell-email="{ row }"><div class="vault-text">{{ row.email }}<span class="vault-muted">任务 #{{ row.id }}</span></div></template>
    <template #cell-trigger="{ row }">{{ row.trigger === 'auto' ? '自动重登' : row.trigger === 'refresh_token' ? 'RT 导入' : '手动授权' }}</template>
    <template #cell-status="{ row }"><AntBadge :status="colors[row.status] || 'default'" :text="runLabels[row.status] || row.status" /></template>
    <template #cell-started_at="{ row }"><span class="vault-time">{{ formatTime(row.started_at) }}</span></template>
    <template #cell-description="{ row }"><div class="vault-text vault-muted">{{ row.error_message || (row.plan_type ? `套餐：${row.plan_type}` : '—') }}</div></template>
    <template #cell-actions="{ row }">
      <div class="vault-actions">
        <AntButton v-if="row.status === 'challenge'" class="vault-primary" type="text" :disabled="busy" @click="emit('verify', row)">
          <template #icon><SafetyCertificateOutlined /></template>完成验证
        </AntButton>
        <AntButton v-if="['success', 'apply_failed'].includes(row.status) && !row.applied" class="vault-primary" type="text" :disabled="busy" @click="emit('apply', row)">
          <template #icon><SaveOutlined /></template>写回账号
        </AntButton>
        <AntButton v-if="['success', 'applied', 'paused_free', 'apply_failed'].includes(row.status)" type="text" :disabled="busy" @click="emit('export', row)">
          <template #icon><DownloadOutlined /></template>导出凭据
        </AntButton>
        <span v-else-if="row.status !== 'challenge'" class="vault-muted">—</span>
      </div>
    </template>
    <template #empty><AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="没有匹配的授权记录" /></template>
  </DataTable>
</template>
