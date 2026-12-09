import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/invoices'
import { expect, it } from 'vitest'
import InvoiceStatsStrip from '../InvoiceStatsStrip.vue'
import { invoiceClipboardText } from '../invoiceClipboard'
import type { InvoiceRequest } from '@/types/invoices'
import { compareInvoiceAmounts, fundingKey, invoiceFundingIDs, sumInvoiceFunding } from '../invoiceFunding'
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { invoices: zh, common: { loading: '加载中' } } } })] }
it('支付单和入账流水即使同号，也能统一按人民币精确合计并分别提交', () => {
  const orders = [
    { id: 7, source: 'online', currency: 'CNY', available: '201.13' },
    { id: 7, source: 'redeem', currency: 'CNY', available: '298.87' },
  ] as const
  expect(new Set(orders.map(fundingKey)).size).toBe(2)
  expect(sumInvoiceFunding(orders)).toBe('500.00')
  expect(compareInvoiceAmounts(sumInvoiceFunding(orders), '500')).toBe(0)
  expect(invoiceFundingIDs(orders)).toEqual({ order_ids: [7], redeem_ids: [7] })
})
it('复制采用已审票面并将每项信息规整为一行', () => {
  const item = { currency:'USD', requested_amount:'500.00', header:{name:'旧抬头', email:'billing@example.test'}, preview:{header:{name:'新版\n抬头', tax_id:'TAX'}, item_name:'服务'}, source_order_ids:[1,2], source_redeem_ids:[2] } as InvoiceRequest
  const text = invoiceClipboardText(item, key => key.split('.')[1]);expect(text.split('\n')).toEqual(['name：新版 抬头','taxId：TAX','requestedAmount：USD 500.00','email：billing@example.test','sourceOrder：#1, #2, R-2','item：服务'])
})
it('六项统计保留各币种票面金额', () => {
  const wrapper = mount(InvoiceStatsStrip,{global, props:{stats:{today:7,pending:2,payment:1,issue:1,completed:3,issued_amounts:{CNY:'500.00',USD:'1200.55'}}}})
  expect(wrapper.findAll('.card')).toHaveLength(6);expect(wrapper.text()).toContain('CNY');expect(wrapper.text()).toContain('USD');expect(wrapper.text()).toContain('1,200.55')
})
