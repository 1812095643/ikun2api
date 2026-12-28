<script setup lang="ts">
import AntSelect from 'ant-design-vue/es/select'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RequestTimezoneSettings } from '@/utils/claudeRequestTimezone'
import OpenAIRequestTimezoneField from './OpenAIRequestTimezoneField.vue'
import ProxyLocalePreview from './ProxyLocalePreview.vue'

const props = defineProps<{ modelValue: RequestTimezoneSettings; proxyId?: number | null }>()
const emit = defineEmits<{ 'update:modelValue': [value: RequestTimezoneSettings] }>()
const { t } = useI18n()
const modes = computed(() => [
  { value: 'preserve', label: t('admin.accounts.openai.requestLocalePreserve') },
  { value: 'proxy', label: t('admin.accounts.openai.requestLocaleProxy') },
  { value: 'override', label: t('admin.accounts.openai.requestLocaleOverride') },
  { value: 'omit', label: t('admin.accounts.openai.requestLocaleOmit') }
])

function selectMode(value: unknown) {
  if (value !== 'preserve' && value !== 'proxy' && value !== 'override' && value !== 'omit') return
  const timezone = props.modelValue.timezone || (value === 'override' ? 'Asia/Singapore' : '')
  emit('update:modelValue', { timezoneMode: value, timezone })
}
</script>

<template>
  <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
    <div class="grid gap-3" :class="{ 'sm:grid-cols-2': modelValue.timezoneMode === 'override' }">
      <div>
        <label class="input-label">{{ t('admin.accounts.openai.requestTimezone') }}</label>
        <AntSelect class="w-full" :options="modes" :value="modelValue.timezoneMode"
          :aria-label="t('admin.accounts.openai.requestTimezone')" @update:value="selectMode" />
      </div>
      <OpenAIRequestTimezoneField v-if="modelValue.timezoneMode === 'override'"
        :bordered="false" :allow-inherit="false" :model-value="modelValue.timezone"
        :label="t('admin.accounts.openai.requestTimezoneValue')"
        @update:model-value="emit('update:modelValue', { ...modelValue, timezone: $event })" />
    </div>
    <ProxyLocalePreview v-if="modelValue.timezoneMode === 'proxy'" :proxy-id="proxyId" />
    <p v-else-if="modelValue.timezoneMode !== 'preserve'" class="input-hint">{{ t('admin.accounts.openai.claudeRequestTimezoneHint') }}</p>
  </div>
</template>
