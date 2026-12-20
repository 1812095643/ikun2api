<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { invoiceAmount } from '@/types/invoices'
import type { InvoicePreview } from '@/types/invoices'
import { formatRmbInWords } from './invoicePaperMoney'

const props = defineProps<{ preview: InvoicePreview; version: number }>()
const { t } = useI18n()

const parties = computed(() => {
  const { header, seller_name, seller_tax_id } = props.preview
  return [
    { key: 'paperBuyer', fields: [
      { key: 'paperName', value: header.name },
      { key: 'taxId', value: header.tax_id, mono: true },
      { key: 'address', value: header.address },
      { key: 'phone', value: header.phone },
      { key: 'bank', value: header.bank },
      { key: 'bankAccount', value: header.bank_account, mono: true },
    ].filter(field => field.value) },
    { key: 'paperSeller', fields: [
      { key: 'paperName', value: seller_name },
      { key: 'taxId', value: seller_tax_id, mono: true },
    ].filter(field => field.value) },
  ]
})

const totalInWords = computed(() => props.preview.currency === 'CNY' ? formatRmbInWords(props.preview.total) : '')

function money(value: string) {
  return props.preview.currency === 'CNY' ? '¥' + value : invoiceAmount(value, props.preview.currency)
}
</script>

<template>
  <article class="invoice-paper" :aria-label="t('invoices.preview')">
    <header class="paper-header">
      <span class="paper-draft">{{ t('invoices.paperDraft') }}</span>
      <span class="paper-version">{{ t('invoices.version', { version }) }}</span>
      <h3 class="paper-title">{{ preview.invoice_type }}</h3>
    </header>

    <div class="paper-frame">
      <div class="paper-parties">
        <section v-for="party in parties" :key="party.key" class="paper-party">
          <h4 class="paper-rail">{{ t('invoices.' + party.key) }}</h4>
          <dl class="paper-identity">
            <div v-for="field in party.fields" :key="field.key" class="paper-field">
              <dt>{{ t('invoices.' + field.key) }}</dt>
              <dd :class="{ 'paper-number': field.mono, 'paper-name': field.key === 'paperName' }">{{ field.value }}</dd>
            </div>
          </dl>
        </section>
      </div>

      <table class="paper-items">
        <caption class="sr-only">{{ t('invoices.paperItems') }}</caption>
        <colgroup><col /><col class="paper-money-column" /><col class="paper-money-column" /></colgroup>
        <thead>
          <tr>
            <th scope="col">{{ t('invoices.item') }}</th>
            <th scope="col" class="paper-money">{{ t('invoices.subtotal') }}</th>
            <th scope="col" class="paper-money">
              {{ preview.tax_rate ? t('invoices.taxWithRate', { rate: preview.tax_rate }) : t('invoices.tax') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <th scope="row">{{ preview.item_name }}</th>
            <td class="paper-money paper-number">{{ money(preview.subtotal) }}</td>
            <td class="paper-money paper-number">{{ money(preview.tax) }}</td>
          </tr>
        </tbody>
        <tfoot>
          <tr>
            <th scope="row">{{ t('invoices.paperSum') }}</th>
            <td class="paper-money paper-number">{{ money(preview.subtotal) }}</td>
            <td class="paper-money paper-number">{{ money(preview.tax) }}</td>
          </tr>
        </tfoot>
      </table>

      <dl class="paper-totals" :class="{ 'paper-totals-split': totalInWords }">
        <div v-if="totalInWords" class="paper-total-words">
          <dt>{{ t('invoices.paperTotalInWords') }}</dt>
          <dd lang="zh-CN">{{ totalInWords }}</dd>
        </div>
        <div class="paper-total-number">
          <dt>{{ t(totalInWords ? 'invoices.paperTotalNumeric' : 'invoices.total') }}</dt>
          <dd class="paper-number">{{ money(preview.total) }}</dd>
        </div>
      </dl>

      <dl class="paper-memo">
        <dt class="paper-rail">{{ t('invoices.paperMemo') }}</dt>
        <dd>{{ preview.notes || '—' }}</dd>
      </dl>
    </div>

    <p class="paper-footnote">{{ t('invoices.previewOnly') }}</p>
  </article>
</template>

<style scoped>
.invoice-paper {
  --paper-base: #fffdfa;
  --paper-ink: #342b28;
  --paper-accent: #8a3830;
  --paper-rule: #c58f83;
  --paper-hairline: #e5c7bf;
  --paper-tint: #faf0ea;
  container-type: inline-size;
  min-width: 0;
  padding: clamp(.875rem, 2.4vw, 1.75rem);
  border: 1px solid #e6d7cd;
  border-radius: 3px;
  background: var(--paper-base);
  color: var(--paper-ink);
  color-scheme: light;
  box-shadow: 0 2px 6px rgb(52 43 40 / 8%);
  font-size: .8125rem;
  line-height: 1.5;
}
.paper-header {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: start;
  gap: .75rem .5rem;
  margin-bottom: 1rem;
}
.paper-draft {
  justify-self: start;
  padding: .125rem .5rem;
  border: 1px solid var(--paper-rule);
  color: var(--paper-accent);
  font-size: .6875rem;
  font-weight: 600;
  letter-spacing: .07em;
}
.paper-version {
  justify-self: end;
  align-self: center;
  font-size: .6875rem;
  color: #68534e;
}
.paper-title {
  grid-column: 1 / -1;
  justify-self: center;
  max-width: 100%;
  margin: 0;
  padding: 0 .375rem .3rem;
  border-bottom: 3px double var(--paper-rule);
  color: var(--paper-accent);
  font-family: "Noto Serif SC", "Songti SC", SimSun, Georgia, serif;
  font-size: 1.375rem;
  font-size: clamp(1.25rem, 4.6cqi, 2rem);
  font-weight: 650;
  letter-spacing: .045em;
  line-height: 1.3;
  text-align: center;
  overflow-wrap: anywhere;
}
.paper-frame { border: 1px solid var(--paper-rule); }
.paper-parties {
  display: grid;
  border-bottom: 1px solid var(--paper-rule);
}
.paper-party {
  display: grid;
  grid-template-columns: 2rem minmax(0, 1fr);
  min-width: 0;
  min-height: 5rem;
}
.paper-party + .paper-party { border-top: 1px solid var(--paper-rule); }
.paper-rail {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: .375rem .25rem;
  border-inline-end: 1px solid var(--paper-rule);
  background: var(--paper-tint);
  color: var(--paper-accent);
  font-size: .75rem;
  font-weight: 600;
  text-align: center;
}
.paper-rail:lang(zh) {
  writing-mode: vertical-rl;
  letter-spacing: .12em;
}
.paper-identity {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-content: start;
  align-items: baseline;
  gap: .375rem .625rem;
  min-width: 0;
  margin: 0;
  padding: .625rem .75rem;
}
.paper-field { display: contents; }
.paper-field dt, .paper-totals dt, .paper-items thead { color: var(--paper-accent); }
.paper-field dd, .paper-memo dd, .paper-totals dd { margin: 0; overflow-wrap: anywhere; }
.paper-name { font-weight: 600; }
.paper-number {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-variant-numeric: tabular-nums;
  letter-spacing: -.025em;
}
.paper-items {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}
.paper-money-column { width: 28%; }
.paper-items th, .paper-items td {
  padding: .5rem .625rem;
  overflow-wrap: anywhere;
  text-align: start;
}
.paper-items .paper-money { text-align: end; }
.paper-items th + th, .paper-items td { border-inline-start: 1px solid var(--paper-hairline); }
.paper-items thead {
  border-bottom: 1px solid var(--paper-hairline);
  background: var(--paper-tint);
  font-size: .75rem;
}
.paper-items tbody th, .paper-items tbody td {
  height: 3.25rem;
  padding-top: .65rem;
  font-weight: 400;
  vertical-align: top;
}
.paper-items tfoot {
  border-top: 1px solid var(--paper-hairline);
  font-weight: 600;
}
.paper-items tfoot th { color: var(--paper-accent); }
.paper-totals, .paper-memo {
  margin: 0;
  border-top: 1px solid var(--paper-rule);
}
.paper-totals { background: var(--paper-tint); }
.paper-totals > div {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  column-gap: .625rem;
  row-gap: .15rem;
  min-width: 0;
  padding: .625rem .75rem;
}
.paper-totals dt { font-size: .75rem; font-weight: 600; }
.paper-total-words { border-bottom: 1px solid var(--paper-hairline); }
.paper-total-words dd { font-weight: 600; }
.paper-total-number dd {
  margin-inline-start: auto;
  font-size: .9375rem;
  font-weight: 700;
}
.paper-memo {
  display: grid;
  grid-template-columns: 2rem minmax(0, 1fr);
  min-height: 2.65rem;
}
.paper-memo dd {
  align-self: center;
  padding: .5rem .75rem;
  white-space: pre-wrap;
}
.paper-footnote {
  margin: .625rem 0 0;
  color: #68534e;
  font-size: .6875rem;
  line-height: 1.5;
  text-align: end;
}
@container (min-width: 32rem) {
  .paper-header { margin-bottom: 1.25rem; }
  .paper-parties { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .paper-party + .paper-party {
    border-top: 0;
    border-inline-start: 1px solid var(--paper-rule);
  }
  .paper-money-column { width: 24%; }
  .paper-items tbody th, .paper-items tbody td { height: 4.25rem; }
  .paper-totals-split { display: grid; grid-template-columns: minmax(0, 1fr) minmax(35%, max-content); }
  .paper-totals-split .paper-total-words {
    border-bottom: 0;
    border-inline-end: 1px solid var(--paper-rule);
  }
}
.paper-rail:not(:lang(zh)) {
  writing-mode: vertical-rl;
}
</style>
