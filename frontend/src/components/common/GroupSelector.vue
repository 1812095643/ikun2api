<template>
  <div class="group-selector">
    <div class="groups-label">
      <span v-if="!$attrs['aria-labelledby']" class="input-label">{{ t('admin.users.groups') }}</span>
      <span>{{ t('common.selectedCount', { count: modelValue.length }) }}</span>
      <AntInput v-if="isSearchable" v-model:value="searchText" size="small" allow-clear
        :placeholder="t('common.searchPlaceholder')" :aria-label="t('common.searchPlaceholder')">
        <template #prefix><SearchOutlined /></template>
      </AntInput>
    </div>
    <div class="group-picker">
      <AntCheckbox v-for="group in filteredGroups" :key="group.id" :value="group.id" :checked="modelValue.includes(group.id)"
        :title="group.rate_multiplier == null ? group.name : t('admin.groups.rateAndAccounts', { rate: group.rate_multiplier, count: group.account_count || 0 })"
        @update:checked="handleChange(group.id, $event)">
        <GroupBadge :name="group.name" :truncate="false" :icon-size="20" :platform="group.platform" :subscription-type="group.subscription_type || undefined"
          :rate-multiplier="group.rate_multiplier ?? undefined" class="min-w-0" />
        <span class="group-count">{{ group.account_count || 0 }}</span>
      </AntCheckbox>
      <div v-if="!filteredGroups.length" class="group-empty">{{ t('common.noGroupsAvailable') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupBadge from './GroupBadge.vue'
import AntInput from 'ant-design-vue/es/input'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { SearchOutlined } from '@ant-design/icons-vue'
import type { Group, GroupPlatform } from '@/types'
import { useAuthStore } from '@/stores'

const { t } = useI18n()
const authStore = useAuthStore()

interface Props {
  modelValue: number[]
  groups: (Group & { account_count?: number })[]
  platform?: GroupPlatform // Optional platform filter
  mixedScheduling?: boolean // For antigravity accounts: allow anthropic/gemini groups
  searchable?: boolean | 'auto'
}

const props = withDefaults(defineProps<Props>(), {
  searchable: 'auto'
})
const emit = defineEmits<{
  'update:modelValue': [value: number[]]
}>()

const searchText = ref('')

const isSearchable = computed(() => {
  if (props.searchable === 'auto') return availableGroups.value.length > 5
  return props.searchable
})

// Filter groups by platform if specified
const availableGroups = computed(() => {
  let result = authStore.isSimpleMode
    ? props.groups.filter((g) => g.platform !== 'composite')
    : props.groups
  if (props.platform) {
    // antigravity 账户启用混合调度后，可选择 anthropic/gemini 分组
    if (props.platform === 'antigravity' && props.mixedScheduling) {
      result = result.filter(
        (g) => g.platform === 'antigravity' || g.platform === 'anthropic' || g.platform === 'gemini' || g.platform === 'composite'
      )
    } else {
      // 默认：只能选择同 platform 的分组；composite 分组可接收任意具体平台账号
      result = result.filter((g) => g.platform === props.platform || g.platform === 'composite')
    }
  }
  return result
})
const filteredGroups = computed(() => {
  let result = availableGroups.value
  if (isSearchable.value && searchText.value) {
    const q = searchText.value.toLowerCase()
    result = result.filter(
      (g) => g.name.toLowerCase().includes(q) || g.description?.toLowerCase().includes(q)
    )
  }
  return result
})

watch(
  () => [authStore.isSimpleMode, props.groups, props.modelValue] as const,
  () => {
    if (!authStore.isSimpleMode || props.groups.length === 0) return
    const visibleIDs = new Set(props.groups.filter((group) => group.platform !== 'composite').map((group) => group.id))
    const cleaned = props.modelValue.filter((id) => visibleIDs.has(id))
    if (cleaned.length !== props.modelValue.length) emit('update:modelValue', cleaned)
  },
  { immediate: true, deep: true }
)

watch(() => props.platform, () => { searchText.value = '' })

const handleChange = (groupId: number, checked: boolean) => {
  const newValue = checked
    ? [...props.modelValue, groupId]
    : props.modelValue.filter((id) => id !== groupId)
  emit('update:modelValue', newValue)
}
</script>

<style scoped>
.group-selector { container-type: inline-size; }
.groups-label, .group-picker :deep(.ant-checkbox + span) { display: flex; gap: 8px; align-items: center; min-width: 0; flex: 1; }
.groups-label { margin-bottom: 6px; font-size: 12px; color: var(--ikun-muted); flex-wrap: wrap; }
.groups-label .input-label { margin: 0; }
.groups-label .ant-input-affix-wrapper { margin-inline-start: auto; max-width: 210px; flex: 1; min-width: 114px; }
.group-picker { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 2px 8px; max-height: 160px; overflow-y: auto; border: 1px solid var(--ikun-line); border-radius: 6px; padding: 4px; }
.group-picker .ant-checkbox-wrapper { margin: 0; padding: 5px 6px; border-radius: 4px; min-width: 0; align-items: center; }
.group-picker .ant-checkbox-wrapper:hover { background: var(--ikun-nav-hover); }
.group-count { flex: none; font-size: 12px; color: var(--ikun-muted); margin-left: auto; }
.group-empty { grid-column: 1 / -1; text-align: center; font-size: 13px; color: var(--ikun-muted); padding: 5px; }
@container (max-width: 520px) {
  .group-picker { grid-template-columns: minmax(0, 1fr); }
}
</style>
