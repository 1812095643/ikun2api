<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntProgress from 'ant-design-vue/es/progress'
import { subscriptionMoney as money, subscriptionTime as time } from '@/api/universalSubscriptions'

const props = defineProps<{ label: string; used: number; limit: number | null; resetAt?: string; expiresAt?: string }>()
const { t } = useI18n()
const percent = computed(() => props.limit ? Math.min(100, Math.max(0, props.used / props.limit * 100)) : 0)
const endsAtReset = computed(() => !!props.resetAt && !!props.expiresAt && Date.parse(props.resetAt) >= Date.parse(props.expiresAt))
</script>

<template>
  <div class="quota-meter">
    <div class="quota-meter-values">
      <span>{{ label }}</span>
      <strong>${{ money(used) }} / {{ limit == null ? t('userSubscriptions.unlimited') : '$' + money(limit) }}</strong>
    </div>
    <AntProgress v-if="limit" :percent="percent" :show-info="false" :stroke-width="5" :status="percent >= 100 ? 'exception' : 'normal'" :aria-label="label" />
    <p v-if="resetAt && limit" class="quota-meter-reset">{{ t(endsAtReset ? 'userSubscriptions.endsAt' : 'userSubscriptions.resetsAt', { time: time(resetAt) }) }}</p>
  </div>
</template>

<style scoped>
.quota-meter { min-width: 0; }
.quota-meter-values { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; gap: 2px 6px; color: var(--ikun-muted); font-size: 12px; }
.quota-meter-values strong { color: var(--ikun-text); font-size: 12px; font-weight: 500; font-variant-numeric: tabular-nums; }
.quota-meter-reset { margin: 0; color: var(--ikun-muted); font-size: 11px; }
</style>
