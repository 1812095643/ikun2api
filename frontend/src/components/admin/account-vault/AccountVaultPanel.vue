<script setup lang="ts">
import { computed, ref, shallowRef, onBeforeUnmount, watch } from 'vue'
import { useStorage } from '@vueuse/core'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { DeleteOutlined, ImportOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import UsageSettingsMenu from '@/components/usage/UsageSettingsMenu.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import VaultTable from './VaultTable.vue'
import VaultImportDialog from './VaultImportDialog.vue'
import VaultEditDialog from './VaultEditDialog.vue'
import VaultSecurityToggle from './VaultSecurityToggle.vue'
import VaultPlatformSelect from './VaultPlatformSelect.vue'
import { useAccountVault } from '@/composables/useAccountVault'
import { accountVaultAPI, emptyVaultEntry, vaultFields, vaultStates, type VaultEntry, type VaultRecord, type VaultField } from '@/api/accountVault'

const { items, selected, query, platform, platforms, status, page, pageSize, total, loading, busy, error, stepUp, protect, read, save, remove, load } = useAccountVault()
const importing = shallowRef(false)
const draft = ref<VaultEntry | null>(null)
const deleteIDs = ref<string[]>([])
const editing = ref('')
const fields = useStorage<VaultField[]>('admin-vault-columns', [])
const columnOptions = computed(() => vaultFields.map(([key, label]) => ({ key, label, checked: fields.value.includes(key) })))
function toggleColumn(key: string) {
  const field = key as VaultField
  fields.value = fields.value.includes(field) ? fields.value.filter(v => v !== field) : [...fields.value, field]
}
async function edit(row?: VaultRecord) {
  if (editing.value || busy.value) return
  if (!row) {
    draft.value = { ...emptyVaultEntry(), platform: platform.value }
    return
  }
  editing.value = row.id
  try {
    const result = await protect(() => accountVaultAPI.reveal(row.id, 'all'))
    if (!result.secret || result.version !== row.version) { await load(); error.value = '资料已更新，请重新打开编辑。'; return }
    draft.value = { ...emptyVaultEntry(), ...result.secret, platform: row.platform, title: row.title, tags: row.tags,
      status: row.status, account_id: row.account_id, existing_id: row.id, expected_version: result.version }
  } catch { /* 统一显示验证和访问提示。 */ }
  finally { editing.value = '' }
}
async function onSave(value: VaultEntry) { if (await save(value.existing_id || null, value)) draft.value = null }
async function confirmDelete() { if (await remove(deleteIDs.value)) deleteIDs.value = [] }
let timer: ReturnType<typeof setTimeout>
function search() {
  selected.value = []
  clearTimeout(timer)
  if (page.value !== 1) page.value = 1
  else void load()
}
watch(query, () => { selected.value = []; clearTimeout(timer); timer = setTimeout(search, 320) })
watch([platform, status], search)
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div class="vault-toolbar vault-filters">
    <AntInput v-model:value="query" allow-clear :maxlength="320" placeholder="搜索资料" title="完整邮箱、登录名、名称或标签" aria-label="搜索资料" @press-enter="search">
      <template #prefix><SearchOutlined /></template>
    </AntInput>
    <VaultPlatformSelect v-model:value="platform" :platforms="platforms" placeholder="全部平台" aria-label="平台筛选" allow-clear />
    <AntSelect :value="status || undefined" allow-clear placeholder="全部状态" aria-label="状态筛选" :options="vaultStates" @update:value="status = String($event || '')" />
    <VaultSecurityToggle :protect="protect" />
    <AntButton class="vault-refresh" :loading="loading" aria-label="刷新资料" title="刷新资料" @click="search"><template #icon><ReloadOutlined /></template></AntButton>
    <UsageSettingsMenu kind="column" label="列设置" :options="columnOptions" @toggle="toggleColumn" />
    <AntButton class="vault-add" @click="edit()"><template #icon><PlusOutlined /></template>新增</AntButton>
    <AntButton type="primary" @click="importing = true"><template #icon><ImportOutlined /></template>导入资料</AntButton>
  </div>
  <div v-if="selected.length" class="vault-toolbar vault-selection">
    已选 {{ selected.length }} 条
    <AntButton type="link" danger size="small" @click="deleteIDs = selected.map(String)">批量删除</AntButton>
    <AntButton type="text" size="small" class="ml-auto" @click="selected = []">取消选择</AntButton>
  </div>
  <AntAlert v-if="error" type="error" role="alert" show-icon :message="error" />
  <VaultTable v-model:selected="selected" :items="items" :loading="loading" :fields="fields" :read="read" :editing="editing"
    :filtered="!!(query || platform || status)" :failed="!!error" @edit="edit" @delete="deleteIDs = [$event.id]" />
  <UsagePagination :page="page" :total="total" :page-size="pageSize" :loading="loading" @update:page="page = $event"
    @update:page-size="pageSize = Math.min(100, $event); page = 1" />
  <VaultImportDialog v-if="importing" :show="importing" :platform="platform" :platforms="platforms" :protect="protect" @close="importing = false" @saved="search" />
  <VaultEditDialog v-if="draft" :show="true" :entry="draft" :platforms="platforms" :saving="busy" @close="draft = null" @save="onSave" />
  <AccountDrawer v-if="deleteIDs.length" :show="true" title="删除资料" :busy="busy" @close="deleteIDs = []">
    <AntAlert type="warning" show-icon :message="`将永久删除 ${deleteIDs.length} 条资料。渠道账号、GPT 重登资料和授权记录会保留。`" />
    <template #footer>
      <AntButton :disabled="busy" @click="deleteIDs = []">取消</AntButton>
      <AntButton type="primary" danger :loading="busy" @click="confirmDelete"><template #icon><DeleteOutlined /></template>确认删除</AntButton>
    </template>
  </AccountDrawer>
  <Teleport to="body"><TotpStepUpDialog :controller="stepUp" /></Teleport>
</template>

<style scoped>
.vault-filters { display: grid; grid-template-columns: minmax(135px, 1fr) minmax(112px, 15%) 112px repeat(5, auto); }
.vault-filters > * { min-width: 0; }
@container (max-width: 880px) {
  .vault-filters { grid-template-columns: minmax(114px, 1fr) 108px 105px repeat(5, auto); }
  .vault-filters :deep(.usage-settings-trigger .ant-btn > span:not(.anticon)) { display: none; }
  .vault-filters :deep(.ant-btn:not(.ant-btn-icon-only)) { padding-inline: 8px; }
}
@container (max-width: 710px) {
  .vault-filters { display: flex; flex-wrap: wrap; }
  .vault-filters .ant-input-affix-wrapper { flex: 1 1 100%; }
  .vault-filters .ant-select { flex: 1 1 35%; }
  .vault-filters :deep(.vault-security) { margin-inline-end: auto; }
}
@container (max-width: 495px) {
  .vault-filters { display: grid; grid-template-columns: repeat(2, 32px) minmax(0, 1fr) repeat(2, minmax(0, 1fr)); }
  .vault-filters .ant-input-affix-wrapper { grid-area: 1/1/2/4; }
  .vault-filters :deep(.vault-security) { grid-area: 1/4/2/6; justify-self: end; padding: 0; margin: 0; }
  .vault-filters .ant-select { grid-area: 2/1/3/4; }
  .vault-filters .ant-select + .ant-select { grid-area: 2/4/3/6; }
  .vault-filters .vault-refresh { grid-area: 3/1/4/2; }
  .vault-filters :deep(.usage-settings-trigger) { grid-area: 3/2/4/3; }
  .vault-filters .vault-add { grid-area: 3/3/4/4; justify-self: end; }
  .vault-filters .ant-btn-primary { grid-area: 3/4/4/6; }
}
@container (max-width: 345px) {
  .vault-filters { grid-template-columns: repeat(2, 32px) minmax(70px, 1fr) repeat(2, minmax(0, .7fr)); }
  .vault-filters .vault-add { min-width: 64px; }
}
</style>
