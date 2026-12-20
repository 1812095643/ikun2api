<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import AntCard from 'ant-design-vue/es/card'
import { useRiskControlWorkspace } from './useRiskControl'

const { t } = useI18n()
const {
  apiKeyStatusDotClass, savedConfig, formatDateTime, formatNumber, modeLabel, preBlockAPIKeyLoadSummaryText, preBlockAPIKeyLoadWidth,
  preBlockAPIKeyLoads, preBlockMetricItems, queueUsagePercent, queueUsageStyle, runtimeMode, showPreBlockRuntimeCard, showWorkerRuntimeCard,
  status, workerDotClass, workerSlotClass, workerSlots,
} = useRiskControlWorkspace()
</script>

<template>
<div
  v-if="showPreBlockRuntimeCard"
  data-test="pre-block-runtime-cards"
  class="grid grid-cols-1 gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1fr)]"
>
  <AntCard data-test="pre-block-sync-card" size="small">
    <div class="flex flex-col gap-4 border-b border-gray-100 px-2 pb-3 dark:border-dark-700 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h2 class="text-base font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.preBlockSyncStatus') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.preBlockSyncHint') }}</p>
      </div>
      <span class="inline-flex w-fit items-center rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        {{ modeLabel(runtimeMode) }}
      </span>
    </div>

    <div class="px-2 py-3">
      <div data-test="pre-block-metric-grid" class="grid grid-cols-2 gap-3 md:grid-cols-3">
        <div
          v-for="item in preBlockMetricItems"
          :key="item.key"
          class="rounded-lg p-2"
          :class="item.class"
        >
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ item.label }}</p>
          <p class="mt-1 text-lg font-medium tabular-nums" :class="item.valueClass">{{ item.value }}</p>
          <p v-if="item.meta" class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400">{{ item.meta }}</p>
        </div>
      </div>
    </div>
  </AntCard>

  <AntCard data-test="pre-block-api-key-load-card" size="small">
    <div class="flex flex-col gap-4 border-b border-gray-100 px-2 pb-3 dark:border-dark-700 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h2 class="text-base font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.preBlockAPIKeyLoad') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.riskControl.preBlockAPIKeyLoadHint') }}
        </p>
      </div>
      <span class="inline-flex w-fit items-center rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        {{ preBlockAPIKeyLoadSummaryText }}
      </span>
    </div>

    <div class="px-2 py-3">
      <div
        v-if="preBlockAPIKeyLoads.length > 0"
        data-test="pre-block-api-key-load-list"
        class="max-h-[280px] space-y-3 overflow-y-auto pr-1"
      >
        <div
          v-for="item in preBlockAPIKeyLoads"
          :key="item.key_hash || item.index"
          class="rounded-lg bg-gray-50 p-3 dark:bg-dark-700/50"
        >
          <div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div class="min-w-0">
              <div class="flex min-w-0 items-center gap-2">
                <span class="font-mono text-sm font-semibold text-gray-900 dark:text-white">#{{ item.index + 1 }}</span>
                <span class="truncate font-mono text-sm text-gray-700 dark:text-gray-200">{{ item.masked || '-' }}</span>
                <span class="h-2 w-2 flex-shrink-0 rounded-full" :class="apiKeyStatusDotClass(item.status)"></span>
              </div>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.riskControl.preBlockAPIKeyTotals', { total: formatNumber(item.total), success: formatNumber(item.success), errors: formatNumber(item.errors) }) }}
              </p>
            </div>
            <div class="grid grid-cols-4 gap-2 text-right text-xs text-gray-500 dark:text-gray-400 sm:min-w-[280px]">
              <div>
                <p>{{ t('admin.riskControl.preBlockKeyActiveShort') }}</p>
                <p class="mt-1 text-sm font-semibold text-sky-700 dark:text-sky-300">{{ formatNumber(item.active) }}</p>
              </div>
              <div>
                <p>{{ t('admin.riskControl.preBlockKeyTotalShort') }}</p>
                <p class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ formatNumber(item.total) }}</p>
              </div>
              <div>
                <p>{{ t('admin.riskControl.preBlockKeyAvgShort') }}</p>
                <p class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ formatNumber(item.avg_latency_ms) }} ms</p>
              </div>
              <div>
                <p>{{ t('admin.riskControl.preBlockKeyLastShort') }}</p>
                <p class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ formatNumber(item.last_latency_ms) }} ms</p>
              </div>
            </div>
          </div>
          <div class="mt-3 h-1.5 overflow-hidden rounded-full bg-white dark:bg-dark-900">
            <div class="h-full rounded-full bg-sky-500" :style="{ width: preBlockAPIKeyLoadWidth(item.total) }"></div>
          </div>
        </div>
      </div>
      <p v-else class="rounded-lg bg-gray-50 p-4 text-sm text-gray-500 dark:bg-dark-700/50 dark:text-gray-400">
        {{ t('admin.riskControl.preBlockAPIKeyLoadEmpty') }}
      </p>
    </div>
  </AntCard>
</div>

<AntCard v-if="showWorkerRuntimeCard" size="small">
  <div class="flex flex-col gap-4 border-b border-gray-100 px-2 pb-3 dark:border-dark-700 lg:flex-row lg:items-center lg:justify-between">
    <div>
      <h2 class="text-base font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.workerStatus') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.workerStatusHint') }}</p>
    </div>
    <div class="flex flex-wrap items-center gap-2 text-sm text-gray-500 dark:text-gray-400">
      <span>{{ t('admin.riskControl.autoRefresh') }}</span>
      <span v-if="status?.last_cleanup_at">
        {{ t('admin.riskControl.lastCleanup', { time: formatDateTime(status.last_cleanup_at) }) }}
      </span>
    </div>
  </div>

  <div class="grid grid-cols-1 gap-6 p-6 xl:grid-cols-[minmax(0,360px)_1fr]">
    <div class="space-y-4">
      <div class="rounded-lg border border-gray-100 p-4 dark:border-dark-700">
        <div class="flex items-center justify-between gap-3">
          <div>
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.queueUsage') }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ formatNumber(status?.queue_length ?? 0) }} / {{ formatNumber(status?.queue_size ?? savedConfig?.queue_size ?? 0) }}
            </p>
          </div>
          <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ queueUsagePercent }}</span>
        </div>
        <div class="mt-4 h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
          <div class="h-full rounded-full bg-primary-500 transition-all duration-300" :style="queueUsageStyle"></div>
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-700/50">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.activeWorkers') }}</p>
          <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">{{ status?.active_workers ?? 0 }}</p>
        </div>
        <div class="rounded-lg bg-emerald-50 p-4 dark:bg-emerald-900/10">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.idleWorkers') }}</p>
          <p class="mt-2 text-2xl font-semibold text-emerald-700 dark:text-emerald-300">{{ status?.idle_workers ?? savedConfig?.worker_count ?? '—' }}</p>
        </div>
        <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-700/50">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.processed') }}</p>
          <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">{{ formatNumber(status?.processed ?? 0) }}</p>
        </div>
        <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-700/50">
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.droppedErrors') }}</p>
          <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">{{ formatNumber((status?.dropped ?? 0) + (status?.errors ?? 0)) }}</p>
        </div>
      </div>
    </div>

    <div>
      <div class="mb-3 flex items-center justify-between gap-3">
        <div>
          <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.workerPool') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.riskControl.workerPoolMeta', { active: status?.active_workers ?? 0, idle: status?.idle_workers ?? savedConfig?.worker_count ?? 0, total: status?.worker_count ?? savedConfig?.worker_count ?? 0 }) }}
          </p>
        </div>
        <span class="inline-flex items-center rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
          {{ modeLabel(runtimeMode) }}
        </span>
      </div>
      <div class="grid grid-cols-2 gap-2 sm:grid-cols-4 md:grid-cols-6 xl:grid-cols-8 2xl:grid-cols-10">
        <div
          v-for="worker in workerSlots"
          :key="worker.id"
          class="flex h-12 items-center justify-between rounded-lg border px-3 transition-colors"
          :class="workerSlotClass(worker.state)"
          :title="worker.label"
        >
          <span class="text-sm font-semibold">#{{ worker.id }}</span>
          <span class="h-2.5 w-2.5 rounded-full" :class="workerDotClass(worker.state)"></span>
        </div>
      </div>
    </div>
  </div>
</AntCard>
</template>
