<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { DeleteOutlined, EditOutlined, ProfileOutlined, GiftOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI, type AdminPaymentConfig } from '@/api/admin/payment'
import { universalError, subscriptionMoney } from '@/api/universalSubscriptions'
import type { SubscriptionPlan } from '@/types/payment'
import { currencySymbol } from '@/components/payment/currency'
import PlanEditDialog from './PlanEditDialog.vue'

const props = defineProps<{ plans: SubscriptionPlan[]; loading?: boolean; error?: string }>()
const emit = defineEmits<{ refresh: []; grant: [id: number]; subscriptions: [id: number] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const editorOpen = shallowRef(false)
const editingPlan = shallowRef<SubscriptionPlan | null>(null)
const paymentConfig = shallowRef<AdminPaymentConfig | null>(null)
const mutating = ref(new Set<number>())
const saleFilter = shallowRef<'all' | 'listed' | 'unlisted'>('all')

const saleOptions = computed(() => [
  { value: 'all', label: tr('allSale') }, { value: 'listed', label: tr('listed') }, { value: 'unlisted', label: tr('unlisted') },
])
const visiblePlans = computed(() => props.plans.filter(plan => saleFilter.value === 'all' || plan.for_sale === (saleFilter.value === 'listed')))
const columns = computed<ColumnsType<SubscriptionPlan>>(() => [
  { key: 'name', title: t('payment.admin.planName'), width: 190 },
  { key: 'price', title: tr('salePrice'), width: 125 },
  { key: 'quota', title: tr('quota'), width: 235 },
  { key: 'validity', title: t('payment.admin.validity'), width: 84 },
  { key: 'for_sale', title: t('payment.admin.forSale'), width: 112 },
  { key: 'actions', title: t('common.actions'), width: 192, align: 'right' },
])

const formattedPrice = (value: number, currency?: string) =>
  currencySymbol(currency || 'USD') + Number(value).toFixed(2)
const limit = (value?: number | null) => value ? subscriptionMoney(value) : tr('noLimit')

async function openPlan(plan: SubscriptionPlan | null) {
  editingPlan.value = plan
  editorOpen.value = true
  if (paymentConfig.value) return
  try { paymentConfig.value = (await adminPaymentAPI.getConfig()).data } catch { /* 价格预览不可用不阻止保存。 */ }
}

function afterSave() {
  saleFilter.value = 'all'
  emit('refresh')
}

async function mutate(plan: SubscriptionPlan, remove = false) {
  if (mutating.value.has(plan.id) || props.loading) return
  mutating.value.add(plan.id)
  try {
    if (remove) {
      await adminPaymentAPI.deletePlan(plan.id)
      app.showSuccess(t('common.deleted'))
    } else {
      await adminPaymentAPI.updatePlan(plan.id, { for_sale: !plan.for_sale })
      app.showSuccess(tr(plan.for_sale ? 'unlisted' : 'listed'))
    }
    emit('refresh')
  } catch (error) {
    app.showError(universalError(error, tr('tryAgain')))
  } finally {
    mutating.value.delete(plan.id)
  }
}
</script>

<template>
  <div>
    <header class="subscription-toolbar">
      <AntSelect v-model:value="saleFilter" :options="saleOptions" :aria-label="t('payment.admin.forSale')" style="min-width: 122px" />
      <div class="subscription-toolbar-actions">
        <AntButton :loading="loading" @click="emit('refresh')"><template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}</AntButton>
        <AntButton type="primary" @click="openPlan(null)"><template #icon><PlusOutlined /></template>{{ t('payment.admin.createPlan') }}</AntButton>
      </div>
    </header>
    <AntAlert v-if="error" type="error" class="subscription-list-alert" show-icon :message="error" />
    <AntTable size="small" row-key="id" :columns="columns" :data-source="visiblePlans" :loading="loading" :pagination="false" :scroll="{ x: 938 }">
      <template #emptyText>
        <AntEmpty :description="tr(error ? 'plansUnavailable' : 'noPlans')">
          <AntButton v-if="!error && saleFilter !== 'all'" @click="saleFilter = 'all'">{{ t('common.clear') }}</AntButton>
        </AntEmpty>
      </template>
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <span class="subscription-primary">{{ record.name }}</span>
          <span class="subscription-meta">#{{ record.id }} · {{ t('payment.admin.sortOrder') }} {{ record.sort_order }}</span>
        </template>
        <template v-else-if="column.key === 'price'">
          <div class="subscription-inline">
            <span class="subscription-number">{{ formattedPrice(record.price, record.currency) }}</span><span v-if="record.currency" class="subscription-meta">{{ record.currency }}</span>
          </div>
          <del v-if="record.original_price" class="subscription-meta subscription-number">{{ formattedPrice(record.original_price, record.currency) }}</del>
        </template>
        <template v-else-if="column.key === 'quota'">
          <span class="subscription-number">{{ limit(record.total_credit_usd) }} <span class="subscription-meta">USD</span></span>
          <div class="subscription-inline subscription-meta">
            <span>{{ tr('day') }} {{ limit(record.daily_limit_usd) }}</span>
            <span>{{ tr('week') }} {{ limit(record.weekly_limit_usd) }}</span>
            <span>{{ tr('month') }} {{ limit(record.monthly_limit_usd) }}</span>
          </div>
        </template>
        <span v-else-if="column.key === 'validity'" class="subscription-number">{{ t('admin.subscriptions.workspace.days', { count: record.validity_days }) }}</span>
        <template v-else-if="column.key === 'for_sale'">
          <div class="subscription-inline">
            <AntSwitch size="small" :checked="record.for_sale" :loading="mutating.has(record.id)" :disabled="loading" :aria-label="record.name + ' · ' + t('payment.admin.forSale')" @change="mutate(record as SubscriptionPlan)" />
            <span class="subscription-meta">{{ tr(record.for_sale ? 'listed' : 'unlisted') }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'actions'">
          <div class="subscription-row-actions">
            <AntButton type="text" @click="emit('subscriptions', record.id)"><ProfileOutlined />{{ tr('viewSubscriptions') }}</AntButton>
            <AntButton type="text" @click="emit('grant', record.id)"><GiftOutlined />{{ tr('grantShort') }}</AntButton>
            <AntButton type="text" @click="openPlan(record as SubscriptionPlan)"><EditOutlined />{{ t('common.edit') }}</AntButton>
            <AntPopconfirm
              :title="t('payment.admin.deletePlan') + '「' + record.name + '」?'" :description="tr('deletePlanHint')"
              :ok-text="t('common.delete')" :cancel-text="t('common.cancel')" :ok-button-props="{ danger: true }"
              placement="left" @confirm="mutate(record as SubscriptionPlan, true)"
            >
              <AntButton type="text" danger :disabled="mutating.has(record.id)"><DeleteOutlined />{{ t('common.delete') }}</AntButton>
            </AntPopconfirm>
          </div>
        </template>
      </template>
    </AntTable>
    <PlanEditDialog :show="editorOpen" :plan="editingPlan" :payment-config="paymentConfig" @close="editorOpen = false" @saved="afterSave" />
  </div>
</template>
