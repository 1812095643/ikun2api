<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntRadio from 'ant-design-vue/es/radio'
import type { PromptDeletePreview, PromptEventFilters } from '../types'
import {
  DELETE_RANGE_PRESETS,
  cloneData,
  emptyEventFilters,
  hasExplicitDeleteRange,
  resolveDeleteRangeFilters,
  type DeleteRangePreset,
} from '../viewModel'

const props = defineProps<{
  show: boolean
  initialFilters: PromptEventFilters
  preview: PromptDeletePreview | null
  previewing: boolean
  deleting: boolean
}>()
const emit = defineEmits<{
  (event: 'close'): void
  (event: 'preview', value: PromptEventFilters): void
  (event: 'confirm', value: PromptEventFilters): void
  (event: 'criteria-change'): void
}>()
const { t, locale } = useI18n()
const AntRadioGroup = AntRadio.Group
const AntRadioButton = AntRadio.Button

function options(kind: 'decisions' | 'riskLevels') {
  const values = kind === 'decisions' ? ['pass', 'flag', 'critical'] : ['low', 'medium', 'high', 'critical']
  return [{ value: '', label: t('common.all') }, ...values.map(value => ({ value, label: t('admin.promptAudit.' + kind + '.' + value) }))]
}

const preset = ref<DeleteRangePreset>('7d')
const local = reactive<PromptEventFilters>(emptyEventFilters())

watch(
  () => props.show,
  (visible) => {
    if (!visible) return
    const initial = cloneData(props.initialFilters)
    // 未指定时间时沿用七天前的范围，避免误定为全部。
    preset.value = hasExplicitDeleteRange(initial) ? 'custom' : '7d'
    Object.assign(local, initial)
  },
  { immediate: true },
)

const canPreview = computed(() => preset.value !== 'custom' || hasExplicitDeleteRange(local))

// 直接确认时由服务端生成快照；空范围或 0 条匹配不能提交。
const confirmDisabled = computed(
  () => !canPreview.value || props.previewing || props.deleting || (props.preview !== null && props.preview.matched_count === 0),
)
const confirmDisabledReason = computed(() => {
  if (props.previewing || props.deleting) return ''
  if (!canPreview.value) return 'admin.promptAudit.events.filterDeleteConfirmInvalidRange'
  if (props.preview && props.preview.matched_count === 0) return 'admin.promptAudit.events.filterDeleteConfirmNoMatches'
  return ''
})

function criteriaChanged() {
  emit('criteria-change')
}

function setCondition(field: 'endpoint' | 'keyword' | 'group_id' | 'user_id', value: string) {
  local[field] = value
  criteriaChanged()
}
function requestPreview() {
  if (!canPreview.value) return
  emit('preview', resolveDeleteRangeFilters(local, preset.value))
}
function requestConfirm() {
  if (confirmDisabled.value) return
  emit('confirm', resolveDeleteRangeFilters(local, preset.value))
}
function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'medium' }).format(new Date(value))
}
</script>

<template>
  <BusinessDrawer :open="show" :title="t('admin.promptAudit.events.filterDeleteDialogTitle')" :width="700" class="audit-drawer" :busy="deleting || previewing" @close="$emit('close')">
    <div class="space-y-5 text-sm">
      <p class="text-gray-500 dark:text-dark-300">{{ t('admin.promptAudit.events.filterDeleteDialogDesc') }}</p>

      <fieldset>
        <legend class="text-xs font-medium text-gray-600 dark:text-dark-200">{{ t('admin.promptAudit.events.filterTimeRange') }}</legend>
        <AntRadioGroup v-model:value="preset" class="audit-actions mt-2" :disabled="previewing || deleting" @change="criteriaChanged" :aria-label="t('admin.promptAudit.events.filterTimeRange')">
          <AntRadioButton v-for="option in DELETE_RANGE_PRESETS" :key="option.id" :value="option.id" :data-test="'range-preset-' + option.id">
            {{ t('admin.promptAudit.events.timePresets.' + option.id) }}
          </AntRadioButton>
        </AntRadioGroup>
        <p class="mt-2 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.promptAudit.events.filterTimeRangeHint') }}</p>
        <div v-if="preset === 'custom'" class="mt-3 grid gap-3 sm:grid-cols-2" data-test="custom-range">
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.startAt') }}</span>
            <AntInput :disabled="previewing || deleting" v-model:value="local.start_at" type="datetime-local" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.startAt')" @change="criteriaChanged" />
          </label>
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.endAt') }}</span>
            <AntInput :disabled="previewing || deleting" v-model:value="local.end_at" type="datetime-local" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.endAt')" @change="criteriaChanged" />
          </label>
          <p v-if="!canPreview" class="text-xs text-red-600 dark:text-red-400 sm:col-span-2">{{ t('admin.promptAudit.events.customRangeInvalid') }}</p>
        </div>
      </fieldset>

      <div class="grid gap-3 sm:grid-cols-2">
        <label class="text-xs text-gray-600 dark:text-dark-200">
          <span>{{ t('admin.promptAudit.events.decision') }}</span>
          <AntSelect v-model:value="local.decision" :options="options('decisions')" :disabled="previewing || deleting" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.decision')" data-test="delete-decision" @change="criteriaChanged" />
        </label>
        <label class="text-xs text-gray-600 dark:text-dark-200">
          <span>{{ t('admin.promptAudit.events.risk') }}</span>
          <AntSelect v-model:value="local.risk_level" :options="options('riskLevels')" :disabled="previewing || deleting" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.risk')" data-test="delete-risk" @change="criteriaChanged" />
        </label>
      </div>

      <details class="rounded-xl border border-gray-200 px-4 py-3 dark:border-dark-700/60" data-test="more-conditions">
        <summary class="cursor-pointer select-none text-xs font-medium text-gray-600 dark:text-dark-200">{{ t('admin.promptAudit.events.moreConditions') }}</summary>
        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.endpoint') }}</span>
            <AntInput :disabled="previewing || deleting" :value="local.endpoint" type="text" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.endpoint')" @update:value="setCondition('endpoint', $event)" />
          </label>
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.keyword') }}</span>
            <AntInput :disabled="previewing || deleting" :value="local.keyword" type="text" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.keyword')" @update:value="setCondition('keyword', $event)" />
          </label>
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.groupId') }}</span>
            <AntInput :disabled="previewing || deleting" :value="local.group_id" inputmode="numeric" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.groupId')" @update:value="setCondition('group_id', $event)" />
          </label>
          <label class="text-xs text-gray-600 dark:text-dark-200">
            <span>{{ t('admin.promptAudit.events.userId') }}</span>
            <AntInput :disabled="previewing || deleting" :value="local.user_id" inputmode="numeric" class="mt-1 w-full" :aria-label="t('admin.promptAudit.events.userId')" @update:value="setCondition('user_id', $event)" />
          </label>
        </div>
      </details>

      <div v-if="preview" class="rounded-xl border border-red-200 bg-red-50/60 px-4 py-3 dark:border-red-900/60 dark:bg-red-950/20" data-test="delete-preview-result">
        <p class="text-sm font-semibold text-red-700 dark:text-red-300">{{ t('admin.promptAudit.events.filterDeleteCount', { count: preview.matched_count }) }}</p>
        <dl class="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs text-gray-600 dark:text-dark-300">
          <dt>{{ t('admin.promptAudit.events.snapshotMax') }}</dt>
          <dd>{{ preview.snapshot_max_id }}</dd>
          <dt>Filter SHA-256</dt>
          <dd class="break-all font-mono">{{ preview.filter_hash }}</dd>
          <dt>{{ t('admin.promptAudit.events.expiresAt') }}</dt>
          <dd>{{ formatDate(preview.expires_at) }}</dd>
        </dl>
        <p class="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.promptAudit.events.filterDeleteWarning') }}</p>
      </div>
      <p v-else class="rounded-xl border border-dashed border-gray-300 px-4 py-3 text-xs text-gray-500 dark:border-dark-600 dark:text-dark-400" data-test="delete-preview-empty">
        {{ t('admin.promptAudit.events.filterDeleteNeedPreview') }}
      </p>
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-3">
        <p v-if="confirmDisabledReason" class="mr-auto text-xs text-gray-500 dark:text-dark-400" data-test="confirm-disabled-reason">
          {{ t(confirmDisabledReason) }}
        </p>
        <AntButton :disabled="deleting || previewing" @click="$emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton html-type="button"  :disabled="!canPreview || previewing || deleting" data-test="run-delete-preview" @click="requestPreview">
          {{ previewing ? t('admin.promptAudit.events.filterDeletePreviewing') : t('admin.promptAudit.events.filterDeletePreviewAction') }}
        </AntButton>
        <AntButton
          html-type="button"
          type="primary" danger
          :disabled="confirmDisabled"
          :title="confirmDisabledReason ? t(confirmDisabledReason) : undefined"
          data-test="confirm-filter-delete"
          @click="requestConfirm"
        >
          {{ deleting ? t('common.submitting') : t('admin.promptAudit.events.confirmFilterDelete') }}
        </AntButton>
      </div>
    </template>
  </BusinessDrawer>
</template>
