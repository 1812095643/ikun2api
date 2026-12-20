<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { EllipsisOutlined, EditOutlined, ProfileOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntEmpty from 'ant-design-vue/es/empty'
import AntMenu, { MenuItem } from 'ant-design-vue/es/menu'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import AntTag from 'ant-design-vue/es/tag'
import { subscriptionMoney as money, subscriptionTime as time, type UniversalSubscription } from '@/api/universalSubscriptions'

defineProps<{ items: UniversalSubscription[]; loading: boolean; filtered?: boolean; unavailable?: boolean }>()
const emit = defineEmits<{
  records: [row: UniversalSubscription]; edit: [row: UniversalSubscription]
  status: [row: UniversalSubscription, status: 'active' | 'suspended' | 'revoked']; reset: []
}>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const statusColors: Record<UniversalSubscription['status'], string> = {
  active: 'success', scheduled: 'processing', expired: 'default', suspended: 'warning', revoked: 'error',
}
const columns = computed<ColumnsType<UniversalSubscription>>(() => [
  { key: 'user', title: t('admin.subscriptions.columns.user'), width: 186 },
  { key: 'name', title: tr('plan'), width: 147 },
  { key: 'remaining', title: tr('balance'), width: 142 },
  { key: 'periods', title: tr('periodUsage'), width: 124 },
  { key: 'dates', title: t('payment.admin.validity'), width: 163 },
  { key: 'status', title: t('common.status'), width: 86 },
  { key: 'actions', title: t('common.actions'), width: 128, align: 'right' },
])
const editable = (row: UniversalSubscription) => row.status !== 'revoked' && row.status !== 'expired'
const quota = (limit: number | null) => limit ? money(limit) : tr('noLimit')
</script>

<template>
  <AntTable row-key="id" size="small" :columns="columns" :data-source="items" :loading="loading" :pagination="false" :scroll="{ x: 976 }">
    <template #emptyText>
      <AntEmpty :description="tr(unavailable ? 'subscriptionsUnavailable' : filtered ? 'noMatches' : 'noSubscriptions')">
        <AntButton v-if="filtered && !unavailable" @click="emit('reset')">{{ tr('clearFilters') }}</AntButton>
      </AntEmpty>
    </template>
    <template #bodyCell="{ column, record }">
      <template v-if="column.key === 'user'">
        <RouterLink :to="{ path: '/admin/usage', query: { user_id: record.user_id } }" class="subscription-primary">
          {{ record.user_email || record.user_name || '#' + record.user_id }}
        </RouterLink>
        <span v-if="record.user_email || record.user_name" class="subscription-meta">#{{ record.user_id }}<template v-if="record.user_email && record.user_name"> · {{ record.user_name }}</template></span>
      </template>
      <template v-else-if="column.key === 'name'">
        <span class="subscription-primary">{{ record.name }}</span>
        <span class="subscription-meta">{{ record.order_id ? t('admin.subscriptions.workspace.fromOrder', { id: record.order_id }) : tr('fromGrant') }}</span>
      </template>
      <template v-else-if="column.key === 'remaining'">
        <span v-if="record.total_credit_usd != null" class="subscription-number">{{ money(record.remaining_usd) }} / {{ money(record.total_credit_usd) }}</span>
        <span v-else>{{ tr('noLimit') }}</span>
        <small class="subscription-meta"> USD</small>
        <div class="subscription-meta">{{ t('admin.subscriptions.workspace.used', { value: money(record.total_used_usd) }) }}<template v-if="record.held_usd"> · {{ t('admin.subscriptions.workspace.held', { value: money(record.held_usd) }) }}</template></div>
      </template>
      <div v-else-if="column.key === 'periods'" class="subscription-meta subscription-periods">
        <span>{{ tr('day') }} {{ money(record.daily_used_usd) }} / {{ quota(record.daily_limit_usd) }}</span>
        <span>{{ tr('week') }} {{ money(record.weekly_used_usd) }} / {{ quota(record.weekly_limit_usd) }}</span>
        <span>{{ tr('month') }} {{ money(record.monthly_used_usd) }} / {{ quota(record.monthly_limit_usd) }}</span>
      </div>
      <template v-else-if="column.key === 'dates'">
        <div class="subscription-meta subscription-number">{{ time(record.starts_at) }}</div>
        <div class="subscription-number">{{ time(record.expires_at) }}</div>
      </template>
      <AntTag v-else-if="column.key === 'status'" :color="statusColors[record.status as UniversalSubscription['status']]">{{ tr('status.' + record.status) }}</AntTag>
      <div v-else-if="column.key === 'actions'" class="subscription-row-actions">
        <AntButton type="text" @click="emit('records', record as UniversalSubscription)"><ProfileOutlined />{{ tr('records') }}</AntButton>
        <AntButton v-if="editable(record as UniversalSubscription)" type="text" @click="emit('edit', record as UniversalSubscription)"><EditOutlined />{{ tr('adjustShort') }}</AntButton>
        <AntDropdown v-if="editable(record as UniversalSubscription)" :trigger="['click']">
          <AntButton type="text"><EllipsisOutlined />{{ t('common.more') }}</AntButton>
          <template #overlay>
            <AntMenu>
              <MenuItem v-if="record.status === 'suspended'" key="resume" @click="emit('status', record as UniversalSubscription, 'active')">{{ tr('change.active.title') }}</MenuItem>
              <MenuItem v-else key="suspend" @click="emit('status', record as UniversalSubscription, 'suspended')">{{ tr('change.suspended.title') }}</MenuItem>
              <MenuItem key="revoke" danger @click="emit('status', record as UniversalSubscription, 'revoked')">{{ tr('change.revoked.title') }}</MenuItem>
            </AntMenu>
          </template>
        </AntDropdown>
      </div>
    </template>
  </AntTable>
</template>
