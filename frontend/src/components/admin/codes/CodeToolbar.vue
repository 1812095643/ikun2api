<script setup lang="ts">
import { EditOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { useI18n } from 'vue-i18n'

defineProps<{
  search: string
  placeholder: string
  loading: boolean
  selectedCount: number
  batchDisabled?: boolean
  batchLimit?: number
}>()
const emit = defineEmits<{ search: [value: string]; submitSearch: []; refresh: []; clearSelection: []; editSelection: [] }>()
const { t } = useI18n()
</script>

<template>
  <header class="code-toolbar" :class="{ 'is-selecting': selectedCount > 0 }">
    <div v-if="selectedCount" class="code-toolbar-selection">
      <div class="code-toolbar-scope">
        <strong role="status">{{ t('admin.codes.selectedCount', { count: selectedCount }) }}</strong>
        <AntButton type="link" size="small" class="code-clear-selection" @click="emit('clearSelection')">
          {{ t('admin.redeem.clearSelection') }}
        </AntButton>
        <span v-if="batchLimit && selectedCount > batchLimit" class="code-caption">{{ t('admin.codes.promoBatchLimit', { count: batchLimit }) }}</span>
      </div>
      <AntButton type="primary" data-test="batch-update-open"
        :disabled="loading || batchDisabled || (batchLimit !== undefined && selectedCount > batchLimit)" @click="emit('editSelection')">
        <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('admin.redeem.batchUpdate') }}
      </AntButton>
    </div>
    <div class="code-toolbar-filters" role="search" :aria-label="placeholder">
      <AntInput class="code-search" :value="search" :placeholder="placeholder" :aria-label="placeholder" allow-clear
        @update:value="emit('search', $event)" @press-enter="emit('submitSearch')">
        <template #prefix><SearchOutlined aria-hidden="true" /></template>
      </AntInput>
      <slot name="filters" />
    </div>
    <div v-if="!selectedCount" class="code-toolbar-actions">
      <AntButton :loading="loading" @click="emit('refresh')">
        <template #icon><ReloadOutlined aria-hidden="true" /></template>{{ t('common.refresh') }}
      </AntButton>
      <slot name="actions" />
    </div>
  </header>
</template>
