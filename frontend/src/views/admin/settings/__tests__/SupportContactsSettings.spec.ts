import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import zh from '@/i18n/locales/zh'
import type { SupportContact } from '@/api/supportContacts'
import SupportContactsSettings from '../SupportContactsSettings.vue'

const api = vi.hoisted(() => ({ getSupportContacts: vi.fn(), updateSupportContacts: vi.fn() }))
vi.mock('@/api/supportContacts', () => api)

describe('客服和群二维码管理', () => {
  it('同一渠道可分别批量上传两类二维码，保存后不会混在一起', async () => {
    api.getSupportContacts.mockResolvedValue([])
    api.updateSupportContacts.mockImplementation(async (value: SupportContact[]) => value)
    const wrapper = mount(SupportContactsSettings, {
      global: { plugins: [createPinia(), createI18n({ legacy: false, locale: 'zh', messages: { zh } })] },
    })
    await flushPromises()
    await wrapper.findAll('button').find(item => item.text() === '新增渠道')!.trigger('click')
    await wrapper.get('input[type="text"]').setValue('微信')
    await wrapper.get('textarea').setValue('客服账号与交流群')
    const files = wrapper.findAll<HTMLInputElement>('input[type="file"]')
    expect(files).toHaveLength(2)
    for (const [index, item] of files.entries()) {
      expect(item.attributes()).toHaveProperty('multiple')
      Object.defineProperty(item.element, 'files', {
        value: [new File([`${index}-1`], 'one.png', { type: 'image/png' }), new File([`${index}-2`], 'two.png', { type: 'image/png' })],
      })
      await item.trigger('change')
    }
    await vi.waitFor(() => expect(wrapper.findAll('img')).toHaveLength(4))
    await wrapper.findAll('button').find(item => item.text() === '保存联系方式')!.trigger('click')
    await flushPromises()
    const contacts = api.updateSupportContacts.mock.calls[0][0] as SupportContact[]
    expect(contacts).toHaveLength(1)
    expect(contacts[0].support_qrs).toHaveLength(2)
    expect(contacts[0].group_qrs).toHaveLength(2)
    expect(contacts[0].group_qrs).not.toEqual(contacts[0].support_qrs)
    expect(contacts[0]).toMatchObject({ name: '微信', text: '客服账号与交流群' })
    wrapper.unmount()
  })
})
