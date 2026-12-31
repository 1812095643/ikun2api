<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { FolderOpenOutlined, SearchOutlined, UndoOutlined } from '@ant-design/icons-vue'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { platformLabel } from '@/utils/platformColors'
import type { AdminGroup } from '@/types'

const props = defineProps<{
  searchQuery: string
  filters: Record<string, string>
  groups: AdminGroup[]
  canReset: boolean
}>()
const emit = defineEmits<{
  'update:searchQuery': [value: string]
  'update:filters': [values: Record<string, string>]
  change: []
  reset: []
}>()
const { t } = useI18n()
const selectedGroup = computed(() => props.groups.find(group => String(group.id) === props.filters.group))
const fields = computed(() => [
  { key: 'platform', label: t('admin.accounts.allPlatforms'), searchable: true, options: CONCRETE_PLATFORM_OPTIONS },
  { key: 'type', label: t('admin.accounts.allTypes'), options: [
    { value: 'oauth', label: t('admin.accounts.oauthType') },
    { value: 'setup-token', label: t('admin.accounts.setupToken') },
    { value: 'apikey', label: t('admin.accounts.apiKey') },
    { value: 'bedrock', label: 'AWS Bedrock' },
    { value: 'web', label: 'Web' },
  ] },
  { key: 'status', label: t('admin.accounts.allStatus'), options: [
    { value: 'active', label: t('admin.accounts.status.active') },
    { value: 'inactive', label: t('admin.accounts.status.inactive') },
    { value: 'error', label: t('admin.accounts.status.error') },
    { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') },
    { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') },
    { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') },
  ] },
  { key: 'privacy_mode', label: t('admin.accounts.allPrivacyModes'), options: [
    { value: '__unset__', label: t('admin.accounts.privacyUnset') },
    { value: 'training_off', label: t('admin.accounts.privacyOff') },
    { value: 'training_set_cf_blocked', label: t('admin.accounts.privacyBlocked') },
    { value: 'training_set_failed', label: t('admin.accounts.privacyFailed') },
  ] },
  { key: 'group', label: t('admin.accounts.allGroups'), searchable: true, options: [
    { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
    ...props.groups.map(group => ({ value: String(group.id), label: group.name, platform: group.platform })),
  ] },
])

function updateFilter(key: string, value: unknown) {
  emit('update:filters', { [key]: typeof value === 'string' ? value : '' })
  emit('change')
}
</script>

<template>
  <div class="account-filters" role="search">
    <AntInput :value="searchQuery" allow-clear :placeholder="t('admin.accounts.searchAccounts')"
      :aria-label="t('admin.accounts.searchAccounts')" @update:value="emit('update:searchQuery', $event)">
      <template #prefix><SearchOutlined /></template>
    </AntInput>
    <AntSelect v-for="field in fields" :key="field.key" :aria-label="field.label" :placeholder="field.label"
      :value="filters[field.key] || undefined" :options="field.options" allow-clear :show-search="field.searchable"
      option-filter-prop="label" :dropdown-match-select-width="false" @change="updateFilter(field.key, $event)">
      <template v-if="field.key === 'platform' || field.key === 'group'" #optionLabel>
        <span v-if="field.key === 'platform'" class="filter-brand">
          <PlatformBrandIcon :platform="filters.platform" :size="16" /><span>{{ platformLabel(filters.platform) }}</span>
        </span>
        <span v-else-if="selectedGroup" class="filter-brand" :title="selectedGroup.name">
          <PlatformBrandIcon :platform="selectedGroup.platform" :size="16" /><span>{{ selectedGroup.name }}</span>
        </span>
        <span v-else-if="filters.group === 'ungrouped'" class="filter-brand">
          <FolderOpenOutlined /><span>{{ t('admin.accounts.ungroupedGroup') }}</span>
        </span>
      </template>
      <template v-if="field.key === 'platform' || field.key === 'group'" #option="{ value, label, platform }">
        <span class="filter-brand">
          <FolderOpenOutlined v-if="value === 'ungrouped'" />
          <PlatformBrandIcon v-else :platform="field.key === 'platform' ? value : platform" :size="16" />
          <span>{{ label }}</span>
        </span>
      </template>
    </AntSelect>
    <AntButton :disabled="!canReset" @click="emit('reset')">
      <template #icon><UndoOutlined /></template>{{ t('common.reset') }}
    </AntButton>
  </div>
</template>

<style scoped>
.filter-brand { display: inline-flex; align-items: center; gap: 8px; max-width: 100%; vertical-align: middle; }
.filter-brand > :last-child { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.filter-brand > .anticon { flex: 0 0 16px; color: var(--ikun-muted); }
.account-filters {
  display: grid;
  grid-template-columns: 1.65fr 1fr .96fr 1fr 1.14fr 1.25fr auto;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-block-end: 1px solid var(--ikun-line);
}
.account-filters > * { min-width: 0; }
.account-filters :deep(.ant-input-prefix) { margin-inline-end: 8px; color: var(--ikun-muted); }
.account-filters :deep(.ant-select-selection-placeholder) { color: var(--ikun-muted); }
@container (max-width: 890px) {
  .account-filters { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .account-filters .ant-input-affix-wrapper { grid-column: span 2; }
}
@container (max-width: 540px) {
  .account-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); padding: 10px; }
}
</style>
