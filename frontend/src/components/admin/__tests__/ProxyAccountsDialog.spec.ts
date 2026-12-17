import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ProxyAccountsDialog from '../proxy/ProxyAccountsDialog.vue'
import type { AccountListItem, Proxy } from '@/types'

const { list, bulkUpdate } = vi.hoisted(() => ({ list: vi.fn(), bulkUpdate: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { list }, proxies: {changeAccountBindings:bulkUpdate} } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const account = (id: number, proxyID: number | null = 9, parent?: number) => ({
  id, name: `account-${id}`, platform: 'openai', type: 'oauth', proxy_id: proxyID, parent_account_id: parent
}) as AccountListItem
let rows: AccountListItem[]
let wrapper: VueWrapper
function mountDialog() {
  return mount(ProxyAccountsDialog, {
    props: { proxy: { id: 9, name: 'proxy', status: 'active' } as Proxy },
    global: { stubs: { PlatformTypeBadge: true, UsagePagination: true, AccountDrawer: { template: '<div><slot /><slot name="footer" /></div>' } } }
  })
}
async function button(key: string, index = 0) {
  const controls = wrapper.findAll('button, .ant-segmented-item').filter(item => item.text() === key)
  const control = controls[index]
  if (control.classes().includes('ant-segmented-item')) await control.get('input[type="radio"]').setValue(true)
  else await control.trigger('click')
  await flushPromises()
}
beforeEach(() => {
  vi.clearAllMocks()
  rows = [account(1), account(2), account(3, 9, 1)]
  list.mockImplementation(async (page: number) => ({ items: rows.slice((page - 1) * 2, page * 2), pages: Math.ceil(rows.length / 2), total: rows.length }))
})
afterEach(() => wrapper?.unmount())

describe('proxy account bulk selection', () => {
  it('requires confirmation, skips inherited accounts and retains only failed selections', async () => {
    bulkUpdate.mockImplementation(async () => {
      rows[0].proxy_id = null
      rows[2].proxy_id = null
      return { success: 1, failed: 1, results: [{ account_id: 1, success: true }, { account_id: 2, success: false, error: 'locked' }] }
    })
    wrapper = mountDialog(); await flushPromises()
    expect(wrapper.get('input[aria-label="account-3 #3"]').attributes('disabled')).toBeDefined()
    await button('admin.proxies.selectFilteredAccounts')
    await button('admin.proxies.unlinkAccounts')
    expect(bulkUpdate).not.toHaveBeenCalled()
    await button('common.confirm')
    expect(bulkUpdate).toHaveBeenCalledWith(9, 'unbind', [{account_id:1,expected_proxy_id:9},{account_id:2,expected_proxy_id:9}])
    expect(wrapper.find('input[aria-label="account-1 #1"]').exists()).toBe(false)
    expect(wrapper.get<HTMLInputElement>('input[aria-label="account-2 #2"]').element.checked).toBe(true)
    expect(wrapper.get('[role="alert"]').text()).toContain('#2 · locked')
  })

  it('selects matching accounts beyond the first server page and replaces their proxies', async () => {
    rows = [account(1, null), account(2, 8), account(3, null)]
    bulkUpdate.mockImplementation(async (_proxy: number,_action: string,changes: Array<{account_id:number}>) => {
      const ids=changes.map(item=>item.account_id)
      for (const row of rows) if (ids.includes(row.id)) row.proxy_id = 9
      return { success: ids.length, failed: 0, success_ids: ids, results: ids.map(id => ({ account_id: id, success: true })) }
    })
    wrapper = mountDialog(); await flushPromises()
    await button('admin.proxies.linkAccounts')
    await wrapper.get('input[aria-label="admin.proxies.searchAccounts"]').setValue('account-3')
    await button('admin.proxies.selectFilteredAccounts')
    await button('admin.proxies.linkAccounts', 1)
    await button('common.confirm')
    expect(bulkUpdate).toHaveBeenCalledWith(9,'bind',[{account_id:3,expected_proxy_id:0}])
    expect(wrapper.find('input[aria-label="account-3 #3"]').exists()).toBe(false)
    expect(rows[0].proxy_id).toBe(null)
    expect(rows[1].proxy_id).toBe(8)
  })

  it('preserves selection after a rejected update and clears it when changing mode', async () => {
    bulkUpdate.mockRejectedValue(new Error('unavailable'))
    wrapper = mountDialog(); await flushPromises()
    await button('admin.proxies.selectFilteredAccounts')
    await button('admin.proxies.unlinkAccounts')
    await button('common.confirm')
    expect(wrapper.get<HTMLInputElement>('input[aria-label="account-1 #1"]').element.checked).toBe(true)
    expect(wrapper.get<HTMLInputElement>('input[aria-label="account-2 #2"]').element.checked).toBe(true)
    await button('admin.proxies.linkAccounts')
    await button('admin.proxies.linkedAccounts')
    expect(wrapper.get<HTMLInputElement>('input[aria-label="account-1 #1"]').element.checked).toBe(false)
  })
})
