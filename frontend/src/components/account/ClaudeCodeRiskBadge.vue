<template>
  <span v-if="risk" class="inline-flex flex-col items-start gap-1" :title="details" :aria-label="details" tabindex="0">
    <span v-if="risk.flagged" class="badge badge-danger cursor-help text-xs">{{ t('admin.accounts.claudeCodeFlags.marked') }}</span>
    <span v-else-if="risk.checkedAt || risk.status === 'ok'" class="badge badge-success cursor-help text-xs">{{ t('admin.accounts.claudeCodeFlags.riskNormal') }}</span>
    <span v-if="risk.status === 'failed'" class="text-[11px] text-amber-600 dark:text-amber-400">{{ t('admin.accounts.claudeCodeFlags.checkFailed') }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ account: Account }>()
const { t } = useI18n()
const risk = computed(() => {
  if (props.account.platform !== 'anthropic' || props.account.type !== 'oauth' || props.account.parent_account_id != null) return null
  const value = props.account.extra?.claude_code_risk
  if (!value || typeof value !== 'object' || Array.isArray(value)) return null
  const snapshot = value as Record<string, unknown>
  if (snapshot.status !== 'ok' && snapshot.status !== 'failed') return null
  return {
    status: snapshot.status,
    flagged: snapshot.flagged === true,
    matched: Array.isArray(snapshot.matched_flags) ? snapshot.matched_flags.filter((flag): flag is string => typeof flag === 'string') : [],
    checkedAt: typeof snapshot.checked_at === 'string' ? snapshot.checked_at : '',
    lastAttemptAt: typeof snapshot.last_attempt_at === 'string' ? snapshot.last_attempt_at : '',
    nextCheckAt: typeof snapshot.next_check_at === 'string' ? snapshot.next_check_at : ''
  }
})
const details = computed(() => {
  if (!risk.value) return ''
  const value = risk.value
  const lines = [t('admin.accounts.claudeCodeFlags.riskNotice')]
  if (value.matched.length) lines.push(t('admin.accounts.claudeCodeFlags.riskMatches', { flags: value.matched.join(', ') }))
  if (value.checkedAt) lines.push(t('admin.accounts.claudeCodeFlags.lastSuccess', { time: formatDateTime(value.checkedAt) }))
  if (value.lastAttemptAt) lines.push(t('admin.accounts.claudeCodeFlags.lastAttempt', { time: formatDateTime(value.lastAttemptAt) }))
  if (value.nextCheckAt && props.account.extra?.claude_code_monitor_enabled === true) lines.push(t('admin.accounts.claudeCodeFlags.nextCheck', { time: formatDateTime(value.nextCheckAt) }))
  if (value.status === 'failed') lines.push(t('admin.accounts.claudeCodeFlags.failedPreserved'))
  return lines.join('\n')
})
</script>
