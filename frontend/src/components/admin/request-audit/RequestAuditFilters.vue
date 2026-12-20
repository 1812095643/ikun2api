<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FilterOutlined, SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import type { useUserRequestAudit } from './useUserRequestAudit'

const props = defineProps<{ workspace: ReturnType<typeof useUserRequestAudit>; active: boolean }>()
const { t } = useI18n()
const { filters, queryError, modelOptions, modelsLoading, protocolOptions, search, resetFilters } = props.workspace
const advanced = shallowRef(false)
const fields = [
  { key: 'user_id', numeric: true }, { key: 'group_id', numeric: true }, { key: 'group_name' }, { key: 'status' },
  { key: 'response_id' }, { key: 'client_request_id' },
  { key: 'start_time', type: 'datetime-local' }, { key: 'end_time', type: 'datetime-local' },
] as const
const hasAdvanced = computed(() => fields.some(field => !!filters[field.key]))
const hasFilters = computed(() => Object.values(filters).some(Boolean))
let timer: ReturnType<typeof setTimeout> | undefined

function apply(force = false) {
  clearTimeout(timer)
  if (props.active) search(force)
}

function typeSearch(key: 'q' | 'requested_model', value: string) {
  filters[key] = value
  clearTimeout(timer)
  timer = setTimeout(apply, 300)
}

function reset() {
  clearTimeout(timer)
  resetFilters()
}

function filterModel(value: string, option?: { value?: unknown }) {
  return String(option?.value ?? '').toLowerCase().includes(value.toLowerCase())
}

watch(() => props.active, visible => { if (!visible) clearTimeout(timer) })
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div>
    <div class="audit-toolbar">
      <AntInput :value="filters.q" class="audit-search" allow-clear
        :aria-label="t('admin.userRequestAudit.filters.q')" :placeholder="t('admin.userRequestAudit.filters.q')"
        @update:value="typeSearch('q', $event)" @press-enter="apply()">
        <template #prefix><SearchOutlined aria-hidden="true" /></template>
      </AntInput>
      <AntAutoComplete :value="filters.requested_model" class="audit-picker audit-model-input"
        :options="modelOptions" :filter-option="filterModel"
        @select="apply()" @blur="apply()" @update:value="typeSearch('requested_model', String($event ?? ''))" @keyup.enter="apply()">
        <AntInput allow-clear :aria-busy="modelsLoading" :aria-label="t('admin.userRequestAudit.filters.requested_model')" :placeholder="t('admin.userRequestAudit.allModels')" />
      </AntAutoComplete>
      <AntSelect v-model:value="filters.protocol" class="audit-picker" :options="protocolOptions"
        :aria-label="t('admin.userRequestAudit.filters.protocol')" @change="apply()" />
      <AntButton :type="advanced || hasAdvanced ? 'primary' : 'default'" :aria-expanded="advanced" aria-controls="request-advanced" @click="advanced = !advanced">
        <template #icon><FilterOutlined aria-hidden="true" /></template>{{ t('admin.securityAudit.moreFilters') }}
      </AntButton>
      <AntButton v-if="hasFilters" type="text" @click="reset">{{ t('common.reset') }}</AntButton>
    </div>
    <form v-if="advanced" id="request-advanced" class="audit-advanced" @submit.prevent="apply(true)">
      <div class="audit-fields">
        <label v-for="field in fields" :key="field.key" class="audit-field">
          <span>{{ t('admin.userRequestAudit.filters.' + field.key) }}</span>
          <AntInput v-model:value="filters[field.key]" :type="'type' in field ? field.type : 'text'"
            :inputmode="'numeric' in field ? 'numeric' : undefined" :aria-label="t('admin.userRequestAudit.filters.' + field.key)" />
        </label>
      </div>
      <div class="audit-actions mt-3">
        <AntButton type="primary" html-type="submit">{{ t('common.search') }}</AntButton>
      </div>
    </form>
    <AntAlert v-if="queryError" class="audit-alert" type="error" show-icon :message="queryError" />
  </div>
</template>
