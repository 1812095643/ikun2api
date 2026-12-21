import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import Campaign from '../AffiliateCampaignDrawer.vue'
import Custom from '../AffiliateCustomUsersDrawer.vue'

const { savePolicy, saveUser, batch, loadPolicy, lookupUsers } = vi.hoisted(() => ({
  savePolicy: vi.fn(), saveUser: vi.fn(), batch: vi.fn(), lookupUsers: vi.fn(),
  loadPolicy: vi.fn(),
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('@/api/admin/affiliates', () => ({
  affiliatesAPI: {
    lookupUsers,
    getFirstRechargeCampaign: async () => loadPolicy() ?? ({
      enabled: true, pay_percent: 90, max_discount_usd: 0,
      first_rebate_percent: 10, repeat_rebate_percent: 0, all_inviters: true, inviter_ids: [],
    }),
    saveFirstRechargeCampaign: savePolicy,
    listUsers: async () => ({ items: [{
      user_id: 9, aff_code: 'DEMO', aff_first_rebate_percent: 18, aff_repeat_rebate_percent: 0,
    }], total: 1 }),
    updateUserSettings: saveUser, batchSetRate: batch,
  },
}))
function options() {
  return {
    plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })],
    stubs: {
      BusinessDrawer: { template: '<div><slot/><slot name="footer"/></div>' },
      AInputNumber: {
        props: ['value'], emits: ['update:value'],
        template: `<input :value="value" @input="$emit('update:value', $event.target.value === '' ? null : Number($event.target.value))" />`,
      },
      ATable: {
        props: ['dataSource', 'rowSelection'],
        template: `<div v-if="dataSource.length"><button id="select" @click="rowSelection.onChange([9])"></button><slot name="bodyCell" :column="{key:'actions'}" :record="dataSource[0]"/></div>`,
      },
      ASelect: {
        name: 'ASelect',
        props: ['value', 'options'], emits: ['update:value', 'search'],
        template: `<select :value="value" @change="$emit('update:value',$event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>`,
      },
    },
  }
}
describe('Affiliate stage percentages', () => {
  it('saves rates separately with an uncapped discount and an explicit zero', async () => {
    const wrapper = mount(Campaign, { global: options() })
    await flushPromises()
    await wrapper.get('#first-rebate-percent').setValue('0')
    await wrapper.get('#repeat-rebate-percent').setValue('5')
    await wrapper.get('form').trigger('submit')
    expect(savePolicy).toHaveBeenCalledWith(expect.objectContaining({
      pay_percent: 90, max_discount_usd: 0, first_rebate_percent: 0, repeat_rebate_percent: 5,
    }))
    wrapper.unmount()
  })

  it('requires a selection, searches, and keeps the selected IDs when changing scope', async () => {
    savePolicy.mockClear()
    lookupUsers.mockResolvedValueOnce([{ id: 32, username: 'agent', email: 'agent@example.test' }])
    const wrapper = mount(Campaign, { global: options() })
    await flushPromises()
    const scope = wrapper.get('#first-recharge-scope')
    expect(scope.text()).toContain('所有推广人')
    expect(scope.text()).toContain('指定推广人')
    expect(wrapper.find('#first-recharge-inviters').exists()).toBe(false)
    await scope.setValue('selected')
    expect(wrapper.text()).toContain('请至少选择一位推广人')
    await wrapper.get('form').trigger('submit')
    expect(savePolicy).not.toHaveBeenCalled()
    const picker = wrapper.findAllComponents({ name: 'ASelect' })[1]
    picker.vm.$emit('search', 'agent')
    await vi.waitFor(() => expect(wrapper.text()).toContain('agent@example.test'))
    picker.vm.$emit('update:value', [32])
    await scope.setValue('all')
    expect(wrapper.find('#first-recharge-inviters').exists()).toBe(false)
    await scope.setValue('selected')
    await wrapper.get('form').trigger('submit')
    expect(savePolicy).toHaveBeenCalledWith(expect.objectContaining({
      all_inviters: false, inviter_ids: [32], first_rebate_percent: 10, repeat_rebate_percent: 0,
    }))
    wrapper.unmount()
  })

  it('loads saved account labels and sends IDs only when saving all promoters', async () => {
    loadPolicy.mockReturnValueOnce({
      enabled: true, pay_percent: 90, max_discount_usd: 0, first_rebate_percent: 10, repeat_rebate_percent: 0,
      all_inviters: false, inviter_ids: [44, 46], inviter_users: [{ id: 44, email: 'selected@example.test' }],
    })
    const wrapper = mount(Campaign, { global: options() })
    await flushPromises()
    expect(wrapper.get('#first-recharge-inviters').text()).toContain('selected@example.test')
    expect(wrapper.get('#first-recharge-inviters').text()).toContain('#46')
    await wrapper.get('#first-recharge-scope').setValue('all')
    await wrapper.get('form').trigger('submit')
    expect(savePolicy).toHaveBeenLastCalledWith({
      enabled: true, pay_percent: 90, max_discount_usd: 0, first_rebate_percent: 10, repeat_rebate_percent: 0,
      all_inviters: true, inviter_ids: [44, 46],
    })
    wrapper.unmount()
  })

  it('clears only the edited override', async () => {
    const wrapper = mount(Custom, { global: options() })
    await vi.waitFor(() => expect(wrapper.find('#select').exists()).toBe(true))
    await wrapper.get('button.ant-btn-link').trigger('click')
    expect((wrapper.get('#custom-promoter-repeat').element as HTMLInputElement).value).toBe('0')
    await wrapper.get('#custom-promoter-first').setValue('')
    await wrapper.get('form').trigger('submit')
    expect(saveUser).toHaveBeenCalledWith(9, { clear_first: true, aff_code: undefined })
    wrapper.unmount()
  })

  it('leaves the unselected batch field unchanged', async () => {
    const wrapper = mount(Custom, { global: options() })
    await vi.waitFor(() => expect(wrapper.find('#select').exists()).toBe(true))
    await wrapper.get('#select').trigger('click')
    await wrapper.get('.custom-promoter-toolbar button').trigger('click')
    await wrapper.findAll('select')[1].setValue('custom')
    await wrapper.get('#custom-promoter-repeat').setValue('0')
    await wrapper.get('form').trigger('submit')
    expect(batch).toHaveBeenCalledWith({ user_ids: [9], aff_repeat_rebate_percent: 0 })
    wrapper.unmount()
  })
})
