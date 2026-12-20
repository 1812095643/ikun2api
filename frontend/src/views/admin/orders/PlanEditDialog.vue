<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel } from 'ant-design-vue/es/collapse'
import AntInput, { Textarea as TextArea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { formatPaymentAmount } from '@/components/payment/currency'
import { resolvePaymentFeeRate } from '@/utils/paymentFees'
import { useAppStore } from '@/stores/app'
import { adminPaymentAPI, type AdminPaymentConfig } from '@/api/admin/payment'
import { universalError } from '@/api/universalSubscriptions'
import type { SubscriptionPlan } from '@/types/payment'

const props = defineProps<{ show: boolean; plan: SubscriptionPlan | null; paymentConfig?: AdminPaymentConfig | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const submitting = shallowRef(false)
const error = shallowRef('')
const saleDetail = shallowRef<string[]>([])
const form = reactive({
  name: '', description: '', price: undefined as number | undefined, original_price: undefined as number | undefined,
  currency: '', validity_days: 30 as number | undefined, total_credit_usd: 100 as number | undefined,
  daily_limit_usd: undefined as number | undefined, weekly_limit_usd: undefined as number | undefined, monthly_limit_usd: undefined as number | undefined,
  features: '', product_name: '', sort_order: 0 as number | undefined, for_sale: false,
})
const periods = [
  { key: 'daily_limit_usd', label: 'daily' }, { key: 'weekly_limit_usd', label: 'weekly' }, { key: 'monthly_limit_usd', label: 'monthly' },
] as const
const subscriptionCnyPreview = computed(() => {
  const price = Number(form.price) || 0
  const rate = Number(props.paymentConfig?.subscription_usd_to_cny_rate) || 0
  if (price <= 0 || rate <= 0) return null
  const amount = Math.round(price * rate * 100) / 100
  const feeRate = Number(props.paymentConfig?.recharge_fee_rate) || 0
  const paymentTotal = (rate: number) => Math.round((amount + (rate > 0 ? Math.ceil(amount * rate) / 100 : 0)) * 100) / 100
  const methods = ['alipay', 'wxpay'].some(method => props.paymentConfig?.recharge_fee_rates?.[method] != null)
    ? ['alipay', 'wxpay'].map(method => {
      const methodFee = resolvePaymentFeeRate(feeRate, props.paymentConfig?.recharge_fee_rates, method)
      return { method, rate: methodFee, total: formatPaymentAmount(paymentTotal(methodFee), 'CNY') }
    }) : []
  return { amount: formatPaymentAmount(amount, 'CNY'), feeRate, total: formatPaymentAmount(paymentTotal(feeRate), 'CNY'), methods }
})

watch(() => props.show, show => {
  if (!show) return
  const p = props.plan
  error.value = ''
  saleDetail.value = []
  Object.assign(form, {
    name: p?.name ?? '', description: p?.description ?? '', price: p?.price ?? undefined, original_price: p?.original_price ?? undefined,
    currency: p?.currency ?? '', validity_days: p?.validity_days ?? 30, total_credit_usd: p ? p.total_credit_usd ?? undefined : 100,
    daily_limit_usd: p?.daily_limit_usd || undefined, weekly_limit_usd: p?.weekly_limit_usd || undefined, monthly_limit_usd: p?.monthly_limit_usd || undefined,
    features: Array.isArray(p?.features) ? p.features.join('\n') : p?.features ?? '',
    product_name: p?.product_name ?? '', sort_order: p?.sort_order ?? 0, for_sale: p?.for_sale ?? false,
  })
}, { immediate: true })

async function save() {
  if (submitting.value) return
  const { name, price, validity_days: days, total_credit_usd: total } = form
  if (!name.trim() || price == null || price < 0.01 || days == null || !Number.isInteger(days) || days < 1 || days > 36500 || total == null || total <= 0) {
    error.value = tr('checkPlan')
    return
  }
  submitting.value = true
  error.value = ''
  try {
    const data = {
      ...form, name: name.trim(), price, validity_days: days, total_credit_usd: total, currency: form.currency.trim(),
      original_price: form.original_price ?? 0, sort_order: form.sort_order ?? 0,
      daily_limit_usd: form.daily_limit_usd ?? 0, weekly_limit_usd: form.weekly_limit_usd ?? 0, monthly_limit_usd: form.monthly_limit_usd ?? 0,
      validity_unit: 'day', plan_type: 'universal_credit' as const,
    }
    if (props.plan) await adminPaymentAPI.updatePlan(props.plan.id, data)
    else await adminPaymentAPI.createPlan(data)
    app.showSuccess(tr('planSaved'))
    emit('saved')
    emit('close')
  } catch (err) {
    error.value = universalError(err, tr('tryAgain'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BusinessDrawer :open="show" :title="t(plan ? 'payment.admin.editPlan' : 'payment.admin.createPlan')" :width="640" :busy="submitting" @close="emit('close')">
    <form id="universal-plan-form" class="subscription-form" @submit.prevent="save">
      <section class="subscription-form-section">
        <label for="plan-name" class="subscription-field">
          <span>{{ t('payment.admin.planName') }}</span>
          <AntInput id="plan-name" v-model:value="form.name" :maxlength="100" :disabled="submitting" :placeholder="tr('planNameExample')" />
        </label>
        <div class="subscription-form-grid">
          <label for="plan-price"><span>{{ tr('salePrice') }}</span><AntInputNumber id="plan-price" v-model:value="form.price" :min="0.01" :max="1e9" :step="0.01" :disabled="submitting" /></label>
          <label for="plan-validity"><span>{{ tr('validityDays') }}</span><AntInputNumber id="plan-validity" v-model:value="form.validity_days" :min="1" :max="36500" :precision="0" :disabled="submitting" /></label>
        </div>
        <div class="subscription-inline">
          <AntSwitch id="plan-sale" v-model:checked="form.for_sale" :disabled="submitting" :aria-label="t('payment.admin.forSale')" />
          <label for="plan-sale">{{ tr(form.for_sale ? 'listed' : 'unlisted') }}</label>
          <span class="subscription-meta">{{ tr('saleHint') }}</span>
        </div>
        <AntAlert v-if="subscriptionCnyPreview" type="info" show-icon>
          <template #message>{{ t('payment.admin.subscriptionCnyPayPreview', { amount: subscriptionCnyPreview.amount }) }}</template>
          <template v-if="subscriptionCnyPreview.methods.length || subscriptionCnyPreview.feeRate > 0" #description>
            <div v-for="method in subscriptionCnyPreview.methods" :key="method.method">{{ t('payment.methods.' + method.method) }} · {{ method.rate }}% · {{ method.total }}</div>
            <div v-if="!subscriptionCnyPreview.methods.length">{{ t('payment.admin.subscriptionCnyPayPreviewWithFee', { feeRate: subscriptionCnyPreview.feeRate, total: subscriptionCnyPreview.total }) }}</div>
          </template>
        </AntAlert>
      </section>

      <section class="subscription-form-section">
        <h3 class="subscription-form-title">{{ tr('quota') }} <small class="subscription-meta">USD</small></h3>
        <div class="subscription-form-grid">
          <label for="plan-total"><span>{{ tr('totalCredit') }}</span><AntInputNumber id="plan-total" v-model:value="form.total_credit_usd" :min="0.00000001" :step="0.01" :disabled="submitting" /></label>
          <label v-for="period in periods" :key="period.key" :for="period.key">
            <span>{{ tr(period.label) }}</span>
            <AntInputNumber :id="period.key" v-model:value="form[period.key]" :min="0" :step="0.01" :disabled="submitting" :placeholder="tr('noLimit')" />
          </label>
        </div>
        <p class="subscription-meta">{{ tr('quotaHint') }}</p>
      </section>

      <AntCollapse v-model:active-key="saleDetail">
        <CollapsePanel key="sale-details" :header="tr('saleDetails')">
          <div class="subscription-form-grid">
            <label for="plan-currency"><span>{{ t('payment.admin.currency') }}</span><AntInput id="plan-currency" v-model:value="form.currency" :maxlength="3" placeholder="USD / CNY" :disabled="submitting" /></label>
            <label for="plan-original"><span>{{ t('payment.admin.originalPrice') }}</span><AntInputNumber id="plan-original" v-model:value="form.original_price" :min="0" :step="0.01" :disabled="submitting" /></label>
            <label for="plan-product"><span>{{ tr('productName') }}</span><AntInput id="plan-product" v-model:value="form.product_name" :maxlength="100" :disabled="submitting" /></label>
            <label for="plan-sort"><span>{{ t('payment.admin.sortOrder') }}</span><AntInputNumber id="plan-sort" v-model:value="form.sort_order" :precision="0" :disabled="submitting" /></label>
            <label for="plan-description" class="subscription-form-span"><span>{{ t('payment.admin.planDescription') }}</span><TextArea id="plan-description" v-model:value="form.description" :maxlength="4000" :rows="2" :disabled="submitting" /></label>
            <label for="plan-features" class="subscription-form-span"><span>{{ tr('features') }}</span><TextArea id="plan-features" v-model:value="form.features" :rows="3" :disabled="submitting" /></label>
          </div>
        </CollapsePanel>
      </AntCollapse>
      <AntAlert v-if="error" type="error" show-icon :message="error" role="alert" />
    </form>
    <template #footer>
      <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="universal-plan-form" :loading="submitting">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
