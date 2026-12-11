<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { AdminUsageLog } from '@/types'
import { BILLING_MODE_TOKEN, imageUnitPrice, isImageUsage } from '@/utils/billingMode'
import { formatMultiplier } from '@/utils/formatters'
import {
  formatImageBillingSize, formatImageInputSize, formatImageOutputSize, formatImageSizeBreakdown,
  formatImageSizeSource, hasImageInputCost, hasImageInputTokens, hasImageOutputCost,
  hasImageOutputTokens, textInputTokens, textOutputTokens,
} from '@/utils/imageUsage'
import { formatTokenPricePerMillion, getAccountBilledCost } from '@/utils/usagePricing'
import { getUsageServiceTierLabel } from '@/utils/usageServiceTier'

defineProps<{ row: AdminUsageLog; showAccountBilling: boolean }>()
const { t } = useI18n()
</script>

<template>
  <div class="usage-cost-details-content space-y-1.5">
    <!-- 按计费类型展示费用构成和单价。 -->
    <div class="mb-2 border-b border-[var(--ikun-line)] pb-1.5">
      <div class="text-xs font-semibold usage-detail-heading mb-1">{{ t('usage.costDetails') }}</div>
      <div v-if="row.input_cost > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.inputCost') }}</span>
        <span class="font-medium usage-detail-value">${{ row.input_cost.toFixed(8) }}</span>
      </div>
      <div v-if="hasImageInputCost(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('usage.imageInputCost') }}</span>
        <span class="font-medium text-fuchsia-700 dark:text-fuchsia-300">${{ row.image_input_cost.toFixed(8) }}</span>
      </div>
      <div v-if="row.output_cost > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.outputCost') }}</span>
        <span class="font-medium usage-detail-value">${{ row.output_cost.toFixed(8) }}</span>
      </div>
      <div v-if="hasImageOutputCost(row)" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('usage.imageOutputCost') }}</span>
        <span class="font-medium text-pink-700 dark:text-pink-300">${{ row.image_output_cost.toFixed(8) }}</span>
      </div>
      <!-- Token 单价以每百万 Token 计。 -->
      <template v-if="!isImageUsage(row) && (!row.billing_mode || row.billing_mode === BILLING_MODE_TOKEN)">
        <div v-if="textInputTokens(row) > 0" class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.inputTokenPrice') }}</span>
          <span class="font-medium text-sky-700 dark:text-sky-300">{{ formatTokenPricePerMillion(row.input_cost, textInputTokens(row)) }} {{ t('usage.perMillionTokens') }}</span>
        </div>
        <div v-if="hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageInputTokenPrice') }}</span>
          <span class="font-medium text-fuchsia-700 dark:text-fuchsia-300">{{ formatTokenPricePerMillion(row.image_input_cost ?? 0, row.image_input_tokens) }} {{ t('usage.perMillionTokens') }}</span>
        </div>
        <div v-if="row.output_cost > 0 && textOutputTokens(row) > 0" class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.outputTokenPrice') }}</span>
          <span class="font-medium text-violet-700 dark:text-violet-300">{{ formatTokenPricePerMillion(row.output_cost, textOutputTokens(row)) }} {{ t('usage.perMillionTokens') }}</span>
        </div>
        <div v-if="hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageOutputTokenPrice') }}</span>
          <span class="font-medium text-pink-700 dark:text-pink-300">{{ formatTokenPricePerMillion(row.image_output_cost ?? 0, row.image_output_tokens) }} {{ t('usage.perMillionTokens') }}</span>
        </div>
      </template>
      <template v-else-if="isImageUsage(row)">
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageCount') }}</span>
          <span class="font-medium usage-detail-value">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageBillingSize') }}</span>
          <span class="font-medium usage-detail-value">{{ formatImageBillingSize(row, t) }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageSizeSource') }}</span>
          <span class="font-medium usage-detail-value">{{ formatImageSizeSource(row, t) }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageInputSize') }}</span>
          <span class="font-medium usage-detail-value">{{ formatImageInputSize(row, t) }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageOutputSize') }}</span>
          <span class="font-medium usage-detail-value">{{ formatImageOutputSize(row, t) }}</span>
        </div>
        <div v-if="formatImageSizeBreakdown(row)" class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageSizeBreakdown') }}</span>
          <span class="font-medium usage-detail-value">{{ formatImageSizeBreakdown(row) }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageUnitPrice') }}</span>
          <span class="font-medium text-sky-700 dark:text-sky-300">${{ imageUnitPrice(row).toFixed(8) }}</span>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="usage-detail-label">{{ t('usage.imageTotalPrice') }}</span>
          <span class="font-medium usage-detail-value">${{ row.total_cost?.toFixed(8) || '0.00000000' }}</span>
        </div>
      </template>
      <div v-else class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('usage.unitPrice') }}</span>
        <span class="font-medium text-sky-700 dark:text-sky-300">${{ row.total_cost?.toFixed(8) || '0.00000000' }}</span>
      </div>
      <div v-if="row.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.cacheCreationCost') }}</span>
        <span class="font-medium usage-detail-value">${{ row.cache_creation_cost.toFixed(8) }}</span>
      </div>
      <div v-if="row.cache_read_cost > 0" class="flex items-center justify-between gap-4">
        <span class="usage-detail-label">{{ t('admin.usage.cacheReadCost') }}</span>
        <span class="font-medium usage-detail-value">${{ row.cache_read_cost.toFixed(8) }}</span>
      </div>
    </div>
    <!-- 倍率与费用汇总。 -->
    <div class="flex items-center justify-between gap-6">
      <span class="usage-detail-label">{{ t('usage.serviceTier') }}</span>
      <span class="font-semibold text-cyan-700 dark:text-cyan-300">{{ getUsageServiceTierLabel(row.service_tier, t) }}</span>
    </div>
    <div class="flex items-center justify-between gap-6">
      <span class="usage-detail-label">{{ t('usage.rate') }}</span>
      <span class="font-semibold text-blue-700 dark:text-blue-400">{{ formatMultiplier(row.rate_multiplier ?? 1) }}x</span>
    </div>
    <div class="flex items-center justify-between gap-6">
      <span class="usage-detail-label">{{ t('usage.original') }}</span>
      <span class="font-medium usage-detail-value">${{ row.total_cost?.toFixed(8) || '0.00000000' }}</span>
    </div>
    <div class="flex items-center justify-between gap-6">
      <span class="usage-detail-label">{{ t('usage.userBilled') }}</span>
      <span class="font-semibold text-green-700 dark:text-green-400">${{ row.actual_cost?.toFixed(8) || '0.00000000' }}</span>
    </div>
    <!-- 仅管理员可查看账户侧费用。 -->
    <template v-if="showAccountBilling">
      <div class="flex items-center justify-between gap-6 border-t border-[var(--ikun-line)] pt-1.5">
        <span class="usage-detail-label">{{ t('usage.accountMultiplier') }}</span>
        <span class="font-semibold text-blue-700 dark:text-blue-400">{{ formatMultiplier(row.account_rate_multiplier ?? 1) }}x</span>
      </div>
      <div class="flex items-center justify-between gap-6">
        <span class="usage-detail-label">{{ t('usage.accountBilled') }}</span>
        <span class="font-semibold text-green-700 dark:text-green-400">
          ${{ getAccountBilledCost(row).toFixed(8) }}
        </span>
      </div>
    </template>
  </div>
</template>
