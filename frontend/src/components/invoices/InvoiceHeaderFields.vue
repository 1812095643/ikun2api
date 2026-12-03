<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { InvoiceHeader } from '@/types/invoices'

defineProps<{ hideEmail?: boolean; emailOnly?: boolean }>()
const header = defineModel<InvoiceHeader>({ required: true })
const { t } = useI18n()
const extraFields = [
  { key: 'address', label: 'address', max: 240 },
  { key: 'phone', label: 'phone', max: 64 },
  { key: 'bank', label: 'bank', max: 160 },
  { key: 'bank_account', label: 'bankAccount', max: 64 },
] as const
</script>

<template>
  <div class="grid gap-3">
    <template v-if="!emailOnly">
      <div class="flex gap-2">
        <label v-for="kind in (['company', 'personal'] as const)" :key="kind"
          :class="header.kind === kind ? 'border-primary-500 text-primary-600 dark:text-primary-300' : 'border-gray-200 dark:border-dark-600'"
          class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-sm">
          <input v-model="header.kind" type="radio" name="invoice-kind" :value="kind" />
          {{ t('invoices.' + kind) }}
        </label>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <label><span class="input-label">{{ t('invoices.name') }}</span>
          <input v-model.trim="header.name" class="input" maxlength="160" required />
        </label>
        <label v-if="header.kind === 'company'"><span class="input-label">{{ t('invoices.taxId') }}</span>
          <input v-model.trim="header.tax_id" class="input" maxlength="48" required />
        </label>
      </div>
      <details v-if="header.kind === 'company'">
        <summary class="cursor-pointer text-sm text-gray-500 dark:text-gray-400">{{ t('invoices.extra') }}</summary>
        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label v-for="field in extraFields" :key="field.key"><span class="input-label">{{ t('invoices.' + field.label) }}</span>
            <input v-model.trim="header[field.key]" class="input" :maxlength="field.max" />
          </label>
        </div>
      </details>
    </template>
    <label v-if="!hideEmail"><span class="input-label">{{ t('invoices.email') }}</span>
      <input v-model.trim="header.email" class="input" type="email" autocomplete="email" maxlength="254" required />
    </label>
  </div>
</template>
