<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { Group } from '@/types'

const props = defineProps<{
  value: number | null
  groups: Group[]
  userRates: Record<number, number>
  currentGroup?: Group
  inline?: boolean
  disabled?: boolean
  loading?: boolean
  id?: string
  placeholder?: string
}>()
const emit = defineEmits<{ change: [id: number] }>()
const { t } = useI18n()

const options = computed(() => props.groups.map(group => ({ value: group.id, label: group.name, group })))
const selected = computed(() => options.value.find(option => option.value === props.value)?.group ?? props.currentGroup)
const selectedLabel = computed(() => selected.value?.name ?? (props.value == null
  ? ''
  : t('keys.smartRoutingUnavailable', { id: props.value })))
// 路由行较窄时仍保留备注展示宽度，横向位置由 Ant 自动避让。
const dropdownStyle = computed(() => {
  const minimumWidth = 'min(360px, calc(100vw - 32px))'
  return {
    minWidth: minimumWidth,
    maxWidth: 'calc(100vw - 32px)',
    width: props.inline ? minimumWidth : undefined,
  }
})

function filterGroup(query: string, option?: { label?: unknown; group?: Group }) {
  const text = `${option?.label ?? ''} ${option?.group?.description ?? ''}`.toLocaleLowerCase()
  return text.includes(query.trim().toLocaleLowerCase())
}
</script>

<template>
  <AntSelect
    :id="id"
    class="keys-group-select"
    :class="{ 'keys-group-select-inline': inline }"
    :value="value ?? []"
    :options="options"
    :disabled="disabled"
    :loading="loading"
    :bordered="!inline"
    :aria-label="t(inline ? 'keys.clickToChangeGroup' : 'keys.groupLabel')"
    :placeholder="placeholder ?? t(inline ? 'keys.noGroup' : 'keys.selectGroup')"
    :not-found-content="t(groups.length ? 'keys.noGroupFound' : 'common.noGroupsAvailable')"
    :filter-option="filterGroup"
    :virtual="false"
    :dropdown-match-select-width="!inline"
    :dropdown-align="{ overflow: { adjustX: 1, adjustY: 1 } }"
    :dropdown-style="dropdownStyle"
    popup-class-name="keys-group-select-popup"
    show-search
    @change="emit('change', $event as number)"
  >
    <template #optionLabel>
      <span class="keys-group-selected" :title="selectedLabel">
        <PlatformBrandIcon v-if="selected" :platform="selected.platform" aria-hidden="true" />
        <span class="keys-group-name">{{ selectedLabel }}</span>
        <span v-if="selected" class="keys-group-rate">{{ userRates[selected.id] ?? selected.rate_multiplier }}×</span>
      </span>
    </template>
    <template #option="option">
      <GroupOptionItem
        :name="option.group.name"
        :platform="option.group.platform"
        :subscription-type="option.group.subscription_type"
        :rate-multiplier="option.group.rate_multiplier"
        :previous-rate-multiplier="option.group.previous_rate_multiplier"
        :rate-multiplier-changed-at="option.group.rate_multiplier_changed_at"
        :created-at="option.group.created_at"
        :user-rate-multiplier="userRates[option.group.id]"
        :peak-rate-enabled="option.group.peak_rate_enabled"
        :peak-start="option.group.peak_start"
        :peak-end="option.group.peak_end"
        :peak-rate-multiplier="option.group.peak_rate_multiplier"
        :description="option.group.description"
        :show-checkmark="false"
      />
    </template>
  </AntSelect>
</template>

<style scoped>
.keys-group-select { width: 100%; min-width: 0; }
.keys-group-select-inline { margin-inline-start: -7px; width: calc(100% + 7px); }
.keys-group-select-inline :deep(.ant-select-selector) { padding-inline: 6px 18px !important; }
.keys-group-select-inline :deep(.ant-select-arrow) { inset-inline-end: 4px; }
.keys-group-select-inline :deep(.ant-select-selector):hover { background: var(--ikun-nav-hover) !important; }
.keys-group-selected { display: flex; min-width: 0; align-items: center; gap: 5px; }
.keys-group-selected > svg { flex: none; }
.keys-group-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.keys-group-rate { flex: none; color: var(--ikun-muted); font-size: 11px; font-variant-numeric: tabular-nums; }
</style>

<style>
.keys-group-select-popup .ant-select-item-option-content { white-space: normal; }
.keys-group-select-popup .ant-select-item-option { padding-block: 8px; }
</style>
