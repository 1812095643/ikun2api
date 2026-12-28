<script setup lang="ts">
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ProxyLocalePreview from './ProxyLocalePreview.vue'
import OpenAIRequestTimezoneField from './OpenAIRequestTimezoneField.vue'
import type { OpenAIRequestLocale } from '@/utils/openaiRequestLocale'

const props = defineProps<{ modelValue: OpenAIRequestLocale; proxyId?: number | null }>()
const emit = defineEmits<{ 'update:modelValue': [value: OpenAIRequestLocale] }>()
const { t } = useI18n()
const modes = computed(() => [
  { value: 'proxy', label: t('admin.accounts.openai.requestLocaleProxy') },
  { value: 'preserve', label: t('admin.accounts.openai.requestLocalePreserve') },
  { value: 'omit', label: t('admin.accounts.openai.requestLocaleOmit') }
])
const zoneModes = computed(() => [
  { value: 'inherit', label: t('admin.accounts.openai.requestLocaleInherit') },
  ...modes.value,
  { value: 'override', label: t('admin.accounts.openai.requestLocaleOverride') }
])
const countryModes = computed(() => [
  ...modes.value,
  { value: 'override_if_present', label: t('admin.accounts.openai.requestCountryOverrideIfPresent') },
  { value: 'override', label: t('admin.accounts.openai.requestCountryOverride') }
])
function patch(change: Partial<OpenAIRequestLocale>) {
  emit('update:modelValue', { ...props.modelValue, ...change })
}
function selectZone(value: unknown) {
  if (value === 'proxy' || value === 'inherit' || value === 'preserve' || value === 'omit' || value === 'override') patch({ timezoneMode: value })
}
function selectCountry(value: unknown) {
  if (value === 'proxy' || value === 'preserve' || value === 'omit' || value === 'override_if_present' || value === 'override') patch({ countryMode: value })
}
</script>

<template>
  <div class="request-locale-fields border-t border-gray-200 pt-4 dark:border-dark-600">
    <div>
      <label class="input-label">{{ t('admin.accounts.openai.requestCountry') }}</label>
      <AntSelect :value="modelValue.countryMode" :options="countryModes" :aria-label="t('admin.accounts.openai.requestCountry')" @update:value="selectCountry" class="w-full" />
      <AntInput v-if="modelValue.countryMode === 'override' || modelValue.countryMode === 'override_if_present'" class="mt-2" :maxlength="2" autocomplete="off" :value="modelValue.country" :aria-label="t('admin.accounts.openai.requestCountryCode')" :placeholder="t('admin.accounts.openai.requestCountryPlaceholder')" @input="patch({ country: ($event.target as HTMLInputElement).value.trim().toUpperCase() })" />
    </div>
    <div>
      <label class="input-label">{{ t('admin.accounts.openai.requestTimezone') }}</label>
      <AntSelect :value="modelValue.timezoneMode" :options="zoneModes" :aria-label="t('admin.accounts.openai.requestTimezone')" @update:value="selectZone" class="w-full" />
    </div>
    <OpenAIRequestTimezoneField v-if="modelValue.timezoneMode === 'inherit' || modelValue.timezoneMode === 'override'"
      :bordered="false" :model-value="modelValue.timezone" :allow-inherit="modelValue.timezoneMode === 'inherit'"
      :label="t('admin.accounts.openai.requestTimezoneValue')" @update:model-value="patch({ timezone: $event })" />
    <ProxyLocalePreview v-if="modelValue.timezoneMode === 'proxy' || modelValue.countryMode === 'proxy'" :proxy-id="proxyId" class="col-span-full" />
  </div>
</template>

<style scoped>
.request-locale-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 178px), 1fr));
  align-items: start;
  gap: 8px 12px;
}
.request-locale-fields > * { min-width: 0; }
</style>
