<script setup lang="ts">
import { computed } from 'vue'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import { DeleteOutlined, EditOutlined } from '@ant-design/icons-vue'
import DataTable from '@/components/common/DataTable.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import VaultSecretCell from './VaultSecretCell.vue'
import { vaultFields, vaultStates, type VaultRecord, type VaultField } from '@/api/accountVault'
import { getPlatformSpec } from '@/constants/platformCatalog'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { formatTime } from '@/api/workspace'
import type { Column } from '@/components/common/types'

const props = defineProps<{
  items: VaultRecord[]; loading: boolean; selected: Array<string | number>; fields: VaultField[]
  filtered: boolean; failed: boolean; editing: string; read: (id: string, field: string) => Promise<string>
}>()
const emit = defineEmits<{ 'update:selected': [value: Array<string | number>]; edit: [row: VaultRecord]; delete: [row: VaultRecord] }>()
const columns = computed<Column[]>(() => [
  { key: 'title', label: '账号资料' }, { key: 'platform', label: '平台' }, { key: 'status', label: '状态' },
  { key: 'oauth_account', label: '关联账号' }, { key: 'stored', label: '已存资料' },
  ...vaultFields.filter(([key]) => props.fields.includes(key)).map(([key, label]) => ({ key, label })),
  { key: 'updated_at', label: '更新时间', class: 'vault-updated' }, { key: 'actions', label: '操作', align: 'center' }
])
const app = useAppStore()
const { copyToClipboard } = useClipboard()
async function copy(text: string) { if (text && await copyToClipboard(text)) app.showSuccess('已复制') }
const plainFields = ['email', 'login', 'auxiliary_email']
const slots = vaultFields.map(([key]) => ({ key, slot: 'cell-' + key }))
function stored(row: VaultRecord) {
  const fields = row.fields
  return [
    fields.password && '密码', fields.mfa_secret && '2FA',
    (fields.access_token || fields.refresh_token || fields.id_token || fields.client_id || fields.client_secret) && 'OAuth',
    fields.api_key && 'API Key', fields.session_key && 'Session', (row.auxiliary_email || fields.auxiliary_password) && '辅邮',
    (fields.mail_url || fields.auxiliary_url) && '邮箱网址', fields.extra && '附加资料', fields.notes && '备注'
  ].filter(Boolean) as string[]
}
function identity(row: VaultRecord) { return row.title || row.email || row.login || `#${row.id.slice(0, 8)}` }
</script>

<template>
  <DataTable :columns="columns" :data="items" :loading="loading" row-key="id" selectable :selected-keys="selected" :selection-label="identity"
    :expandable-actions="false" @update:selected-keys="emit('update:selected', $event)">
    <template #cell-title="{ row }">
      <div class="vault-text">
        <button type="button" title="复制" @click="copy(identity(row))">{{ identity(row) }}</button>
        <button v-if="row.title && (row.email || row.login)" type="button" class="vault-muted" @click="copy(row.email || row.login)">{{ row.email || row.login }}</button>
        <button v-if="row.tags" type="button" class="vault-muted" @click="copy(row.tags)">{{ row.tags }}</button>
        <button type="button" class="vault-compact-updated vault-muted" title="复制更新时间" @click="copy(row.updated_at)">更新于 {{ formatTime(row.updated_at) }}</button>
      </div>
    </template>
    <template #cell-platform="{ row }">
      <div class="vault-brand"><PlatformBrandIcon :platform="row.platform === 'claude' ? 'anthropic' : row.platform" :size="20" />
        {{ getPlatformSpec(row.platform)?.display_name || (row.platform === 'claude' ? 'Claude' : row.platform) }}</div>
    </template>
    <template #cell-status="{ row }">
      <AntBadge :status="row.status === 'active' ? 'success' : row.status === 'archived' ? 'default' : 'warning'"
        :text="vaultStates.find(state => state.value === row.status)?.label || row.status" />
    </template>
    <template #cell-oauth_account="{ row }">
      <div v-if="row.account_id || row.oauth_account" class="vault-text linked-account">
        <RouterLink :to="{ path: '/admin/accounts', query: { account_id: row.account_id || row.oauth_account.id } }">
          {{ row.account_id && row.account_id !== row.oauth_account?.id ? '#' + row.account_id : row.oauth_account.name || '#' + row.oauth_account.id }}
        </RouterLink>
        <button type="button" title="复制账号 ID" class="vault-muted" @click="copy(String(row.account_id || row.oauth_account.id))">
          {{ row.account_id ? '手动关联' : '#' + row.oauth_account.id + ' · 邮箱匹配' }}
        </button>
      </div>
      <AntButton v-else-if="row.oauth_match === 'ambiguous'" size="small" type="link" title="同一平台存在多个同邮箱账号，点击手动关联" @click="emit('edit', row)">多个匹配</AntButton>
      <span v-else class="vault-muted">—</span>
    </template>
    <template #cell-stored="{ row }">
      <div class="vault-tags"><AntTag v-for="label in stored(row)" :key="label">{{ label }}</AntTag><span v-if="!stored(row).length">—</span></div>
    </template>
    <template v-for="field in slots" :key="field.key" #[field.slot]="{ row }">
      <button v-if="plainFields.includes(field.key)" class="vault-text" type="button" :aria-label="'复制 ' + field.key" @click="copy(row[field.key])">{{ row[field.key] || '—' }}</button>
      <VaultSecretCell v-else :id="row.id" :key="`${row.id}-${row.version}-${field.key}`" :field="field.key" :present="!!row.fields[field.key]" :read="read" />
    </template>
    <template #cell-updated_at="{ row }"><button type="button" class="vault-time" title="复制更新时间" @click="copy(row.updated_at)">{{ formatTime(row.updated_at) }}</button></template>
    <template #cell-actions="{ row }">
      <div class="vault-actions">
        <AntButton type="text" :loading="editing === row.id" @click="emit('edit', row)"><template #icon><EditOutlined /></template>编辑</AntButton>
        <AntButton type="text" danger @click="emit('delete', row)"><template #icon><DeleteOutlined /></template>删除</AntButton>
      </div>
    </template>
    <template #empty>
      <AntEmpty v-if="!loading && !failed" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="filtered ? '没有匹配的资料' : '暂无资料，点击「导入资料」粘贴账号或选择文件'" />
    </template>
  </DataTable>
</template>

<style scoped>
.vault-text .vault-compact-updated { display: none; }
@container (max-width: 870px) {
  .vault-text .vault-compact-updated { display: block; }
  :deep(.vault-updated), :deep(.data-table-mobile-field[data-field="updated_at"]) { display: none; }
}
.vault-brand { display: flex; align-items: center; gap: 7px; }
.linked-account { max-width: 133px; }
.linked-account a { color: var(--ikun-accent); }
.vault-text button { text-align: inherit; }
.vault-text button:hover { color: var(--ikun-accent); }
</style>
