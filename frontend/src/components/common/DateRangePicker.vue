<template>
  <div ref="containerRef" class="relative" :style="pickerTheme">
    <AntButton
      class="date-picker-trigger"
      :aria-expanded="isOpen"
      :aria-controls="isOpen ? panelId : undefined"
      @click="toggle"
    >
      <Icon name="calendar" size="sm" class="date-picker-icon" aria-hidden="true" />
      <span>{{ displayValue }}</span>
      <Icon name="chevronDown" size="sm" class="date-picker-chevron" aria-hidden="true" />
    </AntButton>

    <Transition name="date-picker-dropdown">
      <div v-if="isOpen" :id="panelId" class="date-picker-dropdown">
        <div class="date-picker-presets">
          <AntButton
            v-for="preset in presets"
            :key="preset.value"
            type="text"
            class="date-picker-preset"
            :aria-pressed="isPresetActive(preset)"
            @click="selectPreset(preset)"
          >
            {{ t(preset.labelKey) }}
          </AntButton>
        </div>

        <div class="date-picker-custom">
          <div class="date-picker-field">
            <label :for="`${panelId}-start`" class="date-picker-label">{{ t('dates.startDate') }}</label>
            <input
              :id="`${panelId}-start`"
              v-model="localStartDate"
              type="date"
              :max="localEndDate || tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
          <Icon name="arrowRight" size="sm" class="date-picker-separator" aria-hidden="true" />
          <div class="date-picker-field">
            <label :for="`${panelId}-end`" class="date-picker-label">{{ t('dates.endDate') }}</label>
            <input
              :id="`${panelId}-end`"
              v-model="localEndDate"
              type="date"
              :min="localStartDate"
              :max="tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
        </div>

        <div class="date-picker-actions">
          <AntButton type="primary" class="date-picker-apply" @click="apply">
            <span>{{ t('dates.apply') }}</span>
          </AntButton>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, useId, watch, onMounted, onUnmounted } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import antTheme from 'ant-design-vue/es/theme'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

interface DatePreset {
  labelKey: string
  value: string
  getRange: () => { start: string; end: string }
}

interface Props {
  startDate: string
  endDate: string
}

interface Emits {
  (e: 'update:startDate', value: string): void
  (e: 'update:endDate', value: string): void
  (e: 'change', range: { startDate: string; endDate: string; preset: string | null }): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t, locale } = useI18n()
const panelId = useId()
const { token } = antTheme.useToken()
const pickerTheme = computed(() => ({
  '--picker-surface': token.value.colorBgElevated,
  '--picker-field': token.value.colorBgContainer,
  '--picker-text': token.value.colorText,
  '--picker-muted': token.value.colorTextSecondary,
  '--picker-icon': token.value.colorTextTertiary,
  '--picker-line': token.value.colorBorderSecondary,
  '--picker-control-border': token.value.colorBorder,
  '--picker-primary': token.value.colorPrimary,
  '--picker-selected': token.value.colorPrimaryBg,
  '--picker-selected-hover': token.value.colorPrimaryBgHover,
  '--picker-selected-text': token.value.colorPrimaryText,
  '--picker-focus': token.value.controlOutline,
  '--picker-shadow': token.value.boxShadowSecondary,
  '--picker-radius': `${token.value.borderRadius}px`,
  '--picker-panel-radius': `${token.value.borderRadiusLG}px`,
  '--picker-control-height': `${token.value.controlHeight}px`,
  '--picker-small-font': `${token.value.fontSizeSM}px`,
}))

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)
const localStartDate = ref(props.startDate)
const localEndDate = ref(props.endDate)
const activePreset = ref<string | null>('last24Hours')

const today = () => formatDateToString(new Date())

// Tomorrow's date - used for max date to handle timezone differences
// When user is in a timezone behind the server, "today" on server might be "tomorrow" locally
const tomorrow = () => {
  const d = new Date()
  d.setDate(d.getDate() + 1)
  return formatDateToString(d)
}

// Helper function to format date to YYYY-MM-DD using local timezone
const formatDateToString = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const presets: DatePreset[] = [
  {
    labelKey: 'dates.today',
    value: 'today',
    getRange: () => {
      const t = today()
      return { start: t, end: t }
    }
  },
  {
    labelKey: 'dates.yesterday',
    value: 'yesterday',
    getRange: () => {
      const d = new Date()
      d.setDate(d.getDate() - 1)
      const yesterday = formatDateToString(d)
      return { start: yesterday, end: yesterday }
    }
  },
  {
    labelKey: 'dates.last24Hours',
    value: 'last24Hours',
    getRange: () => {
      const end = new Date()
      const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
      return {
        start: formatDateToString(start),
        end: formatDateToString(end)
      }
    }
  },
  {
    labelKey: 'dates.last7Days',
    value: '7days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 6)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last14Days',
    value: '14days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 13)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last30Days',
    value: '30days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 29)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.thisMonth',
    value: 'thisMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 1))
      return { start, end: today() }
    }
  },
  {
    labelKey: 'dates.lastMonth',
    value: 'lastMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth() - 1, 1))
      const end = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 0))
      return { start, end }
    }
  }
]

const displayValue = computed(() => {
  if (activePreset.value) {
    const preset = presets.find((p) => p.value === activePreset.value)
    if (preset) return t(preset.labelKey)
  }

  if (localStartDate.value && localEndDate.value) {
    if (localStartDate.value === localEndDate.value) {
      return formatDate(localStartDate.value)
    }
    return `${formatDate(localStartDate.value)} - ${formatDate(localEndDate.value)}`
  }

  return t('dates.selectDateRange')
})

const formatDate = (dateStr: string): string => {
  const date = new Date(dateStr + 'T00:00:00')
  const dateLocale = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return date.toLocaleDateString(dateLocale, { month: 'short', day: 'numeric' })
}

const isPresetActive = (preset: DatePreset): boolean => {
  return activePreset.value === preset.value
}

const selectPreset = (preset: DatePreset) => {
  const range = preset.getRange()
  localStartDate.value = range.start
  localEndDate.value = range.end
  activePreset.value = preset.value
}

const onDateChange = () => {
  // Check if current dates match any preset
  activePreset.value = null
  for (const preset of presets) {
    const range = preset.getRange()
    if (range.start === localStartDate.value && range.end === localEndDate.value) {
      activePreset.value = preset.value
      break
    }
  }
}

const toggle = () => {
  isOpen.value = !isOpen.value
}

const apply = () => {
  emit('update:startDate', localStartDate.value)
  emit('update:endDate', localEndDate.value)
  emit('change', {
    startDate: localStartDate.value,
    endDate: localEndDate.value,
    preset: activePreset.value
  })
  isOpen.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  if (containerRef.value && !containerRef.value.contains(event.target as Node)) {
    isOpen.value = false
  }
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && isOpen.value) {
    isOpen.value = false
  }
}

// Restore the applied range after dismissal, including parent updates from Apply.
watch(isOpen, (open) => {
  if (open) return
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  onDateChange()
}, { flush: 'post' })

// Sync local state with props
watch(
  () => props.startDate,
  (val) => {
    localStartDate.value = val
    onDateChange()
  }
)

watch(
  () => props.endDate,
  (val) => {
    localEndDate.value = val
    onDateChange()
  }
)

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
  // Initialize active preset detection
  onDateChange()
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<style scoped>
.date-picker-trigger {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding-inline: 10px;
  color: var(--picker-text);
  font-weight: 400;
}
.date-picker-trigger[aria-expanded='true'] {
  border-color: var(--picker-primary);
  color: var(--picker-selected-text);
}
.date-picker-trigger > :is(.date-picker-icon, .date-picker-chevron),
.date-picker-separator {
  flex: none;
  color: var(--picker-icon);
}
.date-picker-trigger[aria-expanded='true'] > :is(.date-picker-icon, .date-picker-chevron) { color: inherit; }
.date-picker-chevron { transition: transform var(--ikun-spring-motion, 180ms ease-out); }
.date-picker-trigger[aria-expanded='true'] > .date-picker-chevron { transform: rotate(180deg); }

.date-picker-dropdown {
  position: absolute;
  z-index: 100;
  inset-block-start: calc(100% + 6px);
  inset-inline-start: 0;
  width: min(320px, calc(100vw - 32px));
  padding: 8px;
  border: 1px solid var(--picker-line);
  border-radius: var(--picker-panel-radius);
  background: var(--picker-surface);
  box-shadow: var(--picker-shadow);
  color: var(--picker-text);
}
.date-picker-presets { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 3px 4px; }
.date-picker-preset { height: 28px; padding-inline: 4px; color: var(--picker-muted); font-size: var(--picker-small-font); }
.date-picker-preset[aria-pressed='true'] { background: var(--picker-selected); color: var(--picker-selected-text); font-weight: 500; }
.date-picker-preset[aria-pressed='true']:not(:disabled):hover { background: var(--picker-selected-hover); color: var(--picker-selected-text); }

.date-picker-custom {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: end;
  gap: 7px;
  margin-block-start: 8px;
  padding: 9px 2px 0;
  border-block-start: 1px solid var(--picker-line);
}
.date-picker-label { display: block; margin-block-end: 4px; color: var(--picker-muted); font-size: var(--picker-small-font); }
.date-picker-input {
  display: block;
  width: 100%;
  min-width: 0;
  height: var(--picker-control-height);
  padding: 0 7px;
  border: 1px solid var(--picker-control-border);
  border-radius: var(--picker-radius);
  background: var(--picker-field);
  color: var(--picker-text);
  font: inherit;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  transition: border-color var(--ikun-color-duration, 150ms), box-shadow var(--ikun-color-duration, 150ms);
}
.date-picker-input:hover, .date-picker-input:focus { border-color: var(--picker-primary); }
.date-picker-input:focus { outline: none; box-shadow: 0 0 0 2px var(--picker-focus); }
.date-picker-input::-webkit-calendar-picker-indicator { cursor: pointer; opacity: .66; }
.date-picker-input::-webkit-calendar-picker-indicator:hover { opacity: 1; }
.date-picker-separator { align-self: end; margin-block-end: calc((var(--picker-control-height) - 16px) / 2); }
.date-picker-actions { display: flex; justify-content: flex-end; margin-block-start: 10px; }
.date-picker-apply { padding-inline: 14px; }

.date-picker-dropdown-enter-active, .date-picker-dropdown-leave-active {
  transition: opacity var(--ikun-color-duration, 150ms), transform var(--ikun-spring-motion, 180ms ease-out);
}
.date-picker-dropdown-enter-from, .date-picker-dropdown-leave-to { opacity: 0; transform: translateY(-4px); }

@media (prefers-reduced-motion: reduce) {
  .date-picker-chevron, .date-picker-input, .date-picker-dropdown-enter-active, .date-picker-dropdown-leave-active { transition: none; }
}
</style>
