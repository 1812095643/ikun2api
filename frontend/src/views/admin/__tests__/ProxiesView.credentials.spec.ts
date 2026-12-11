import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import ProxiesView from '../ProxiesView.vue'

const { list, update, getAllWithCount } = vi.hoisted(() => ({ list: vi.fn(), update: vi.fn(), getAllWithCount: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { proxies: { list, update, getAllWithCount } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))
const mountView = () => shallowMount(ProxiesView, {
  global: { stubs: {
    AppLayout: { template: '<div><slot /></div>' },
    TablePageLayout: { template: '<div><slot name="table" /></div>' },
    DataTable: { props: ['data'], template: '<div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div>' },
    BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
  } },
})
let wrapper: ReturnType<typeof mountView>
beforeEach(() => {
  vi.clearAllMocks()
  list.mockResolvedValue({ items: [{ id: 9, name: 'proxy', protocol: 'http', host: 'proxy.example', port: 8080, username: 'old-user', status: 'active' }], total: 1, pages: 1 })
  getAllWithCount.mockResolvedValue([])
  update.mockResolvedValue({})
})
afterEach(() => wrapper?.unmount())
async function edit() {
  wrapper = mountView(); await flushPromises()
  await wrapper.findAll('button').find(button => button.text() === 'common.edit')!.trigger('click')
}
async function submit() {
  await wrapper.get('#edit-proxy-form').trigger('submit'); await flushPromises()
  expect(update).toHaveBeenCalledTimes(1)
  return update.mock.calls[0][1]
}

describe('proxy credential updates', () => {
  it('sends an explicit empty username when cleared', async () => {
    await edit()
    const username = wrapper.findAll<HTMLInputElement>('#edit-proxy-form input').find(input => input.element.value === 'old-user')!
    await username.setValue('')
    const payload = await submit()
    expect(payload.username).toBe('')
    expect(payload).not.toHaveProperty('password')
  })

  it('sends an explicit empty password when the user clears the field', async () => {
    await edit()
    await wrapper.get('#edit-proxy-form input[type="password"]').setValue('')
    expect((await submit()).password).toBe('')
  })

  it('omits an untouched password when saving other settings', async () => {
    await edit()
    const payload = await submit()
    expect(payload.username).toBe('old-user')
    expect(payload).not.toHaveProperty('password')
  })

  it('keeps trimming a replacement password', async () => {
    await edit()
    await wrapper.get('#edit-proxy-form input[type="password"]').setValue(' new-password ')
    expect((await submit()).password).toBe('new-password')
  })

  it('imports encoded credentials and IPv6 without changing the proxy name', async () => {
    await edit()
    await wrapper.get('#edit-proxy-url').setValue('socks5h://new%40user:p%3Ass@[2001:db8::1]:1080')
    await wrapper.findAll('button').find(button => button.text() === 'admin.proxies.applyUrl')!.trigger('click')
    expect(await submit()).toMatchObject({ name: 'proxy', protocol: 'socks5h', host: '2001:db8::1', port: 1080, username: 'new@user', password: 'p:ss' })
  })

  it('clears old authentication when importing an unauthenticated URL', async () => {
    await edit()
    await wrapper.get('#edit-proxy-url').setValue('http://new.example:80')
    await wrapper.findAll('button').find(button => button.text() === 'admin.proxies.applyUrl')!.trigger('click')
    expect(await submit()).toMatchObject({ host: 'new.example', port: 80, username: '', password: '' })
  })

  it.each(['http://host:99999', 'http://bad%zz:password@host:80', 'http://host/path:80', 'http://one:80\nhttp://two:80'])(
    'preserves existing fields when rejecting %s', async url => {
      await edit()
      await wrapper.get('#edit-proxy-url').setValue(url)
      await wrapper.findAll('button').find(button => button.text() === 'admin.proxies.applyUrl')!.trigger('click')
      const payload = await submit()
      expect(payload).toMatchObject({ host: 'proxy.example', port: 8080, username: 'old-user' })
      expect(payload).not.toHaveProperty('password')
    }
  )
})
