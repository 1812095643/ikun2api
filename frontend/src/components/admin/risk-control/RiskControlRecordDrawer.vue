<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const {
  closeInputDetail, engineLabel, formatDateTime, inputDetailRow, inputSummaryText, moderationCategoryLabel, percent,
  resultColor, resultLabel,
} = useRiskControlWorkspace()
</script>

<template>
<BusinessDrawer
  :open="inputDetailRow !== null"
  :title="t('admin.riskControl.inputDetailTitle')"
  :width="760" class="audit-drawer"
  @close="closeInputDetail"
>
  <div v-if="inputDetailRow" class="space-y-5">
    <div class="text-sm break-words" data-test="audit-engine-meta">
      <span class="font-medium">{{ t('admin.riskControl.auditSource') }}: </span>
      <template v-if="inputDetailRow.engine_meta">
        {{ engineLabel(inputDetailRow.engine_meta.engine) }} · {{ inputDetailRow.engine_meta.model || '-' }} · {{ inputDetailRow.engine_meta.rules_version || '-' }}
        <span v-if="inputDetailRow.engine_meta.skipped_images"> · {{ t('admin.riskControl.skippedImages', { count: inputDetailRow.engine_meta.skipped_images }) }}</span>
      </template>
      <template v-else>{{ ['cyber_policy', 'claude_safeguard', 'image_safety', 'openai_safety', 'keyword_block', 'hash_block'].includes(inputDetailRow.action) ? '-' : t('admin.riskControl.legacyAuditSource') }}</template>
    </div>
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800/70">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.table.time') }}</p>
        <p class="audit-wrap mt-1 text-sm">{{ formatDateTime(inputDetailRow.created_at) }}</p>
      </div>
      <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800/70">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.table.user') }}</p>
        <p class="audit-wrap mt-1 text-sm">{{ inputDetailRow.user_email || '-' }}</p>
      </div>
      <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800/70">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.table.result') }}</p>
        <AntTag :color="resultColor(inputDetailRow)">
          {{ resultLabel(inputDetailRow) }}
        </AntTag>
      </div>
      <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800/70">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.table.highest') }}</p>
        <p class="audit-wrap mt-1 text-sm">
          {{ moderationCategoryLabel(inputDetailRow.highest_category, inputDetailRow.engine_meta?.category_names) }} / {{ percent(inputDetailRow.highest_score) }}
        </p>
      </div>
      <div v-if="inputDetailRow.matched_keyword" class="rounded-lg border border-red-100 bg-red-50 p-4 dark:border-red-900/60 dark:bg-red-900/20">
        <p class="text-xs font-medium text-red-500 dark:text-red-300">{{ t('admin.riskControl.matchedKeyword') }}</p>
        <p class="mt-1 truncate text-sm font-semibold text-red-700 dark:text-red-200" :title="inputDetailRow.matched_keyword">{{ inputDetailRow.matched_keyword }}</p>
      </div>
    </div>

    <p v-if="inputDetailRow.engine_meta?.confirmation" class="text-sm font-medium" :class="inputDetailRow.engine_meta.confirmation === 'cleared' ? 'text-emerald-600' : 'text-amber-600'">{{ t(inputDetailRow.engine_meta.confirmation === 'cleared' ? 'connections.auditCleared' : 'connections.auditConfirmed') }}</p>

    <div class="audit-section">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.inputDetailContent') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ inputDetailRow.endpoint || '-' }} · {{ inputDetailRow.provider || '-' }} / {{ inputDetailRow.model || '-' }}
          </p>
        </div>
        <span v-if="inputDetailRow.group_name" class="inline-flex rounded-md bg-sky-50 px-2.5 py-1 text-xs font-medium text-sky-700 dark:bg-sky-900/20 dark:text-sky-300">
          {{ inputDetailRow.group_name }}
        </span>
      </div>
      <pre class="audit-code mt-3">{{ inputSummaryText(inputDetailRow) }}</pre>
      <div v-if="inputDetailRow.input_excerpt && inputDetailRow.error" data-test="input-detail-upstream-error" class="mt-4">
        <p class="input-label">{{ t('admin.riskControl.inputDetailUpstreamError') }}</p>
        <pre class="audit-code mt-2">{{ inputDetailRow.error }}</pre>
      </div>
    </div>
  </div>

  <template #footer>
    <div class="flex justify-end">
      <AntButton @click="closeInputDetail">{{ t('common.close') }}</AntButton>
    </div>
  </template>
</BusinessDrawer>
</template>
