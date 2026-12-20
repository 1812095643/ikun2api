<template>
  <section class="time-pricing">
    <div class="time-pricing-head">
      <span>{{ t('admin.channels.form.timePricing') }}</span>
      <AntButton size="small" data-testid="add-time-period" @click="addPeriod">
        <template #icon><PlusOutlined /></template>{{ t('admin.channels.form.addTimePeriod') }}
      </AntButton>
    </div>
    <div v-show="modelValue.periods.length" class="time-pricing-options">
      <label>
        <span>{{ t('admin.channels.form.timezone') }}</span>
        <AntSelect :value="modelValue.timezone" :options="timezoneOptions" :aria-label="t('admin.channels.form.timezone')"
          data-testid="time-pricing-timezone" show-search option-filter-prop="label" @search="timezoneSearch = $event" @update:value="updateTimezone" />
      </label>
      <label>
        <span>{{ t('admin.channels.form.timePricingDayScope') }}</span>
        <AntSelect :value="modelValue.weekdays_only ? 'weekdays' : 'daily'" :options="dayScopeOptions" :aria-label="t('admin.channels.form.timePricingDayScope')"
          data-testid="time-pricing-day-scope" @update:value="updateDayScope" />
      </label>
    </div>

    <div v-if="modelValue.periods.length > 0" class="mt-3 space-y-3">
      <div
        v-for="(period, index) in modelValue.periods"
        :key="index"
        class="time-pricing-row"
      >
        <div class="min-w-0">
          <label :for="`${inputIdPrefix}-start-${index}`" class="block text-xs text-gray-400">
            {{ t('admin.channels.form.startTime') }}
          </label>
          <AntInput
            :id="`${inputIdPrefix}-start-${index}`"
            :value="period.start_time"
            type="text"
            inputmode="numeric"
            :maxlength="8"
            placeholder="HH:mm:ss"
            pattern="[0-9]{2}:[0-9]{2}:[0-9]{2}"
            autocomplete="off"
            @update:value="updatePeriod(index, 'start_time', normalizeClockTime($event))"
          />
        </div>
        <div class="min-w-0">
          <label :for="`${inputIdPrefix}-end-${index}`" class="block text-xs text-gray-400">
            {{ t('admin.channels.form.endTime') }}
          </label>
          <AntInput
            :id="`${inputIdPrefix}-end-${index}`"
            :value="period.end_time"
            type="text"
            inputmode="numeric"
            :maxlength="8"
            placeholder="HH:mm:ss"
            pattern="[0-9]{2}:[0-9]{2}:[0-9]{2}"
            autocomplete="off"
            @update:value="updatePeriod(index, 'end_time', normalizeClockTime($event))"
          />
        </div>
        <div class="min-w-0">
          <label :for="`${inputIdPrefix}-multiplier-${index}`" class="block text-xs text-gray-400">
            {{ t('admin.channels.form.multiplier') }}
          </label>
          <AntInput
            :id="`${inputIdPrefix}-multiplier-${index}`"
            :value="period.multiplier"
            type="number"
            min="0.01"
            step="0.01"
            @update:value="updatePeriod(index, 'multiplier', $event)"
            @blur="formatMultiplier(index, ($event.target as HTMLInputElement).value)"
          />
        </div>
        <AntButton
          type="text" danger
          :title="t('admin.channels.form.removeTimePeriod')"
          :aria-label="t('admin.channels.form.removeTimePeriod')"
          :data-testid="`remove-time-period-${index}`"
          @click="removePeriod(index)"
        >
          <template #icon><DeleteOutlined /></template>
        </AntButton>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import {
  COMMON_TIMEZONES,
  formatTimezoneOffset,
  isValidTimePricingMultiplier,
  type TimePricingFormEntry,
  type TimePricingPeriodFormEntry,
} from './types'

const { t } = useI18n()

const props = defineProps<{ modelValue: TimePricingFormEntry }>()
const emit = defineEmits<{ 'update:modelValue': [value: TimePricingFormEntry] }>()
const inputIdPrefix = `time-pricing-${useId()}`
const timezoneSearch = ref('')

const timezoneOptions = computed(() => {
  const current = props.modelValue.timezone
  const search = timezoneSearch.value.trim()
  const extra = search && formatTimezoneOffset(search) ? [search] : []
  return [...new Set([...COMMON_TIMEZONES, ...(current ? [current] : []), ...extra])].map(value => {
    const offset = formatTimezoneOffset(value)
    return { value, label: offset ? `${value} (${offset})` : value }
  })
})

const dayScopeOptions = computed(() => [
  { value: 'daily', label: t('admin.channels.form.timePricingEveryDay') },
  { value: 'weekdays', label: t('admin.channels.form.timePricingWeekdaysOnly') },
])

function updateTimezone(value: unknown) {
  if (typeof value === 'string') emit('update:modelValue', { ...props.modelValue, timezone: value })
}

function updateDayScope(value: unknown) {
  emit('update:modelValue', { ...props.modelValue, weekdays_only: value === 'weekdays' })
}

function normalizeClockTime(value: string): string {
  const normalized = value.replace(/：/g, ':')
  return normalized === '24:00:00' ? '00:00:00' : normalized
}

function addPeriod() {
  emit('update:modelValue', {
    ...props.modelValue,
    periods: [
      ...props.modelValue.periods,
      { start_time: '', end_time: '', multiplier: '1.00' },
    ],
  })
}

function updatePeriod(index: number, field: keyof TimePricingPeriodFormEntry, value: string) {
  const periods = props.modelValue.periods.map((period, current) =>
    current === index ? { ...period, [field]: value } : period)
  emit('update:modelValue', { ...props.modelValue, periods })
}

function formatMultiplier(index: number, value: string) {
  if (!isValidTimePricingMultiplier(value)) return
  updatePeriod(index, 'multiplier', Number(value).toFixed(2))
}

function removePeriod(index: number) {
  emit('update:modelValue', {
    ...props.modelValue,
    periods: props.modelValue.periods.filter((_period, current) => current !== index),
  })
}
</script>

<style scoped>
.time-pricing { display: grid; gap: 8px; border-top: 1px solid var(--ikun-card-border); padding-top: 8px; }
.time-pricing-head { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 6px; }
.time-pricing-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
.time-pricing-options label { display: grid; gap: 4px; min-width: 0; color: var(--ikun-muted); font-size: var(--ikun-text-sm, 13px); }
.time-pricing-options :deep(.ant-select) { min-width: 0; width: 100%; }
.time-pricing-row { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)) auto; gap: 7px; align-items: end; }
@media (max-width: 520px) {
  .time-pricing-options { grid-template-columns: minmax(0, 1fr); }
  .time-pricing-row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .time-pricing-row > .ant-btn { justify-self: end; }
}
</style>
