import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/invoices'
import { expect, it, vi } from 'vitest'
import InvoiceOrderPicker from '../InvoiceOrderPicker.vue'
import InvoiceStatsStrip from '../InvoiceStatsStrip.vue'
import { invoiceClipboardText } from '../invoiceClipboard'
import type { InvoiceRequest } from '@/types/invoices'
import { invoicesAPI } from '@/api/invoices'
const global = { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { invoices: zh, common: { loading: '加载中' } } } })] }
vi.mock('@/api/invoices', () => ({ invoicesAPI: { eligible: vi.fn() } }))

it('合并订单按币种小数精确求和并可取消勾选', async () => {
  vi.mocked(invoicesAPI.eligible).mockResolvedValue({ currencies: ['CNY'], policy: { minimum: '500', daily_limit: 1 }, more: false, orders: [
    {id: 1, available: '201.13', created_at: '2026-12-01T00:00:00Z'}, {id: 2, available: '298.87', created_at: '2026-12-02T00:00:00Z'},
  ] })
  const wrapper = mount(InvoiceOrderPicker, {global, props: { currency:'CNY', source: { id:2, currency:'CNY' } }})
  await flushPromises()
  expect(wrapper.emitted('selection')?.at(-1)).toEqual([[2], '298.87'])
  await wrapper.findAll('input')[0].setValue(true)
  expect(wrapper.emitted('selection')?.at(-1)).toEqual([[2, 1], '500.00'])
  await wrapper.findAll('input')[1].setValue(false)
  expect(wrapper.emitted('selection')?.at(-1)).toEqual([[1], '201.13'])
})
it('复制采用已审票面并将每项信息规整为一行', () => {
  const item = { currency:'CNY', requested_amount:'500.00', header:{name:'旧抬头', email:'billing@example.test'}, preview:{header:{name:'新版\n抬头', tax_id:'TAX'}, item_name:'服务'}, source_order_ids:[1,2] } as InvoiceRequest
  const text = invoiceClipboardText(item, key => key.split('.')[1]);expect(text.split('\n')).toEqual(['name：新版 抬头','taxId：TAX','requestedAmount：CNY 500.00','email：billing@example.test','sourceOrder：#1, #2','item：服务'])
})
it('六项统计保留各币种票面金额', () => {
  const wrapper = mount(InvoiceStatsStrip,{global, props:{stats:{today:7,pending:2,payment:1,issue:1,completed:3,issued_amounts:{CNY:'500.00',USD:'1200.55'}}}})
  expect(wrapper.findAll('.card')).toHaveLength(6);expect(wrapper.text()).toContain('CNY');expect(wrapper.text()).toContain('USD');expect(wrapper.text()).toContain('1,200.55')
})
