<script setup lang="ts">
import { onClickOutside } from '@vueuse/core'
import { shallowRef, useId, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CustomEndpoint } from '@/types'
import SearchInput from '@/components/common/SearchInput.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import Icon from '@/components/icons/Icon.vue'
import EndpointPopover from './EndpointPopover.vue'

defineProps<{
  groupId: string | number
  status: string
  groupOptions: SelectOption[]
  statusOptions: SelectOption[]
  apiBaseUrl: string
  customEndpoints: CustomEndpoint[]
  columns: Column[]
  hiddenColumns: ReadonlySet<string>
  loading: boolean
}>()

const search = defineModel<string>('search', { required: true })
const emit = defineEmits<{
  search: []
  changeGroup: [value: SelectOption['value']]
  changeStatus: [value: SelectOption['value']]
  viewGroups: []
  refresh: []
  toggleColumn: [key: string]
  create: []
}>()

const { t } = useI18n()
const columnsOpen = shallowRef(false)
const columnsId = useId()
const columnsMenu = useTemplateRef<HTMLDivElement>('columnsMenu')
const columnsTrigger = useTemplateRef<HTMLButtonElement>('columnsTrigger')
onClickOutside(columnsMenu, () => { columnsOpen.value = false })

function closeColumns(event: KeyboardEvent) {
  if (!columnsOpen.value) return
  event.stopPropagation()
  columnsOpen.value = false
  columnsTrigger.value?.focus()
}
</script>

<template>
  <div class="key-toolbar" data-tour="keys-connect-help">
    <div class="key-toolbar-row">
      <div class="key-toolbar-filters">
        <SearchInput
          v-model="search"
          :placeholder="t('keys.searchPlaceholder')"
          @search="emit('search')"
        />
        <Select
          :model-value="groupId"
          :aria-label="t('keys.group')"
          :options="groupOptions"
          @update:model-value="emit('changeGroup', $event)"
        />
        <Select
          :model-value="status"
          :aria-label="t('common.status')"
          :options="statusOptions"
          @update:model-value="emit('changeStatus', $event)"
        />
      </div>

      <EndpointPopover
        v-if="apiBaseUrl || customEndpoints.length"
        class="key-toolbar-endpoint"
        :api-base-url="apiBaseUrl"
        :custom-endpoints="customEndpoints"
      />

      <div class="key-toolbar-actions">
        <button
          type="button" class="btn btn-secondary" aria-haspopup="dialog"
          data-tour="keys-group-catalog" @click="emit('viewGroups')"
        >
          {{ t('keys.groupCatalog.action') }}
        </button>
        <button
          type="button" class="btn btn-secondary key-toolbar-refresh"
          :disabled="loading" :title="t('common.refresh')" :aria-label="t('common.refresh')"
          @click="emit('refresh')"
        >
          <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" />
        </button>
        <div ref="columnsMenu" class="relative" @keydown.esc="closeColumns">
          <button
            ref="columnsTrigger" type="button" class="btn btn-secondary" :title="t('keys.columnSettings')"
            :aria-expanded="columnsOpen" :aria-controls="columnsOpen ? columnsId : undefined"
            @click="columnsOpen = !columnsOpen"
          >
            <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" d="M9 4.5v15m6-15v15m-10.875 0h15.75c.621 0 1.125.504 1.125 1.125v12.75c0 .621-.504 1.125-1.125 1.125H4.125C3.504 19.5 3 18.996 3 18.375V5.625c0-.621.504-1.125 1.125-1.125z" />
            </svg>
            {{ t('keys.columnSettings') }}
          </button>
          <div
            v-if="columnsOpen" :id="columnsId"
            class="absolute right-0 top-full z-50 mt-1 max-h-80 w-48 overflow-y-auto rounded-lg border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
          >
            <button
              v-for="col in columns" :key="col.key" type="button" :aria-pressed="!hiddenColumns.has(col.key)"
              class="flex w-full items-center justify-between px-4 py-2 text-left text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
              @click="emit('toggleColumn', col.key)"
            >
              {{ col.label }}
              <Icon v-if="!hiddenColumns.has(col.key)" name="check" size="sm" class="text-primary-500" />
            </button>
          </div>
        </div>
        <button type="button" class="btn btn-primary" data-tour="keys-create-btn" @click="emit('create')">
          <Icon name="plus" size="md" />
          {{ t('keys.createKey') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.key-toolbar {
  position: relative;
  z-index: 10;
  container: key-toolbar / inline-size;
}

.key-toolbar-row,
.key-toolbar-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.key-toolbar-filters {
  display: grid;
  flex: 1 1 18.5rem;
  min-width: 0;
  max-width: 30rem;
  grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr) minmax(0, 1fr);
  gap: 0.5rem;
}

.key-toolbar-filters > * {
  min-width: 0;
}

.key-toolbar-endpoint {
  flex: 0.85 1 6.5rem;
  min-width: 0;
  max-width: 24rem;
}

.key-toolbar-actions {
  justify-content: flex-end;
  margin-inline-start: auto;
}

.key-toolbar-actions .btn {
  min-height: 2.625rem;
  padding-inline: 0.75rem;
  white-space: nowrap;
}

.key-toolbar-actions .key-toolbar-refresh {
  padding-inline: 0.7rem;
}

@container key-toolbar (width > 47rem) {
  .key-toolbar-row,
  .key-toolbar-actions {
    flex-wrap: nowrap;
  }

  .key-toolbar-actions {
    flex: none;
  }
}

@container key-toolbar (47rem < width <= 63rem) {
  .key-toolbar-endpoint {
    flex: none;
  }

  .key-toolbar-filters {
    grid-template-columns: minmax(0, 1.1fr) repeat(2, minmax(0, 1fr));
  }

  .key-toolbar-filters :deep(.select-trigger) {
    min-height: 2.625rem;
    gap: 0.25rem;
    padding-inline: 0.5rem;
    font-size: 0.8125rem;
  }

  .key-toolbar-filters :deep(.select-icon svg) {
    width: 0.875rem;
    height: 0.875rem;
  }

  .key-toolbar-filters :deep(.input) {
    min-height: 2.625rem;
    padding-inline: 2.125rem 0.5rem;
    font-size: 0.8125rem;
  }

  .key-toolbar-actions {
    gap: 0.375rem;
  }

  .key-toolbar-actions .btn {
    gap: 0.375rem;
    padding-inline: 0.5rem;
  }
}

@container key-toolbar (max-width: 47rem) {
  .key-toolbar-filters {
    flex-basis: 100%;
    max-width: none;
  }

  .key-toolbar-endpoint {
    flex-basis: 14rem;
  }
}

@container key-toolbar (max-width: 35rem) {
  .key-toolbar-endpoint {
    flex-basis: 100%;
    max-width: none;
  }
}

@container key-toolbar (max-width: 27rem) {
  .key-toolbar-filters {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .key-toolbar-filters > :first-child {
    grid-column: 1 / -1;
  }

  .key-toolbar-actions {
    justify-content: flex-start;
    margin-inline-start: 0;
    gap: 0.375rem;
  }

  .key-toolbar-actions .btn {
    gap: 0.375rem;
    padding-inline: 0.5rem;
  }
}
</style>
