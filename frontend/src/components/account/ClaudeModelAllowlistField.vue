<script setup lang="ts">
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelWhitelistSelector from './ModelWhitelistSelector.vue'
export interface AccountModelAllowlist { enabled: boolean; models: string[] }
const props = withDefaults(defineProps<{
  modelValue: AccountModelAllowlist
  accountId?: number
  platform?: string
  syncCredentials?: InstanceType<typeof ModelWhitelistSelector>['$props']['syncCredentials']
}>(), { platform: 'anthropic' })
const { t } = useI18n()
const isClaude = computed(() => props.platform === 'anthropic')
const emit = defineEmits<{ 'update:modelValue': [value: AccountModelAllowlist] }>()
const enabled = computed({ get: () => props.modelValue.enabled, set: value => emit('update:modelValue', { ...props.modelValue, enabled: value }) })
const models = computed({ get: () => props.modelValue.models, set: value => emit('update:modelValue', { ...props.modelValue, models: value }) })
</script>
<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600" :data-testid="isClaude ? 'claude-account-allowlist' : 'cn-account-allowlist'">
    <label class="flex items-center justify-between gap-3 text-sm font-medium text-gray-900 dark:text-gray-100">
      {{ isClaude ? 'Claude 账号模型白名单' : t('admin.accounts.cnProviders.modelAllowlist') }}
      <AntCheckbox v-model:checked="enabled" />
    </label>
    <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ isClaude ? '开启后，此账号只接收选中的模型。分组白名单同时生效，模型映射不变。' : t('admin.accounts.cnProviders.modelAllowlistHint') }}</p>
    <template v-if="enabled">
      <ModelWhitelistSelector v-model="models" :platform="platform" :account-id="accountId" :sync-credentials="syncCredentials" />
      <p v-if="!models.length" role="alert" class="text-xs text-amber-600 dark:text-amber-400">{{ isClaude ? '请至少选择一个模型后保存。' : t('admin.accounts.cnProviders.emptyAllowlist') }}</p>
    </template>
  </section>
</template>
