<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import type { InvoiceTemplate } from '@/types/invoices'

const props = defineProps<{ template: InvoiceTemplate; busy: boolean; error: string }>()
const emit = defineEmits<{ close: []; save: [template: InvoiceTemplate] }>()
const { t } = useI18n()
const form = reactive({ ...props.template, policy: { ...props.template.policy } })
</script>
<template>
  <WorkspaceDialog :open="true" :title="t('invoices.previewSettings')" :busy="busy" @update:open="emit('close')">
    <form id="invoice-template" class="space-y-4" @submit.prevent="emit('save', form)">
      <div class="grid gap-3 sm:grid-cols-2">
        <label><span class="input-label">{{ t('invoices.seller') }}</span>
          <input v-model.trim="form.seller_name" class="input" maxlength="160" :required="form.enabled" />
        </label>
        <label><span class="input-label">{{ t('invoices.sellerTax') }}</span>
          <input v-model.trim="form.seller_tax_id" class="input" maxlength="48" />
        </label>
      </div>
      <label class="block"><span class="input-label">{{ t('invoices.item') }}</span>
        <input v-model.trim="form.item_name" class="input" maxlength="160" :required="form.enabled" />
      </label>
      <label class="block"><span class="input-label">{{ t('invoices.remark') }}</span>
        <textarea v-model.trim="form.notes" class="input" maxlength="1000" rows="3" />
      </label>
      <div class="grid gap-3 border-t border-gray-200 pt-3 sm:grid-cols-2 dark:border-dark-700">
        <label><span class="input-label">{{ t('invoices.minimum') }}</span><input v-model.trim="form.policy.minimum" class="input font-mono" inputmode="decimal" pattern="[0-9]{1,12}(\.[0-9]{1,3})?" required /></label>
        <label><span class="input-label">{{ t('invoices.dailyLimit') }}</span><input v-model.number="form.policy.daily_limit" type="number" min="1" max="10000" step="1" class="input font-mono" required /></label>
      </div>
      <div class="border-t border-gray-200 pt-3 dark:border-dark-700">
        <label class="flex items-center gap-2 text-sm font-medium"><input v-model="form.enabled" type="checkbox" />{{ t('invoices.enabled') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.enableHint') }}</p>
        <label class="mt-3 flex items-center gap-2 text-sm font-medium">
          <input v-model="form.policy.balance_pay_enabled" type="checkbox" />{{ t('invoices.allowBalancePay') }}
        </label>
        <label v-if="form.policy.balance_pay_enabled" class="mt-2 block">
          <span class="input-label">{{ t('invoices.balanceRate') }}</span>
          <input v-model.trim="form.policy.balance_cny_per_usd" class="input font-mono" inputmode="decimal" pattern="[0-9]{1,5}(\.[0-9]{1,6})?" placeholder="7.20" required />
        </label>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    </form>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="submit" form="invoice-template" class="btn btn-primary" :disabled="busy">{{ t('common.save') }}</button>
    </template>
  </WorkspaceDialog>
</template>
