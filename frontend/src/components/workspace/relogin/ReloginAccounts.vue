<script setup lang="ts">
import { computed } from 'vue'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import { DeleteOutlined, HistoryOutlined, KeyOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import DataTable from '@/components/common/DataTable.vue'
import AccountUsageCell from '@/components/account/AccountUsageCell.vue'
import { formatTime } from '@/api/workspace'
import type { LoginRun, ReloginAccount } from '@/api/relogin'
import type { Column } from '@/components/common/types'
const props = defineProps<{ accounts: ReloginAccount[]; runs: LoginRun[]; busy: boolean; loading?: boolean; usageRefreshToken?: number }>()
const emit = defineEmits<{ saved: [account: ReloginAccount]; login: [account: ReloginAccount]; view: [account: ReloginAccount]; remove: [account: ReloginAccount]; refresh: []; history: [email: string] }>()
const columns: Column[] = [
  { key: 'name', label: '渠道账号' }, { key: 'status', label: '当前状态' }, { key: 'plan', label: '套餐 / 调度' },
  { key: 'quota', label: '5h / 7d 额度' }, { key: 'saved', label: '重登资料' },
  { key: 'actions', label: '操作', align: 'center' }
]
const running = computed(() => new Set(props.runs.filter(run => ['running', 'challenge'].includes(run.status)).map(run => run.email)))
</script>

<template>
  <DataTable :columns="columns" :loading="loading" :data="accounts" row-key="id" :expandable-actions="false">
    <template #cell-name="{ row }">
      <div class="vault-text">{{ row.email || row.name }}
        <span class="vault-muted">#{{ row.id }} {{ row.name !== row.email && row.email ? '· ' + row.name : '' }}</span>
        <span class="vault-time">更新于 {{ formatTime(row.updated_at) }}</span>
      </div>
    </template>
    <template #cell-status="{ row }">
      <AntBadge :status="row.status === 'active' ? 'success' : row.status === 'error' ? 'warning' : 'default'"
        :text="row.status === 'active' ? '正常' : row.status === 'error' ? '需要处理' : '已暂停'" />
      <div v-if="row.error_message" class="account-error" :title="row.error_message">{{ row.error_message }}</div>
    </template>
    <template #cell-plan="{ row }">{{ row.plan_type || '未识别' }}<div class="vault-muted">{{ row.schedulable ? '参与调度' : '暂停调度' }}</div></template>
    <template #cell-quota="{ row }">
      <div class="relogin-quota">
        <AccountUsageCell :account="row" :manual-refresh-token="usageRefreshToken" @account-updated="emit('refresh')" />
      </div>
    </template>
    <template #cell-saved="{ row }">
      <AntButton size="small" type="link" :disabled="busy || !row.email" @click="emit('view', row)">{{ row.has_imported ? '查看资料' : '补充资料' }}</AntButton>
    </template>
    <template #cell-actions="{ row }">
      <div class="vault-actions">
        <AntButton v-if="running.has(row.email)" type="link" size="small" @click="emit('history', row.email)">查看进度</AntButton>
        <template v-else>
          <AntButton v-if="row.has_imported" type="text" class="vault-primary" :disabled="busy" title="使用已保存的 GPT 资料重登" @click="emit('saved', row)">
            <template #icon><ReloadOutlined /></template>重登
          </AntButton>
          <AntButton type="text" :disabled="busy || !row.email" title="重新授权" @click="emit('login', row)"><template #icon><KeyOutlined /></template>授权</AntButton>
          <AntButton type="text" :disabled="!row.email" title="查看授权记录" @click="emit('history', row.email)"><template #icon><HistoryOutlined /></template>记录</AntButton>
        </template>
        <AntButton type="text" danger :disabled="busy || running.has(row.email)" @click="emit('remove', row)"><template #icon><DeleteOutlined /></template>删除</AntButton>
      </div>
    </template>
    <template #empty><AntEmpty v-if="!loading" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="没有匹配的 GPT 渠道账号" /></template>
  </DataTable>
</template>

<style scoped>
.relogin-quota { max-width: 298px; text-align: left; }
.relogin-quota :deep(.space-y-1 > *) { margin-block: 0; }
.relogin-quota :deep(.flex:has(> .account-inline-btn)) { gap: 1px 3px; flex-wrap: wrap; }
.relogin-quota :deep(.ant-btn.account-inline-btn) {
  display: inline-flex; align-items: center; gap: 3px; height: 20px; padding: 0 2px;
  color: var(--ikun-accent); font-size: 12px; line-height: 1.2; border: 0;
}
.relogin-quota :deep(.account-inline-btn:disabled) { color: var(--ikun-muted); }
@media (max-width: 767px) { .relogin-quota { max-width: 100%; } }
.account-error { max-width: 102px; color: var(--ikun-vendor-warning); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.ant-btn-link { padding-inline: 0; }
</style>
