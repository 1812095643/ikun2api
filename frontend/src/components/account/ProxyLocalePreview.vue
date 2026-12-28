<template>
  <div class="mt-2 text-xs" data-test="proxy-locale-preview">
    <p class="input-hint">{{ t('admin.accounts.openai.requestLocaleProxyHint') }}</p>
    <button type="button" class="btn btn-secondary mt-2" :disabled="loading" @click="resolve">
      {{ t(loading ? 'common.loading' : 'admin.accounts.openai.requestLocaleResolve') }}
    </button>
    <p v-if="result" class="mt-2 text-gray-600 dark:text-gray-300">{{ result.ip }} · {{ result.country }} · {{ result.timezone }}</p>
    <p v-if="failed" class="mt-2 text-red-500" role="alert">{{ t('admin.accounts.openai.requestLocaleResolveFailed') }}</p>
  </div>
</template>
<script setup lang="ts">
import { ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
const props = defineProps<{ proxyId?: number | null }>()
const { t } = useI18n()
const result = ref<{ ip: string; country: string; timezone: string } | null>(null)
const loading = ref(false)
const failed = ref(false)
let generation = 0
function invalidate() { generation++; result.value = null; failed.value = false; loading.value = false }
watch(() => props.proxyId, invalidate)
onBeforeUnmount(invalidate)
async function resolve() {
  const current = ++generation
  loading.value = true
  failed.value = false
  result.value = null
  try {
    const value = await adminAPI.accounts.resolveRequestLocale(props.proxyId ?? null)
    if (current === generation) result.value = value
  } catch {
    if (current === generation) failed.value = true
  } finally {
    if (current === generation) loading.value = false
  }
}
</script>
