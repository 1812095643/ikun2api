<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput, { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntSwitch from 'ant-design-vue/es/switch'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import InvoiceAdminDrawer from './InvoiceAdminDrawer.vue'
import type { InvoiceTemplate } from '@/types/invoices'

const props = defineProps<{ template: InvoiceTemplate; busy: boolean; error: string }>()
const emit = defineEmits<{ close: []; save: [template: InvoiceTemplate] }>()
const { t } = useI18n()
const adminSettings = useAdminSettingsStore()
const form = reactive({ ...props.template, finance_email: props.template.finance_email ?? '', policy: { ...props.template.policy } })
function submit() {
  if (props.busy) return
  emit('save', {
    ...form,
    finance_email: form.finance_email.trim(),
    seller_name: form.seller_name.trim(),
    seller_tax_id: form.seller_tax_id.trim(),
    item_name: form.item_name.trim(),
    notes: form.notes.trim(),
    default_tax_rate: form.default_tax_rate.trim(),
    policy: { ...form.policy },
  })
}
</script>

<template>
  <InvoiceAdminDrawer :title="t('invoices.previewSettings')" :busy="busy" @close="emit('close')">
    <form id="admin-invoice-template" class="invoice-template-form" @submit.prevent="submit">
      <AntAlert v-if="error" type="error" show-icon :message="error" />
      <section class="invoice-template-section">
        <div class="invoice-setting-line">
          <label for="invoice-setting-enabled">{{ t('invoices.enabled') }}</label>
          <AntSwitch id="invoice-setting-enabled" v-model:checked="form.enabled" :disabled="busy" />
        </div>
        <p class="invoice-setting-note">{{ t('invoices.enableHint') }}</p>
      </section>
      <section class="invoice-template-section">
        <label><span>{{ t('invoices.financeEmail') }}</span>
          <AntInput v-model:value="form.finance_email" type="email" :maxlength="254" :disabled="busy"
            aria-describedby="invoice-finance-mail-hint" />
        </label>
        <p id="invoice-finance-mail-hint" class="invoice-setting-note">{{ t('invoices.financeEmailHint') }}</p>
        <AntAlert v-if="adminSettings.smtpConfigured === false" type="warning" show-icon :message="t('invoices.smtpMissing')" />
      </section>
      <section class="invoice-template-section">
        <div class="invoice-template-pair">
          <label><span>{{ t('invoices.seller') }}</span>
            <AntInput v-model:value="form.seller_name" :maxlength="160" :required="form.enabled" :disabled="busy" />
          </label>
          <label><span>{{ t('invoices.sellerTax') }}</span>
            <AntInput v-model:value="form.seller_tax_id" :maxlength="48" :disabled="busy" />
          </label>
        </div>
        <div class="invoice-template-pair">
          <label><span>{{ t('invoices.item') }}</span>
            <AntInput v-model:value="form.item_name" :maxlength="160" :required="form.enabled" :disabled="busy" />
          </label>
          <div class="invoice-template-tax">
            <label for="invoice-setting-tax-rate"><span>{{ t('invoices.defaultTaxRate') }}</span>
              <AntInput id="invoice-setting-tax-rate" v-model:value="form.default_tax_rate" type="number" inputmode="decimal"
                min="0" max="100" step="0.01" addon-after="%" :disabled="busy" required aria-describedby="invoice-tax-rate-hint" />
            </label>
            <p id="invoice-tax-rate-hint">{{ t('invoices.defaultTaxRateHint') }}</p>
          </div>
        </div>
        <label><span>{{ t('invoices.remark') }}</span>
          <AntTextarea v-model:value="form.notes" :maxlength="1000" :rows="3" :disabled="busy" />
        </label>
      </section>
      <section class="invoice-template-section">
        <div class="invoice-template-pair">
          <label><span>{{ t('invoices.minimum') }}</span>
            <AntInput v-model:value="form.policy.minimum" inputmode="decimal" pattern="[0-9]{1,12}(\.[0-9]{1,3})?" :disabled="busy" required />
          </label>
          <label><span>{{ t('invoices.dailyLimit') }}</span>
            <AntInput :value="String(form.policy.daily_limit)" type="number" min="1" max="10000" step="1" :disabled="busy" required
              @update:value="value => { form.policy.daily_limit = Number(value) }" />
          </label>
        </div>
        <div class="invoice-setting-line">
          <label for="invoice-setting-balance">{{ t('invoices.allowBalancePay') }}</label>
          <AntSwitch id="invoice-setting-balance" v-model:checked="form.policy.balance_pay_enabled" :disabled="busy" />
        </div>
        <label v-if="form.policy.balance_pay_enabled"><span>{{ t('invoices.balanceRate') }}</span>
          <AntInput v-model:value="form.policy.balance_cny_per_usd" inputmode="decimal" pattern="[0-9]{1,5}(\.[0-9]{1,6})?"
            placeholder="7.20" :disabled="busy" required />
        </label>
      </section>
    </form>
    <template #footer>
      <AntButton type="primary" html-type="submit" form="admin-invoice-template" :loading="busy">{{ t('common.save') }}</AntButton>
    </template>
  </InvoiceAdminDrawer>
</template>

<style scoped>
.invoice-template-form, .invoice-template-section { display: grid; gap: 12px; }
.invoice-template-section + .invoice-template-section { border-top: 1px solid var(--ikun-line); padding-top: 14px; }
.invoice-template-pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr)); gap: 10px 14px; }
.invoice-template-form label { display: grid; min-width: 0; gap: 5px; }
.invoice-template-tax p { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); margin: 4px 0 0; }
.invoice-setting-line { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.invoice-setting-note { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); margin: -6px 0 0; }
</style>
