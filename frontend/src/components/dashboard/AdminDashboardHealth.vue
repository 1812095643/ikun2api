<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import {
  CheckCircleOutlined, CloseCircleOutlined, CloudServerOutlined, CustomerServiceOutlined,
  DashboardOutlined, TeamOutlined, ThunderboltOutlined,
} from '@ant-design/icons-vue'
import type { DashboardStats } from '@/types'
import { formatNumberLocaleString as formatNumber } from '@/utils/format'

const props = defineProps<{ stats: DashboardStats; unreadTickets: number | null }>()
const { t } = useI18n()
const headingId = useId()

const statuses = computed(() => [
  { key: 'ok', value: props.stats.normal_accounts, tone: 'ok', icon: CheckCircleOutlined },
  { key: 'err', value: props.stats.error_accounts, tone: 'critical', icon: CloseCircleOutlined },
  { key: 'rateLimited', value: props.stats.ratelimit_accounts, tone: 'warning', icon: DashboardOutlined },
  { key: 'overloaded', value: props.stats.overload_accounts, tone: 'warning', icon: ThunderboltOutlined },
])
</script>

<template>
  <section class="dash-panel dash-health" :aria-labelledby="headingId">
    <header class="dash-panel-head dash-health-head">
      <h3 :id="headingId">{{ t('admin.dashboard.accountHealth') }}</h3>
      <span class="dash-health-total">
        <CloudServerOutlined aria-hidden="true" />
        {{ t('admin.dashboard.accountCount', { count: formatNumber(stats.total_accounts) }) }}
      </span>
    </header>
    <dl class="dash-health-states">
      <div v-for="status in statuses" :key="status.key" class="dash-health-row"
        :class="status.value > 0 ? `is-${status.tone}` : 'is-zero'">
        <dt>
          <span class="dash-health-glyph"><component :is="status.icon" aria-hidden="true" /></span>
          <span>{{ t(`admin.dashboard.${status.key}`) }}</span>
        </dt>
        <dd>{{ formatNumber(status.value) }}</dd>
      </div>
    </dl>
    <div class="dash-health-foot">
      <RouterLink :to="{ name: 'WorkspaceAdminTickets' }" class="dash-health-shortcut">
        <span class="dash-health-caption"><CustomerServiceOutlined aria-hidden="true" />{{ t('admin.dashboard.unreadTickets') }}</span>
        <span class="dash-health-value" :class="{ 'is-unread': unreadTickets !== null && unreadTickets > 0 }">
          {{ unreadTickets === null ? '—' : formatNumber(unreadTickets) }}
        </span>
      </RouterLink>
      <RouterLink :to="{ name: 'AdminUsers' }" class="dash-health-shortcut">
        <span class="dash-health-caption"><TeamOutlined aria-hidden="true" />{{ t('admin.dashboard.totalUsers') }}</span>
        <span class="dash-health-value">
          {{ formatNumber(stats.total_users) }}
          <span :class="{ 'is-growth': stats.today_new_users > 0 }">{{ t('admin.dashboard.newUsersShort', { count: formatNumber(stats.today_new_users) }) }}</span>
        </span>
      </RouterLink>
    </div>
  </section>
</template>

<style scoped>
.dash-health {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
}
.dash-health-head { min-height: 32px; gap: 6px 10px; }
.dash-health-total {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  border-radius: 5px;
  background: var(--dash-fill);
  color: var(--dash-muted);
  font-size: 12px;
  line-height: 16px;
  font-variant-numeric: tabular-nums;
}
.dash-health-total .anticon { flex: none; }
.dash-health-states {
  display: grid;
  flex: 1;
  grid-auto-rows: minmax(39px, auto);
  margin: 0;
}
.dash-health-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  padding: 4px 8px 4px 2px;
}
.dash-health-row + .dash-health-row { border-block-start: 1px solid var(--dash-border); }
.dash-health-row dt { display: flex; min-width: 0; align-items: center; gap: 9px; font-size: 13px; font-weight: 550; }
.dash-health-glyph {
  display: grid;
  flex: none;
  width: 26px;
  height: 26px;
  place-items: center;
  border-radius: 7px;
  background: color-mix(in srgb, var(--health-tone, var(--dash-muted)) 10%, var(--dash-panel));
  color: var(--health-tone, var(--dash-muted));
  font-size: 14px;
}
.dash-health dd { margin: 0; font-variant-numeric: tabular-nums; }
.dash-health-row dd { color: var(--health-tone, var(--dash-text)); font-size: 18px; font-weight: 500; text-align: end; }
.dash-health-row.is-ok { --health-tone: var(--dash-positive); }
.dash-health-row.is-critical { --health-tone: var(--dash-critical); }
.dash-health-row.is-warning { --health-tone: var(--dash-warning); }
.dash-health-row.is-zero dd { color: var(--dash-muted); }
.dash-health-foot {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-radius: 6px;
  background: var(--dash-fill);
}
.dash-health-shortcut {
  display: grid;
  min-width: 0;
  align-content: start;
  gap: 2px;
  padding: 8px 10px;
  color: var(--dash-text);
  transition: background-color var(--ikun-color-duration, 150ms) ease;
}
.dash-health-shortcut:first-child { border-start-start-radius: 6px; border-end-start-radius: 6px; }
.dash-health-shortcut + .dash-health-shortcut { border-inline-start: 1px solid var(--dash-border); border-start-end-radius: 6px; border-end-end-radius: 6px; }
.dash-health-shortcut:hover { background: var(--dash-accent-fill); }
.dash-health-shortcut:hover .dash-health-caption { color: var(--dash-accent); }
.dash-health-shortcut:focus-visible { outline: 2px solid var(--dash-accent); outline-offset: -2px; }
.dash-health-caption { display: flex; align-items: center; gap: 6px; color: var(--dash-muted); font-size: 11px; }
.dash-health-caption .anticon { flex: none; font-size: 12px; }
.dash-health-value { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 4px; font-size: 16px; font-weight: 500; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.dash-health-value span { color: var(--dash-muted); font-size: 11px; font-weight: 400; }
.dash-health-value .is-growth { color: var(--dash-positive); }
.dash-health-value.is-unread { color: var(--dash-warning); }
</style>
