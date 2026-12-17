import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ProxiesView from '../ProxiesView.vue'

const { list, update, getAllWithCount } = vi.hoisted(() => ({ list: vi.fn(), update: vi.fn(), getAllWithCount: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { proxies: { list, update, getAllWithCount } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))
const mountView = () => mount(ProxiesView, {
  global: { stubs: {
    AppLayout: { template: '<div><slot /></div>' },
    TablePageLayout: { template: '<div><slot name="table" /></div>' },
    DataTable: { inheritAttrs: false, props: ['data'], template: '<div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div>' },
    UsageSettingsMenu: true, ADropdown: true, ASelect: { template: '<div />' }, UsagePagination: true, ADatePicker: { template: '<div />' },
    AccountDrawer: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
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
    await wrapper.get('#proxy-password').setValue('temporary')
    await wrapper.get('#proxy-password').setValue('')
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
    await wrapper.get('#proxy-password').setValue(' new-password ')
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
  async function paste(text: string) {
    await wrapper.get('#edit-proxy-url').trigger('paste', { clipboardData: { getData: () => text } })
    await flushPromises()
  }

  it.each([
    ['192.0.2.5', { host: '192.0.2.5' }],
    ['[2001:db8::1]:3128', { host: '2001:db8::1', port: 3128 }],
    ['2001:db8::7', { host: '2001:db8::7' }],
    ['edge.example:1080', { host: 'edge.example', port: 1080 }],
    ['192.0.2.5:8000:test:p:ss', { host: '192.0.2.5', port: 8000, username: 'test', password: 'p:ss' }],
    ['socks5h://a%40b:p%3Ass@[2001:db8::5]:1080', { protocol: 'socks5h', host: '2001:db8::5', port: 1080, username: 'a@b', password: 'p:ss' }]
  ])('粘贴 %s 仅更新当前代理的连接字段', async (text, fields) => {
    await edit()
    await paste(text)
    expect(update).toHaveBeenCalledTimes(1)
    expect(update).toHaveBeenCalledWith(9, fields)
    expect(wrapper.find('#edit-proxy-form').exists()).toBe(false)
  })

  it.each(['192.0.2.9\n192.0.2.8', 'http://bad:65536', '999.0.0.1', 'ftp://edge:21', 'not an ip'])('不提交粘贴的异常内容 %s', async text => {
    await edit()
    await paste(text)
    expect(update).not.toHaveBeenCalled()
    expect(wrapper.get<HTMLInputElement>('#proxy-host').element.value).toBe('proxy.example')
  })

  it('清除认证或已有草稿时等管理员保存', async () => {
    await edit()
    await paste('https://new.example:443')
    expect(update).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.proxies.clearsAuth')
    await wrapper.get('#proxy-name').setValue('changed')
    await paste('192.0.2.9')
    expect(update).not.toHaveBeenCalled()
    expect(await submit()).toMatchObject({ name: 'changed', host: '192.0.2.9', port: 443, username: '', password: '' })
  })

})
