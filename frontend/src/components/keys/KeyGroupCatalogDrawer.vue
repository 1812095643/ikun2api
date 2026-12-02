<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import '@/styles/workspace.css'

const props = defineProps<{ groups: Group[]; userRates: Record<number, number>; loading: boolean; failed: boolean; ratesFailed: boolean }>()
const emit = defineEmits<{ close: []; retry: [] }>()
const { t, locale } = useI18n()
const query = shallowRef('')
const visible = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return term ? props.groups.filter(group =>
    [group.name, group.description, group.platform].some(text => text?.toLocaleLowerCase().includes(term))) : props.groups
})
const currency = computed(() => new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', maximumFractionDigits: 6 }))
const limit = (value?: number | null) => value == null || value <= 0 ? t('keys.groupCatalog.noLimit') : currency.value.format(value)
const periods = [
  { label: 'daily', field: 'daily_limit_usd' },
  { label: 'weekly', field: 'weekly_limit_usd' },
  { label: 'monthly', field: 'monthly_limit_usd' },
] as const
</script>

<template>
  <WorkspaceDialog open drawer :title="t('keys.groupCatalog.title')" @update:open="emit('close')">
    <div class="space-y-4 text-gray-900 dark:text-dark-100">
      <div class="flex flex-wrap items-center gap-2.5">
        <input v-model="query" type="search" class="input min-w-36 flex-1"
          :placeholder="t('keys.groupCatalog.search')" :aria-label="t('keys.groupCatalog.search')" />
        <span class="text-sm tabular-nums text-gray-500 dark:text-dark-300">{{ t('keys.groupCatalog.count', { count: visible.length }) }}</span>
      </div>
      <p v-if="loading" class="py-7 text-center text-sm text-gray-500 dark:text-dark-300" role="status">{{ t('common.loading') }}</p>
      <div v-else-if="failed" class="flex flex-wrap items-center justify-between gap-2" role="alert">
        <span class="text-sm text-gray-500 dark:text-dark-300">{{ t('keys.groupCatalog.loadFailed') }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="emit('retry')">{{ t('common.refresh') }}</button>
      </div>
      <template v-else>
        <p v-if="ratesFailed" class="text-xs text-gray-500 dark:text-dark-300" role="status">{{ t('keys.groupCatalog.ratesUnavailable') }}
          <button type="button" class="ml-2 underline underline-offset-2" @click="emit('retry')">{{ t('common.refresh') }}</button>
        </p>
        <p v-if="!visible.length" class="py-7 text-center text-sm text-gray-500 dark:text-dark-300">{{ t(query.trim() ? 'keys.groupCatalog.noResults' : 'keys.groupCatalog.none') }}</p>
        <ul v-else class="divide-y divide-gray-100 rounded-xl border border-gray-200 dark:divide-dark-600 dark:border-dark-600">
          <li v-for="group in visible" :key="group.id" class="space-y-3 px-3.5 py-3">
            <GroupOptionItem
              :name="group.name" :platform="group.platform" :description="group.description" full-description
              :subscription-type="group.subscription_type" :rate-multiplier="group.rate_multiplier"
              :previous-rate-multiplier="group.previous_rate_multiplier" :rate-multiplier-changed-at="group.rate_multiplier_changed_at"
              :created-at="group.created_at" :user-rate-multiplier="userRates[group.id] ?? null"
              :peak-rate-enabled="group.peak_rate_enabled" :peak-start="group.peak_start" :peak-end="group.peak_end"
              :peak-rate-multiplier="group.peak_rate_multiplier" :show-checkmark="false"
            />
            <dl class="grid grid-cols-2 gap-2.5 border-t border-gray-100 pt-2.5 text-xs dark:border-dark-700 sm:grid-cols-4">
              <div>
                <dt class="text-gray-500 dark:text-dark-300">{{ t('keys.groupCatalog.rpm') }}</dt>
                <dd class="mt-1 font-medium tabular-nums">{{ group.rpm_limit ? t('keys.groupCatalog.perMinute', { value: group.rpm_limit }) : t('keys.groupCatalog.noGroupRpm') }}</dd>
              </div>
              <div v-for="period in periods" :key="period.field">
                <dt class="text-gray-500 dark:text-dark-300">{{ t('keys.groupCatalog.' + period.label) }}</dt>
                <dd class="mt-1 font-medium tabular-nums">{{ limit(group[period.field]) }}</dd>
              </div>
            </dl>
            <ul v-if="group.is_exclusive || group.claude_code_only || group.max_reasoning_effort" class="flex flex-wrap gap-1.5 text-xs">
              <li v-if="group.is_exclusive" class="badge badge-gray">{{ t('keys.groupCatalog.exclusive') }}</li>
              <li v-if="group.claude_code_only" class="badge badge-gray">{{ t(group.allow_claude_desktop ? 'keys.groupCatalog.claudeCodeAndDesktop' : 'keys.groupCatalog.claudeCodeOnly') }}</li>
              <li v-if="group.max_reasoning_effort" class="badge badge-gray">{{ t('keys.groupCatalog.reasoningCap', { value: group.max_reasoning_effort }) }}</li>
            </ul>
          </li>
        </ul>
      </template>
    </div>
  </WorkspaceDialog>
</template>
