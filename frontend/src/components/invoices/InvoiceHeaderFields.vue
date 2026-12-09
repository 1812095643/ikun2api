<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntInput from 'ant-design-vue/es/input'
import AntRadio from 'ant-design-vue/es/radio'
import type { InvoiceHeader } from '@/types/invoices'

defineProps<{ hideEmail?: boolean; emailOnly?: boolean }>()
const header = defineModel<InvoiceHeader>({ required: true })
const { t } = useI18n()
const fieldId = useId()
const extraFields = [
  { key: 'address', label: 'address', max: 240 },
  { key: 'phone', label: 'phone', max: 64 },
  { key: 'bank', label: 'bank', max: 160 },
  { key: 'bank_account', label: 'bankAccount', max: 64 },
] as const

function update(key: keyof InvoiceHeader, value: string) {
  header.value = { ...header.value, [key]: value }
}
</script>

<template>
  <div class="invoice-header-fields">
    <template v-if="!emailOnly">
      <AntRadio.Group :value="header.kind" :name="fieldId" :aria-label="t('invoices.invoiceType')" @update:value="value => update('kind', String(value))">
        <AntRadio value="company">{{ t('invoices.company') }}</AntRadio>
        <AntRadio value="personal">{{ t('invoices.personal') }}</AntRadio>
      </AntRadio.Group>
      <div class="invoice-header-pair">
        <label class="invoice-header-field"><span>{{ t('invoices.name') }}</span>
          <AntInput :value="header.name" :maxlength="160" required @update:value="update('name', $event)" />
        </label>
        <label v-if="header.kind === 'company'" class="invoice-header-field"><span>{{ t('invoices.taxId') }}</span>
          <AntInput :value="header.tax_id" :maxlength="48" required @update:value="update('tax_id', $event)" />
        </label>
      </div>
      <details v-if="header.kind === 'company'">
        <summary>{{ t('invoices.extra') }}</summary>
        <div class="invoice-header-pair invoice-header-extras">
          <label v-for="field in extraFields" :key="field.key" class="invoice-header-field"><span>{{ t('invoices.' + field.label) }}</span>
            <AntInput :value="header[field.key]" :maxlength="field.max" @update:value="update(field.key, $event)" />
          </label>
        </div>
      </details>
    </template>
    <label v-if="!hideEmail" class="invoice-header-field"><span>{{ t('invoices.email') }}</span>
      <AntInput :value="header.email" type="email" autocomplete="email" :maxlength="254" required @update:value="update('email', $event)" />
    </label>
  </div>
</template>

<style scoped>
.invoice-header-fields { display: grid; gap: 12px; }
.invoice-header-field { display: grid; gap: 6px; }
.invoice-header-pair { display: grid; gap: 10px; grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr)); }
.invoice-header-fields summary { width: fit-content; cursor: pointer; font-size: 13px; }
.invoice-header-extras { margin-block-start: 10px; }
</style>
