import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import type { PaymentOrder } from '@/types/payment'
import AdminRefundDialog from '../AdminRefundDialog.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)

function openRefund(overrides: Partial<PaymentOrder> = {}, requireForce = false) {
  const order: PaymentOrder = {
    id: 1, user_id: 10, amount: 100, pay_amount: 100, fee_rate: 0,
    payment_type: 'stripe', out_trade_no: 'order-1', status: 'COMPLETED',
    order_type: 'balance', created_at: '2026-09-01', expires_at: '2026-09-02',
    refund_amount: 0, ...overrides
  }
  return mount(AdminRefundDialog, {
    props: { order, userBalance: 50, requireForce },
  })
}

const warning = 'payment.admin.insufficientBalance'
const amountField = '#admin-order-refund-amount'

describe('refund balance warning', () => {
  it('compares the available balance with the edited refund amount', async () => {
    const wrapper = openRefund()
    expect(wrapper.text()).toContain(warning)
    await wrapper.get(amountField).setValue('20')
    expect(wrapper.text()).not.toContain(warning)
    await wrapper.get(amountField).setValue('75')
    expect(wrapper.text()).toContain(warning)
  })

  it('does not warn when the balance exactly covers the refund', async () => {
    const wrapper = openRefund()
    await wrapper.get(amountField).setValue('50')
    expect(wrapper.text()).not.toContain(warning)
  })

  it('uses the remaining amount for an already partially refunded order', async () => {
    const wrapper = openRefund({ status: 'PARTIALLY_REFUNDED', refund_amount: 80 })
    expect(Number((wrapper.get(amountField).element as HTMLInputElement).value)).toBe(20)
    expect(wrapper.text()).not.toContain(warning)
  })

  it('keeps the warning hidden when balance deduction is disabled', async () => {
    const wrapper = openRefund()
    await wrapper.get('#deduct-balance').setValue(false)
    expect(wrapper.text()).not.toContain(warning)
  })

  it('requires explicit force approval while preserving the request amount and reason', async () => {
    const wrapper = openRefund({ status: 'REFUND_REQUESTED', refund_amount: 70, refund_request_reason: '账单重复' }, true)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('confirm')).toBeUndefined()

    await wrapper.get('#force-refund').setValue(true)
    await wrapper.get('form').trigger('submit')
    await vi.waitFor(() => expect(wrapper.emitted('confirm')).toEqual([
      [{ amount: 70, reason: '账单重复', deduct_balance: true, force: true }],
    ]))
  })
})
