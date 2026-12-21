<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { AppstoreOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, TableOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntPopover from 'ant-design-vue/es/popover'
import AntSelect from 'ant-design-vue/es/select'
import type { CustomEndpoint } from '@/types'
import type { Column } from '@/components/common/types'
import EndpointPopover from './EndpointPopover.vue'

const props = defineProps<{
  groupId: string | number
  status: string
  groupOptions: { value: string | number; label: string }[]
  statusOptions: { value: string; label: string }[]
  apiBaseUrl: string
  customEndpoints: CustomEndpoint[]
  columns: Column[]
  hiddenColumns: ReadonlySet<string>
  loading: boolean
}>()

const search = defineModel<string>('search', { required: true })
const emit = defineEmits<{
  search: []
  changeGroup: [value: string | number]
  changeStatus: [value: string]
  viewGroups: []
  refresh: []
  toggleColumn: [key: string]
  create: []
}>()

const { t } = useI18n()
const columnsOpen = shallowRef(false)
const multipleEndpoints = computed(() => Number(!!props.apiBaseUrl) + props.customEndpoints.length > 1)
watchDebounced(search, () => emit('search'), { debounce: 300 })
</script>

<template>
  <div class="keys-toolbar" data-tour="keys-connect-help">
    <div class="keys-toolbar-row">
      <div class="keys-toolbar-primary" :class="{ 'has-multiple-endpoints': multipleEndpoints }">
        <div class="keys-filters">
          <AntInput
            v-model:value="search" :placeholder="t('keys.searchPlaceholder')"
            :aria-label="t('keys.searchPlaceholder')" allow-clear
          >
            <template #prefix><SearchOutlined aria-hidden="true" /></template>
          </AntInput>
          <AntSelect
            :value="groupId" :options="groupOptions" :aria-label="t('keys.group')"
            option-filter-prop="label" show-search @update:value="emit('changeGroup', $event as string | number)"
          />
          <AntSelect
            :value="status" :options="statusOptions" :aria-label="t('common.status')"
            @update:value="emit('changeStatus', $event as string)"
          />
        </div>
        <EndpointPopover
          v-if="apiBaseUrl || customEndpoints.length" class="keys-endpoint"
          :api-base-url="apiBaseUrl" :custom-endpoints="customEndpoints" :compact="multipleEndpoints"
        />
      </div>

      <div class="keys-toolbar-actions">
        <AntButton aria-haspopup="dialog" data-tour="keys-group-catalog" @click="emit('viewGroups')">
          <template #icon><AppstoreOutlined aria-hidden="true" /></template>
          {{ t('keys.groupCatalog.action') }}
        </AntButton>
        <AntButton :loading="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="emit('refresh')">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>
          {{ t('common.refresh') }}
        </AntButton>
        <AntPopover v-model:open="columnsOpen" placement="bottomRight" trigger="click" overlay-class-name="keys-overlay">
          <template #content>
            <fieldset class="keys-column-options" @keydown.esc.stop="columnsOpen = false">
              <legend class="sr-only">{{ t('keys.columnSettings') }}</legend>
              <AntCheckbox
                v-for="column in columns" :key="column.key" :checked="!hiddenColumns.has(column.key)"
                @update:checked="emit('toggleColumn', column.key)"
              >{{ column.label }}</AntCheckbox>
            </fieldset>
          </template>
          <AntButton :title="t('keys.columnSettings')" :aria-label="t('keys.columnSettings')" :aria-expanded="columnsOpen">
            <template #icon><TableOutlined aria-hidden="true" /></template>
            <span class="keys-columns-label">{{ t('keys.columnSettings') }}</span>
          </AntButton>
        </AntPopover>
        <slot name="assistant" />
        <AntButton type="primary" data-tour="keys-create-btn" @click="emit('create')">
          <template #icon><PlusOutlined aria-hidden="true" /></template>
          {{ t('keys.createKey') }}
        </AntButton>
      </div>
    </div>
  </div>
</template>

<style scoped>
.keys-toolbar { position: relative; z-index: 5; padding: 14px; }
.keys-toolbar-row,
.keys-toolbar-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.keys-toolbar-row { justify-content: space-between; gap: 8px 12px; }
.keys-toolbar-primary {
  display: flex;
  flex: 1 1 600px;
  min-width: 0;
  align-items: center;
  gap: 8px;
  container: key-toolbar / inline-size;
}
.keys-filters {
  display: grid;
  flex: 1 1 560px;
  grid-template-columns: minmax(135px, 1.55fr) minmax(116px, 1fr) minmax(104px, 0.85fr);
  gap: 8px;
  min-width: 372px;
  max-width: 560px;
}
.keys-filters > * { width: 100%; min-width: 0; }
.keys-toolbar-primary.has-multiple-endpoints { flex-wrap: wrap; }
.keys-toolbar-primary.has-multiple-endpoints .keys-endpoint { flex: 0 0 100%; max-width: 100%; }
.keys-filters :deep(.ant-input-prefix) { margin-inline-end: 7px; color: var(--ikun-muted); }
.keys-toolbar-actions { flex: none; max-width: 100%; }
.keys-toolbar-actions .ant-btn { white-space: nowrap; }
.keys-column-options { display: grid; min-width: 136px; max-height: min(420px, 70vh); gap: 8px; overflow-y: auto; padding: 2px; }
.keys-column-options :deep(.ant-checkbox-wrapper) { margin-inline-start: 0; }
.keys-endpoint { flex: 0 1 420px; width: 100%; min-width: 0; max-width: min(100%, 420px); }

@container keys-page (max-width: 850px) {
  .keys-columns-label { display: none; }
  .keys-toolbar-actions :deep(.ant-btn:has(.keys-columns-label)) { width: 32px; padding-inline: 0; }
}
@container keys-page (max-width: 720px) {
  .keys-toolbar-primary { flex-basis: 100%; flex-wrap: wrap; }
  .keys-filters { flex-basis: 100%; min-width: 0; max-width: none; }
  .keys-endpoint { flex: 1 1 100%; max-width: 100%; }
  .keys-toolbar-actions { margin-inline-start: auto; }
}
@container keys-page (max-width: 480px) {
  .keys-toolbar { padding: 12px; }
  .keys-filters { min-width: 0; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .keys-filters > :first-child { grid-column: 1 / -1; }
  .keys-toolbar-actions { width: 100%; gap: 6px; }
  .keys-toolbar-actions .ant-btn { min-height: 40px; }
  .keys-toolbar-actions .ant-btn:first-child { padding-inline: 8px; }
  .keys-toolbar-actions .ant-btn:last-child { margin-inline-start: auto; padding-inline: 8px; }
}
</style>
