<template>
  <section class="settings-divided-section" aria-labelledby="backup-archive-title">
    <div class="settings-card-heading">
      <h3 id="backup-archive-title" class="settings-subheading">{{ t('admin.backup.archive.title') }}</h3>
      <label class="settings-switch-label" for="backup-archive-enabled">
        <span>{{ t('admin.backup.archive.enabled') }}</span>
        <AntSwitch id="backup-archive-enabled" data-testid="archive-enabled" :checked="modelValue.enabled"
          :aria-label="t('admin.backup.archive.title')" @update:checked="update({ enabled: $event === true })" />
      </label>
    </div>
    <template v-if="modelValue.enabled">
      <div class="settings-form-grid mt-3">
        <div>
          <label class="input-label" for="backup-archive-dates">{{ t('admin.backup.archive.dates') }}</label>
          <AntSelect id="backup-archive-dates" class="w-full" mode="multiple" :value="selectedDates" :options="dateOptions"
            :max-tag-count="3" :placeholder="t('admin.backup.archive.selectDates')" option-filter-prop="label"
            :aria-label="t('admin.backup.archive.dates')" aria-describedby="backup-archive-dates-hint"
            @update:value="updateDates" />
          <p id="backup-archive-dates-hint" class="settings-hint">{{ t('admin.backup.archive.datesHint') }}</p>
        </div>
        <div>
          <span class="input-label">{{ t('admin.backup.archive.retention') }}</span>
          <div class="settings-control-row">
            <AntInput v-if="!forever" data-testid="archive-count" :value="Number.isNaN(modelValue.retain_count) ? '' : modelValue.retain_count"
              type="number" min="1" step="1" :suffix="t('admin.backup.archive.copies')"
              :aria-label="t('admin.backup.archive.count')" aria-describedby="backup-archive-retention-hint" @update:value="setCount" />
            <AntCheckbox data-testid="archive-forever" :checked="forever" @update:checked="toggleForever">
              {{ t('admin.backup.archive.forever') }}
            </AntCheckbox>
          </div>
          <p id="backup-archive-retention-hint" class="settings-hint">{{ t(forever ? 'admin.backup.archive.foreverHint' : 'admin.backup.archive.countHint') }}</p>
        </div>
      </div>
      <p class="settings-hint mt-3">{{ t('admin.backup.archive.fallbackHint') }}</p>
      <p class="settings-hint">{{ t('admin.backup.archive.independentHint') }}</p>
    </template>
    <p v-else class="settings-hint">{{ t('admin.backup.archive.disabledHint') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import type { BackupMonthlyArchiveConfig } from '@/api/admin/backup'

const props = defineProps<{ modelValue: BackupMonthlyArchiveConfig }>()
const emit = defineEmits<{ 'update:modelValue': [value: BackupMonthlyArchiveConfig] }>()
const { t } = useI18n()
const MONTH_END = 32
const lastFiniteCount = ref(12)
const forever = computed(() => props.modelValue.retain_count === 0)
const dateOptions = computed(() => [
  ...Array.from({ length: 31 }, (_, index) => ({ value: index + 1, label: t('admin.backup.archive.day', { day: index + 1 }) })),
  { value: MONTH_END, label: t('admin.backup.archive.monthEnd') },
])
const selectedDates = computed(() => [
  ...props.modelValue.days,
  ...(props.modelValue.include_month_end ? [MONTH_END] : []),
])

watch(() => props.modelValue.retain_count, value => {
  if (Number.isInteger(value) && value > 0) lastFiniteCount.value = value
}, { immediate: true })

function update(patch: Partial<BackupMonthlyArchiveConfig>) {
  emit('update:modelValue', { ...props.modelValue, ...patch })
}
function updateDates(value: unknown) {
  if (!Array.isArray(value)) return
  const dates = value.filter((day): day is number => Number.isInteger(day) && day >= 1 && day <= MONTH_END)
  update({ days: dates.filter(day => day !== MONTH_END).sort((a, b) => a - b), include_month_end: dates.includes(MONTH_END) })
}
function setCount(raw: string) {
  const value = Number(raw)
  update({ retain_count: value === 0 ? Number.NaN : value })
}
function toggleForever(checked: boolean) {
  update({ retain_count: checked ? 0 : lastFiniteCount.value })
}
</script>
