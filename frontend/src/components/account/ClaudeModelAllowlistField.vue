<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { accountsAPI } from '@/api/admin/accounts'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import ModelWhitelistSelector from './ModelWhitelistSelector.vue'
export interface AccountModelAllowlist { enabled: boolean; models: string[] }
const props = defineProps<{ modelValue: AccountModelAllowlist; accountId?: number; web?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: AccountModelAllowlist] }>()
const { t } = useI18n()
const appStore = useAppStore()
const enabled = computed({ get: () => props.modelValue.enabled, set: value => emit('update:modelValue', { ...props.modelValue, enabled: value }) })
const models = computed({ get: () => props.modelValue.models, set: value => emit('update:modelValue', { ...props.modelValue, models: value }) })
const webModels = ref<string[]>([])
const syncing = ref(false)
let loadVersion = 0
onUnmounted(() => { ++loadVersion })

watch([() => props.web, () => props.accountId, enabled], async ([web, id, active]) => {
  if (!web || !id || !active || syncing.value) return
  const version = ++loadVersion
  try {
    const result = await accountsAPI.getAvailableModels(id)
    if (version === loadVersion) webModels.value = result.map(model => model.id)
  } catch (error) {
    if (version === loadVersion) appStore.showError(extractApiErrorMessage(error, t('admin.accounts.web.modelCatalogUnavailable')))
  }
}, { immediate: true })

const syncModels = async () => {
  if (!props.accountId || syncing.value) return
  const version = ++loadVersion
  syncing.value = true
  try {
    const result = await accountsAPI.syncUpstreamModels(props.accountId)
    if (version !== loadVersion) return
    webModels.value = result.models
    appStore.showSuccess(t('admin.accounts.web.modelCatalogSynced', { count: result.models.length }))
  } catch (error) {
    if (version === loadVersion) {
      appStore.showError(t('admin.accounts.syncUpstreamModelsError', {
        message: extractApiErrorMessage(error, t('admin.accounts.syncUpstreamModelsFailed'))
      }))
    }
  } finally {
    syncing.value = false
  }
}
</script>
<template>
  <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600" data-testid="claude-account-allowlist">
    <div class="flex flex-wrap items-center gap-3">
      <label class="flex flex-1 items-center justify-between gap-3 text-sm font-medium text-gray-900 dark:text-gray-100">
        Claude 账号模型白名单
        <input v-model="enabled" type="checkbox" class="rounded border-gray-300 text-primary-600" />
      </label>
      <button v-if="web && accountId" type="button" data-testid="sync-web-model-catalog"
        class="btn btn-secondary btn-sm" :disabled="syncing" @click="syncModels">
        {{ t(syncing ? 'admin.accounts.syncUpstreamModelsLoading' : 'admin.accounts.syncUpstreamModels') }}
      </button>
    </div>
    <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">开启后，此账号只接收选中的模型。分组白名单同时生效，模型映射不变。</p>
    <template v-if="enabled">
      <ModelWhitelistSelector v-model="models" platform="anthropic" :account-id="accountId"
        :model-candidates="web ? webModels : undefined" :show-sync-button="!web" />
      <p v-if="!models.length" role="alert" class="text-xs text-amber-600 dark:text-amber-400">请至少选择一个模型后保存。</p>
    </template>
  </section>
</template>
