<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuDivider, MenuItem } from 'ant-design-vue/es/menu'
import {
  CheckOutlined, ClockCircleOutlined, CloudSyncOutlined, DownOutlined, DownloadOutlined,
  LockOutlined, PlusOutlined, ReloadOutlined, SafetyOutlined, ThunderboltOutlined, UploadOutlined, UserSwitchOutlined,
} from '@ant-design/icons-vue'
import UsageSettingsMenu from '@/components/usage/UsageSettingsMenu.vue'

const props = defineProps<{
  loading: boolean
  columnSettings: { key: string; label: string; checked: boolean }[]
  intervals: readonly number[]
  intervalLabel: (seconds: number) => string
  refreshInterval: number
  autoRefresh: boolean
  countdown: number
}>()
const emit = defineEmits<{
  refresh: []
  create: []
  auto: [seconds: number]
  toggleColumn: [key: string]
  sync: []
  import: []
  export: []
  errorRules: []
  tlsProfiles: []
  operations: []
}>()
const showRefresh = defineModel<boolean>('showRefresh')
const showTools = defineModel<boolean>('showTools')
const { t } = useI18n()
</script>

<template>
  <div class="account-tools">
    <div class="account-refresh">
      <AntButton :loading="props.loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        <span class="refresh-label">{{ t('common.refresh') }}</span>
      </AntButton>
      <AntDropdown v-model:open="showRefresh" :trigger="['click']" placement="bottomRight">
        <AntButton :class="{ 'refresh-active': autoRefresh }" :title="t('admin.accounts.autoRefresh')"
          :aria-label="t('admin.accounts.autoRefresh')" :aria-expanded="showRefresh">
          <span v-if="autoRefresh" class="refresh-seconds">{{ countdown }}s</span><DownOutlined />
        </AntButton>
        <template #overlay>
          <AntMenu :selectable="false" @click="({ key }) => { showRefresh = false; emit('auto', Number(key)) }">
            <MenuItem disabled><ClockCircleOutlined /> {{ t('admin.accounts.autoRefresh') }}</MenuItem>
            <MenuItem v-for="seconds in [0, ...intervals]" :key="seconds">
              <CheckOutlined :style="{ visibility: (autoRefresh ? refreshInterval : 0) === seconds ? 'visible' : 'hidden' }" />
              {{ seconds ? intervalLabel(seconds) : t('common.close') }}
            </MenuItem>
          </AntMenu>
        </template>
      </AntDropdown>
    </div>
    <AntButton :title="t('admin.accounts.operationsTitle')" @click="emit('operations')">
      <template #icon><ThunderboltOutlined /></template>{{ t('admin.accounts.operationsTitle') }}
    </AntButton>
    <UsageSettingsMenu kind="column" :label="t('admin.users.columnSettings')" :options="columnSettings"
      @toggle="emit('toggleColumn', $event)" />
    <AntDropdown v-model:open="showTools" :trigger="['click']" placement="bottomRight">
      <AntButton :title="t('admin.accounts.moreActions')" :aria-expanded="showTools">{{ t('admin.accounts.moreActions') }}<DownOutlined /></AntButton>
      <template #overlay>
        <AntMenu :selectable="false" @click="showTools = false">
          <MenuItem key="sync" @click="emit('sync')"><CloudSyncOutlined /> {{ t('admin.accounts.syncFromCrs') }}</MenuItem>
          <MenuItem key="import" @click="emit('import')"><UploadOutlined /> {{ t('admin.accounts.dataImport') }}</MenuItem>
          <MenuItem key="export" @click="emit('export')">
            <DownloadOutlined /> {{ t('admin.accounts.dataExport') }}
          </MenuItem>
          <MenuDivider />
          <MenuItem key="rules" @click="emit('errorRules')"><SafetyOutlined /> {{ t('admin.errorPassthrough.title') }}</MenuItem>
          <MenuItem key="tls" @click="emit('tlsProfiles')"><LockOutlined /> {{ t('admin.tlsFingerprintProfiles.title') }}</MenuItem>
        </AntMenu>
      </template>
    </AntDropdown>
    <RouterLink v-slot="{ href, navigate }" custom :to="{ name: 'AdminAccountVault', query: { tab: 'accounts' } }">
      <AntButton class="account-relogin" :href="href" @click="navigate">
        <template #icon><UserSwitchOutlined /></template>{{ t('admin.accounts.relogin') }}
      </AntButton>
    </RouterLink>
    <AntButton type="primary" @click="emit('create')">
      <template #icon><PlusOutlined /></template>{{ t('admin.accounts.createAccount') }}
    </AntButton>
  </div>
</template>

<style scoped>
.account-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-inline-start: auto; }
.account-refresh { display: inline-flex; }
.account-refresh > .ant-btn:first-child { border-start-end-radius: 0; border-end-end-radius: 0; }
.account-refresh > .ant-btn:last-child {
  padding-inline: 8px;
  margin-inline-start: -1px;
  border-start-start-radius: 0;
  border-end-start-radius: 0;
  font-size: 12px;
}
.account-refresh .ant-btn:is(:hover, :focus-visible) { z-index: 1; }
.refresh-active.ant-btn { color: var(--ikun-accent); }
.refresh-seconds { display: inline-block; min-width: 23px; font-variant-numeric: tabular-nums; }
@container (max-width: 1040px) {
  .account-tools :deep(.ant-btn) { padding-inline: 9px; }
  .account-refresh .refresh-label { display: none; }
}
@container (min-width: 556px) and (max-width: 840px) {
  .account-tools :deep(.ant-btn) { padding-inline: 6px; }
}
@container (max-width: 555px) {
  .account-tools { width: 100%; justify-content: space-between; }
  .account-tools :deep(.ant-btn) { padding-inline: 7px; font-size: 13px; }
}
@container (max-width: 480px) {
  .account-tools { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .account-refresh > .ant-btn:first-child { flex: 1; }
  .account-tools :deep(.usage-settings-trigger .ant-btn) { width: 100%; }
}
@container (max-width: 390px) {
  .account-tools { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .account-tools :deep(.ant-btn) { padding-inline: 5px; font-size: 12px; }
}
</style>
