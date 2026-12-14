<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import { computed, onBeforeUnmount, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AntigravityQuotaAssessment } from '@/api/admin/accounts'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ accountId: number }>()
const { t, n } = useI18n()
const snapshot = shallowRef<AntigravityQuotaAssessment | null>(null)
const pending = shallowRef<AbortController | null>(null)
const failed = shallowRef(false)
const rows = computed(() => Object.entries(snapshot.value?.details || {}).sort(([a], [b]) => a.localeCompare(b)))
const errorLabel = computed(() => {
  const code = snapshot.value?.error_code
  if (failed.value) return t('admin.accounts.quotaAssessment.unavailable')
  if (!code) return ''
  if (code === 'forbidden') return t('admin.accounts.quotaAssessment.forbidden')
  if (code === 'unauthenticated' || code === 'access_token_expired') {
    return t(snapshot.value?.needs_reauth ? 'admin.accounts.quotaAssessment.reauth' : 'admin.accounts.quotaAssessment.tokenUnavailable')
  }
  if (code === 'rate_limited') return t('admin.accounts.quotaAssessment.remoteLimit')
  return t('admin.accounts.quotaAssessment.unavailable')
})

function percent(value: number | null | undefined) {
  return value == null ? t('admin.accounts.quotaAssessment.unknown') : n(value / 100, { style: 'percent', maximumFractionDigits: 4 })
}

async function refresh() {
  if (pending.value) return
  const request = new AbortController()
  pending.value = request
  failed.value = false
  try {
    const result = await adminAPI.accounts.getAntigravityQuotaAssessment(props.accountId, request.signal)
    if (!request.signal.aborted) snapshot.value = result
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (pending.value === request) pending.value = null
  }
}

onBeforeUnmount(() => pending.value?.abort())
</script>

<template>
  <section class="mt-3 space-y-2">
    <div class="flex flex-wrap items-baseline gap-2">
      <AntButton size="small" :disabled="!!pending" @click="refresh">
        {{ t(pending ? 'admin.accounts.quotaAssessment.loading' : 'admin.accounts.quotaAssessment.check') }}
      </AntButton>
      <time v-if="snapshot?.updated_at" :datetime="snapshot.updated_at" class="text-xs text-gray-500">{{ formatDateTime(snapshot.updated_at) }}</time>
    </div>
    <p v-if="errorLabel" role="status" class="input-hint">{{ errorLabel }}</p>
    <p v-if="snapshot?.local_rate_limit_until" class="input-hint">{{ t('admin.accounts.quotaAssessment.localUntil', { time: formatDateTime(snapshot.local_rate_limit_until) }) }}</p>
    <div v-if="rows.length" class="max-h-64 overflow-auto">
      <table class="w-full text-left text-xs">
        <thead><tr class="text-gray-500">
          <th class="p-2">{{ t('admin.accounts.quotaAssessment.model') }}</th>
          <th class="p-2">{{ t('admin.accounts.quotaAssessment.used') }}</th>
          <th class="p-2">{{ t('admin.accounts.quotaAssessment.reset') }}</th>
          <th class="p-2">{{ t('admin.accounts.quotaAssessment.capabilities') }}</th>
        </tr></thead>
        <tbody><tr v-for="[id, detail] in rows" :key="id" class="border-t border-gray-200 dark:border-dark-600">
          <th scope="row" class="break-all p-2 font-medium">{{ id }}</th>
          <td class="p-2">{{ percent(snapshot?.quota?.[id]?.utilization) }}</td>
          <td class="p-2">
            {{ formatDateTime(snapshot?.quota?.[id]?.reset_time) || t('admin.accounts.quotaAssessment.unknown') }}
            <div v-if="snapshot?.model_rate_limit_until?.[id]">{{ t('admin.accounts.quotaAssessment.localUntil', { time: formatDateTime(snapshot.model_rate_limit_until[id]) }) }}</div>
          </td>
          <td class="p-2">
            <div v-if="detail.supports_images != null">{{ t(detail.supports_images ? 'admin.accounts.quotaAssessment.images' : 'admin.accounts.quotaAssessment.noImages') }}</div>
            <div v-if="detail.supports_thinking != null">{{ t(detail.supports_thinking ? 'admin.accounts.quotaAssessment.thinking' : 'admin.accounts.quotaAssessment.noThinking') }}</div>
            <div v-if="detail.thinking_budget != null">{{ t('admin.accounts.quotaAssessment.thinkingBudget', { count: n(detail.thinking_budget) }) }}</div>
            <div v-if="detail.max_tokens != null">{{ t('admin.accounts.quotaAssessment.context', { count: n(detail.max_tokens) }) }}</div>
            <div v-if="detail.max_output_tokens != null">{{ t('admin.accounts.quotaAssessment.output', { count: n(detail.max_output_tokens) }) }}</div>
            <span v-if="detail.supports_images == null && detail.supports_thinking == null && detail.thinking_budget == null && detail.max_tokens == null && detail.max_output_tokens == null">{{ t('admin.accounts.quotaAssessment.unknown') }}</span>
          </td>
        </tr></tbody>
      </table>
    </div>
    <p v-else-if="snapshot && !errorLabel" class="input-hint">{{ t('admin.accounts.quotaAssessment.empty') }}</p>
  </section>
</template>
