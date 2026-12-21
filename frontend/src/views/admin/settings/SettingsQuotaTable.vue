<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntInput from 'ant-design-vue/es/input'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import type { DefaultPlatformQuotasMap } from '@/api/admin/settings'
import { listPlatformIds } from '@/constants/platformCatalog'

const props = defineProps<{ modelValue: DefaultPlatformQuotasMap }>()
const emit = defineEmits<{ 'update:modelValue': [value: DefaultPlatformQuotasMap] }>()
const { t } = useI18n()
const WINDOWS = ['daily', 'weekly', 'monthly'] as const
type Window = typeof WINDOWS[number]
const rows = computed(() => listPlatformIds().filter(platform => props.modelValue[platform]).map(platform => ({ platform })))
const columns = computed<ColumnsType<{ platform: string }>>(() => [
  { key: 'platform', dataIndex: 'platform', title: t('admin.settings.platformQuota.platform') },
  ...WINDOWS.map(key => ({ key, title: t('admin.settings.platformQuota.' + key) })),
])

function update(platform: string, window: Window, value: string) {
  emit('update:modelValue', {
    ...props.modelValue,
    [platform]: { ...props.modelValue[platform], [window]: value === '' ? null : Number(value) },
  })
}
</script>

<template>
  <AntTable :columns="columns" :data-source="rows" row-key="platform" size="small" :pagination="false"
    :scroll="{ x: 'max-content' }" class="settings-quota-table">
    <template #bodyCell="{ column, record }">
      <span v-if="column.key === 'platform'">{{ record.platform }}</span>
      <AntInput v-else :value="modelValue[record.platform]?.[column.key as Window] ?? ''"
        type="number" step="0.01" min="0" :aria-label="record.platform + ' · ' + column.title"
        :placeholder="t('admin.settings.platformQuota.placeholder')"
        @update:value="update(record.platform, column.key as Window, $event)" />
    </template>
  </AntTable>
</template>
