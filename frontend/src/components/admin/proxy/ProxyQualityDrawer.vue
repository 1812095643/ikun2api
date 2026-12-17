<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntTable from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import type { Proxy, ProxyQualityCheckResult } from '@/types'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ proxy: Proxy; result: ProxyQualityCheckResult }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const location = computed(() => [props.result.country, props.result.region, props.result.city].filter(Boolean).join(' · '))
const columns = computed(() => [
  { key: 'target', title: t('admin.proxies.qualityTableTarget'), width: 128 },
  { key: 'status', title: t('admin.proxies.qualityTableStatus'), width: 92 },
  { key: 'http_status', title: 'HTTP', width: 72 },
  { key: 'latency', title: t('admin.proxies.qualityTableLatency'), width: 92 },
  { key: 'message', title: t('admin.proxies.qualityTableMessage') }
])
const targets: Record<string, string> = {
  openai: 'OpenAI', anthropic: 'Anthropic', gemini: 'Gemini', grok: 'Grok', kimi: 'Kimi',
  zhipu: 'Zhipu GLM', deepseek: 'DeepSeek', minimax: 'MiniMax', qwen: 'Qwen'
}
const statuses = computed<Record<string, string>>(() => ({
  pass: t('admin.proxies.qualityStatusPass'), warn: t('admin.proxies.qualityStatusWarn'),
  challenge: t('admin.proxies.qualityStatusChallenge'), fail: t('admin.proxies.qualityStatusFail')
}))
</script>

<template>
  <AccountDrawer :show="true" width="wide" :title="t('admin.proxies.qualityReportTitle')" @close="$emit('close')">
    <div class="quality-report">
      <header>
        <div><strong>{{ proxy.name }}</strong><p>{{ result.summary }}</p></div>
        <div class="score"><strong>{{ result.score }}</strong>{{ t('admin.proxies.qualityGrade', { grade: result.grade }) }}</div>
      </header>
      <dl>
        <div><dt>{{ t('admin.proxies.qualityExitIP') }}</dt><dd>{{ result.exit_ip || '—' }}</dd></div>
        <div><dt>{{ t('admin.proxies.qualityCountry') }}</dt><dd>{{ location || '—' }}</dd></div>
        <div><dt>{{ t('admin.proxies.qualityBaseLatency') }}</dt><dd>{{ result.base_latency_ms != null ? `${result.base_latency_ms} ms` : '—' }}</dd></div>
        <div><dt>{{ t('admin.proxies.qualityCheckedAt') }}</dt><dd>{{ formatDateTime(new Date(result.checked_at * 1000)) }}</dd></div>
      </dl>
      <AntTable size="small" row-key="target" :columns="columns" :data-source="result.items" :pagination="false" table-layout="fixed" :scroll="{ x: 600 }">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'target'">{{ record.target === 'base_connectivity' ? t('admin.proxies.qualityTargetBase') : targets[record.target] || record.target }}</template>
          <AntTag v-else-if="column.key === 'status'" :color="record.status === 'pass' ? 'success' : record.status === 'warn' ? 'warning' : 'error'">
            {{ statuses[record.status] || record.status }}
          </AntTag>
          <template v-else-if="column.key === 'http_status'">{{ record.http_status ?? '—' }}</template>
          <template v-else-if="column.key === 'latency'">{{ record.latency_ms != null ? `${record.latency_ms} ms` : '—' }}</template>
          <template v-else>{{ record.message || '—' }}<p v-if="record.cf_ray">cf-ray · {{ record.cf_ray }}</p></template>
        </template>
      </AntTable>
    </div>
    <template #footer><AntButton @click="$emit('close')">{{ t('common.close') }}</AntButton></template>
  </AccountDrawer>
</template>

<style scoped>
.quality-report { font-variant-numeric: tabular-nums; }
header { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.score { flex: none; text-align: end; }
.score strong { display: block; font-size: 24px; }
dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; border-top: 1px solid var(--ikun-line); margin: 16px 0; padding-top: 12px; }
p, dt { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
dd, p { margin: 0; }
.quality-report :deep(td) { overflow-wrap: anywhere; }
</style>
