<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntTag from 'ant-design-vue/es/tag'
import type { AuditLog } from '@/api/admin'

defineProps<{ entry: AuditLog; action: string; time: string; authMethod: string; statusColor: string }>()
const { t } = useI18n()

function prettyBody(body: string) {
  try { return JSON.stringify(JSON.parse(body), null, 2) }
  catch { return body }
}
</script>

<template>
  <div class="ops-field-stack">
    <div class="ops-tile ops-field-stack">
      <div class="ops-row">
        <AntTag :color="statusColor">{{ entry.status_code }} {{ t(entry.status_code < 400 ? 'admin.audit.filters.resultSuccess' : 'admin.audit.filters.resultFailure') }}</AntTag>
        <span class="ops-wrap" :title="entry.action">{{ action }}</span>
      </div>
      <div class="ops-row">
        <AntTag>{{ entry.method }}</AntTag>
        <span class="ops-wrap">{{ entry.path }}</span>
      </div>
      <div class="ops-row ops-caption">
        <span>{{ time }}</span>
        <span>{{ t('admin.audit.detail.latency') }} {{ entry.latency_ms }} ms</span>
        <span v-if="entry.request_id" class="ops-wrap">{{ t('admin.audit.detail.requestId') }} {{ entry.request_id }}</span>
      </div>
    </div>

    <dl class="ops-audit-detail-grid">
      <div><dt>{{ t('admin.audit.columns.actor') }}</dt><dd>{{ entry.actor_email || '—' }}</dd><dd v-if="entry.actor_role" class="ops-caption">{{ entry.actor_role }}</dd></div>
      <div><dt>{{ t('admin.audit.filters.authMethod') }}</dt><dd>{{ authMethod || '—' }}</dd><dd v-if="entry.credential_masked" class="ops-caption">{{ entry.credential_masked }}</dd></div>
      <div><dt>{{ t('admin.audit.columns.clientIp') }}</dt><dd>{{ entry.client_ip || '—' }}</dd></div>
    </dl>
    <section>
      <h4>{{ t('admin.audit.detail.userAgent') }}</h4>
      <p class="ops-tile ops-wrap">{{ entry.user_agent || '—' }}</p>
    </section>
    <section v-if="entry.request_body">
      <h4>{{ t('admin.audit.detail.requestBody') }}</h4>
      <pre class="ops-audit-payload ops-tile">{{ prettyBody(entry.request_body) }}</pre>
    </section>
    <section v-if="entry.extra && Object.keys(entry.extra).length">
      <h4>{{ t('admin.audit.detail.extra') }}</h4>
      <pre class="ops-audit-payload ops-tile">{{ JSON.stringify(entry.extra, null, 2) }}</pre>
    </section>
  </div>
</template>

<style scoped>
.ops-audit-detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr));
  gap: 12px;
  margin: 0;
  padding-block: 0 10px;
  border-bottom: 1px solid var(--ikun-line);
}
.ops-audit-detail-grid dt { color: var(--ikun-muted); font-size: 12px; }
.ops-audit-detail-grid dd { margin: 3px 0 0; overflow-wrap: anywhere; }
h4 { margin-bottom: 6px; }
.ops-audit-payload { max-height: 320px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
