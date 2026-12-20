<script setup lang="ts">
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { BusinessCurrency } from '@/api/admin/businessReport'

const props = defineProps<{ id: string; batch?: boolean; disabled?: boolean }>()
const amount = defineModel<number | undefined>('amount', { required: true })
const currency = defineModel<BusinessCurrency>('currency', { required: true })
const date = defineModel<string>('date', { required: true })
const { t } = useI18n()
const options = computed(() => [
  { value: 'CNY', label: t('admin.businessReport.accounts.cny') },
  { value: 'CREDIT', label: t('admin.businessReport.accounts.credit') },
])
</script>

<template>
  <div class="purchase-fields">
    <div class="purchase-fields__row">
      <div>
        <label :for="`${props.id}-amount`">{{ t(batch ? 'admin.businessReport.batchTotal' : 'admin.businessReport.accounts.amount') }}</label>
        <AntInputNumber :id="`${props.id}-amount`" v-model:value="amount" :min="0" :precision="6"
          :controls="false" :placeholder="t('admin.businessReport.optional')" :disabled="disabled" />
      </div>
      <div>
        <label :for="`${props.id}-currency`">{{ t('admin.businessReport.accounts.currency') }}</label>
        <AntSelect :id="`${props.id}-currency`" v-model:value="currency" :options="options" :disabled="disabled" />
      </div>
      <div v-if="amount != null">
        <label :for="`${props.id}-date`">{{ t('admin.businessReport.accounts.date') }}</label>
        <AntDatePicker :id="`${props.id}-date`" v-model:value="date" value-format="YYYY-MM-DD"
          :allow-clear="false" :disabled="disabled" />
      </div>
    </div>
    <small>{{ t('admin.businessReport.importHint') }}</small>
  </div>
</template>

<style scoped>
.purchase-fields { display: grid; gap: 8px; padding: 12px 0; border-block: 1px solid var(--ikun-line); }
.purchase-fields__row { display: flex; flex-wrap: wrap; gap: 10px; }
.purchase-fields__row > div { display: grid; flex: 1 1 128px; gap: 5px; min-width: 0; }
.purchase-fields :is(.ant-input-number, .ant-select, .ant-picker) { width: 100%; }
.purchase-fields small { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
</style>
