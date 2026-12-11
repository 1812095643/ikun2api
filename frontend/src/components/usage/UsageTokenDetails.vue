<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { UsageLog } from '@/types'
import { hasImageInputTokens, hasImageOutputTokens, textInputTokens, textOutputTokens } from '@/utils/imageUsage'

defineProps<{ row: UsageLog }>()
const { t } = useI18n()
</script>

<template>
  <div class="usage-token-details-content space-y-1.5">
    <div>
      <div class="text-xs font-semibold usage-detail-heading mb-1">{{ t('usage.tokenDetails') }}</div>
      <div v-if="row.input_tokens > 0 && !hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.inputTokens') }}</span>
        <span class="font-medium usage-detail-value">{{ row.input_tokens.toLocaleString() }}</span>
      </div>
      <div v-if="hasImageInputTokens(row) && textInputTokens(row) > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.inputTokens') }}</span>
        <span class="font-medium usage-detail-value">{{ textInputTokens(row).toLocaleString() }}</span>
      </div>
      <div v-if="hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('usage.imageInputTokens') }}</span>
        <span class="font-medium text-fuchsia-700 dark:text-fuchsia-300">{{ row.image_input_tokens.toLocaleString() }}</span>
      </div>
      <div v-if="row.output_tokens > 0 && !hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.outputTokens') }}</span>
        <span class="font-medium usage-detail-value">{{ row.output_tokens.toLocaleString() }}</span>
      </div>
      <div v-if="hasImageOutputTokens(row) && textOutputTokens(row) > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.outputTokens') }}</span>
        <span class="font-medium usage-detail-value">{{ textOutputTokens(row).toLocaleString() }}</span>
      </div>
      <div v-if="hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('usage.imageOutputTokens') }}</span>
        <span class="font-medium text-pink-700 dark:text-pink-300">{{ row.image_output_tokens.toLocaleString() }}</span>
      </div>
      <div v-if="row.cache_creation_tokens > 0">
        <!-- 只展开上游实际返回的缓存周期。 -->
        <template v-if="row.cache_creation_5m_tokens > 0 || row.cache_creation_1h_tokens > 0 || (row.cache_creation_30m_tokens ?? 0) > 0 || (row.cache_creation_12h_tokens ?? 0) > 0">
          <div v-if="row.cache_creation_5m_tokens > 0" class="flex items-center justify-between gap-4">
            <span class="usage-detail-label flex items-center gap-1.5">
              {{ t('admin.usage.cacheCreation5mTokens') }}
              <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-800 dark:text-amber-400 ring-1 ring-inset ring-amber-500/30">5m</span>
            </span>
            <span class="font-medium usage-detail-value">{{ row.cache_creation_5m_tokens.toLocaleString() }}</span>
          </div>
          <div v-if="row.cache_creation_1h_tokens > 0" class="flex items-center justify-between gap-4">
            <span class="usage-detail-label flex items-center gap-1.5">
              {{ t('admin.usage.cacheCreation1hTokens') }}
              <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-500/20 text-orange-800 dark:text-orange-400 ring-1 ring-inset ring-orange-500/30">1h</span>
            </span>
            <span class="font-medium usage-detail-value">{{ row.cache_creation_1h_tokens.toLocaleString() }}</span>
          </div>
          <template v-for="bucket in [{ ttl: '30m', tokens: row.cache_creation_30m_tokens ?? 0 }, { ttl: '12h', tokens: row.cache_creation_12h_tokens ?? 0 }]" :key="bucket.ttl">
            <div v-if="bucket.tokens > 0" class="flex items-center justify-between gap-4">
              <span class="usage-detail-label flex items-center gap-1.5">
                {{ t('admin.usage.cacheCreationTokens') }}
                <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-800 dark:text-amber-400 ring-1 ring-inset ring-amber-500/30">{{ bucket.ttl }}</span>
              </span>
              <span class="font-medium usage-detail-value">{{ bucket.tokens.toLocaleString() }}</span>
            </div>
          </template>
        </template>
        <!-- 无明细时，只显示聚合值 -->
        <div v-else class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('admin.usage.cacheCreationTokens') }}</span>
          <span class="font-medium usage-detail-value">{{ row.cache_creation_tokens.toLocaleString() }}</span>
        </div>
      </div>
      <div v-if="row.cache_ttl_overridden" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label flex items-center gap-1.5">
          {{ t('usage.cacheTtlOverriddenLabel') }}
          <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-500/20 text-rose-700 dark:text-rose-400 ring-1 ring-inset ring-rose-500/30">R-{{ row.cache_creation_1h_tokens > 0 ? '5m' : '1H' }}</span>
        </span>
        <span class="font-medium text-rose-700 dark:text-rose-400">{{ row.cache_creation_1h_tokens > 0 ? t('usage.cacheTtlOverridden1h') : t('usage.cacheTtlOverridden5m') }}</span>
      </div>
      <div v-if="row.cache_read_tokens > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.cacheReadTokens') }}</span>
        <span class="font-medium usage-detail-value">{{ row.cache_read_tokens.toLocaleString() }}</span>
      </div>
    </div>
    <div class="flex items-center justify-between gap-6 border-t border-[var(--ikun-line)] pt-1.5">
      <span class="usage-detail-label">{{ t('usage.totalTokens') }}</span>
      <span class="font-semibold text-blue-700 dark:text-blue-400">{{ ((row.input_tokens || 0) + (row.output_tokens || 0) + (row.cache_creation_tokens || 0) + (row.cache_read_tokens || 0)).toLocaleString() }}</span>
    </div>
  </div>
</template>
