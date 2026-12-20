<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { GiftOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntPagination from 'ant-design-vue/es/pagination'
import AntSelect from 'ant-design-vue/es/select'
import { Textarea as TextArea } from 'ant-design-vue/es/input'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import SubscriptionUserSelect from './SubscriptionUserSelect.vue'
import UniversalSubscriptionTable from './UniversalSubscriptionTable.vue'
import UniversalSubscriptionRecordsDrawer from './UniversalSubscriptionRecordsDrawer.vue'
import UniversalSubscriptionAdjustDialog from './UniversalSubscriptionAdjustDialog.vue'
import { UNIVERSAL_SUBSCRIPTION_PAGE_SIZE, useUniversalSubscriptions } from '@/composables/useUniversalSubscriptions'
import { useAppStore } from '@/stores/app'
import { universalSubscriptionsAPI, universalError, type UniversalSubscription, type UniversalSubscriptionFilters } from '@/api/universalSubscriptions'
import type { SubscriptionPlan } from '@/types/payment'

const props = defineProps<{ filters: UniversalSubscriptionFilters; plans: SubscriptionPlan[]; plansLoading?: boolean; revision: number }>()
const emit = defineEmits<{ filters: [filters: UniversalSubscriptionFilters]; grant: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const { items, loading, total, page, error, refresh } = useUniversalSubscriptions(true, () => props.filters)
const editRow = shallowRef<UniversalSubscription>()
const recordsRow = shallowRef<UniversalSubscription>()
type TargetStatus = 'active' | 'suspended' | 'revoked'
const statusChange = shallowRef<{ row: UniversalSubscription; status: TargetStatus }>()
const reason = shallowRef('')
const busy = shallowRef(false)
const actionError = shallowRef('')
const statuses = ['active', 'scheduled', 'expired', 'suspended', 'revoked'] as const
const statusOptions = computed(() => statuses.map(value => ({ value, label: tr('status.' + value) })))
const planOptions = computed(() => {
  const options = props.plans.map(plan => ({ value: plan.id, label: plan.name }))
  const selected = props.filters.plan_id
  if (selected && !options.some(plan => plan.value === selected)) options.push({ value: selected, label: '#' + selected })
  return options
})
const filtered = computed(() => Object.values(props.filters).some(value => value != null))
const statusTitle = computed(() => statusChange.value ? tr('change.' + statusChange.value.status + '.title') : '')
const statusHint = computed(() => statusChange.value ? tr('change.' + statusChange.value.status + '.hint') : '')

function showStatus(row: UniversalSubscription, status: TargetStatus) {
  statusChange.value = { row, status }
  reason.value = ''
  actionError.value = ''
}

async function applyStatus() {
  if (!statusChange.value || !reason.value.trim() || busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    await universalSubscriptionsAPI.status(statusChange.value.row, statusChange.value.status, reason.value.trim())
    statusChange.value = undefined
    app.showSuccess(tr('statusSaved'))
    await refreshPage()
  } catch (err) {
    actionError.value = universalError(err, tr('tryAgain'))
  } finally {
    busy.value = false
  }
}

async function refreshPage() {
  await refresh()
  const lastPage = Math.max(1, Math.ceil(total.value / UNIVERSAL_SUBSCRIPTION_PAGE_SIZE))
  if (!loading.value && !error.value && page.value > lastPage) {
    page.value = lastPage
    await refresh()
  }
}

function changePage(value: number) {
  page.value = value
  void refresh()
}

watch([() => props.filters.user_id, () => props.filters.plan_id, () => props.filters.status, () => props.revision], () => {
  page.value = 1
  void refresh()
}, { immediate: true })
</script>

<template>
  <div>
    <header class="subscription-toolbar">
      <div class="subscription-filters">
        <SubscriptionUserSelect :value="filters.user_id" include-deleted @update:value="emit('filters', { ...filters, user_id: $event })" />
        <AntSelect
          :value="filters.plan_id" :options="planOptions" :loading="plansLoading" :aria-label="tr('allPlans')" :placeholder="tr('allPlans')"
          show-search allow-clear option-filter-prop="label" style="width: 155px"
          @change="emit('filters', { ...filters, plan_id: $event as number | undefined })"
        />
        <AntSelect
          :value="filters.status" :options="statusOptions" :aria-label="t('admin.subscriptions.allStatus')" :placeholder="t('admin.subscriptions.allStatus')"
          allow-clear style="min-width: 106px"
          @change="emit('filters', { ...filters, status: $event as UniversalSubscription['status'] | undefined })"
        />
      </div>
      <div class="subscription-toolbar-actions">
        <AntButton :loading="loading" @click="refreshPage"><template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}</AntButton>
        <AntButton type="primary" @click="emit('grant')"><template #icon><GiftOutlined /></template>{{ tr('grant') }}</AntButton>
      </div>
    </header>

    <AntAlert v-if="error" class="subscription-list-alert" type="error" show-icon :message="error" />
    <UniversalSubscriptionTable
      :items="error ? [] : items" :loading="loading" :filtered="filtered" :unavailable="Boolean(error)"
      @records="recordsRow = $event" @edit="editRow = $event" @status="showStatus" @reset="emit('filters', {})"
    />
    <div v-if="total && !error" class="subscription-pagination">
      <AntPagination :total="total" :current="page" :page-size="UNIVERSAL_SUBSCRIPTION_PAGE_SIZE" :show-size-changer="false"
        :show-total="count => t('admin.subscriptions.workspace.count', { count })" size="small" :disabled="loading" @change="changePage" />
    </div>

    <UniversalSubscriptionAdjustDialog v-if="editRow" :row="editRow" @close="editRow = undefined" @saved="refreshPage" />
    <UniversalSubscriptionRecordsDrawer v-if="recordsRow" :row="recordsRow" @close="recordsRow = undefined" @changed="refreshPage" />

    <BusinessDrawer :open="!!statusChange" :title="statusTitle" :width="460" :busy="busy" @close="statusChange = undefined">
      <form v-if="statusChange" id="subscription-status-form" class="subscription-form" @submit.prevent="applyStatus">
        <div>
          <span class="subscription-primary">{{ statusChange.row.name }}</span>
          <span class="subscription-meta">{{ statusChange.row.user_email || statusChange.row.user_name || '#' + statusChange.row.user_id }}</span>
        </div>
        <AntAlert :type="statusChange.status === 'revoked' ? 'warning' : 'info'" show-icon :message="statusHint" />
        <label for="subscription-status-reason" class="subscription-field">
          <span>{{ tr('reason') }}</span>
          <TextArea id="subscription-status-reason" v-model:value="reason" :rows="3" :maxlength="4000" :disabled="busy" />
        </label>
        <AntAlert v-if="actionError" type="error" show-icon :message="actionError" />
      </form>
      <template #footer>
        <AntButton :disabled="busy" @click="statusChange = undefined">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="subscription-status-form" :danger="statusChange?.status === 'revoked'"
          :loading="busy" :disabled="!reason.trim()">{{ statusTitle }}</AntButton>
      </template>
    </BusinessDrawer>
  </div>
</template>
