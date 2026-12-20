import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AuditPolicyDrawer from '../AuditPolicyDrawer.vue'

const mocks = vi.hoisted(() => ({ getSettings: vi.fn(), updateSettings: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/admin/settings', () => ({ getSettings: mocks.getSettings, updateSettings: mocks.updateSettings }))
vi.mock('@/api/admin', () => ({ adminAPI: {} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: mocks.showSuccess }) }))
vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

function mountDrawer() {
  return mount(AuditPolicyDrawer, {
    global: {
      stubs: {
        BusinessDrawer: { template: '<div><slot /><slot name="footer" /></div>' },
        OpenAIFastPolicyUserSelector: true,
      },
    },
  })
}

describe('安全审计通用设置', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    mocks.getSettings.mockResolvedValue({
      risk_control_enabled: true,
      cyber_policy_user_allowlist: '7,12',
      cyber_session_block_enabled: false,
      cyber_session_block_ttl_seconds: 1800,
      audit_log_retention_days: 90,
    })
    mocks.updateSettings.mockResolvedValue({})
  })

  it('只提交改动，保留 0 天的永久保留语义', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    const retention = wrapper.get<HTMLInputElement>('input#audit-operation-retention')
    expect(retention.element.value).toBe('90')
    expect(mocks.updateSettings).not.toHaveBeenCalled()

    await retention.setValue('0')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateSettings.mock.calls).toEqual([[{ audit_log_retention_days: 0 }]])
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('打开会话屏蔽时带入原时长，启用开关不会重写时长或总开关', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    expect(wrapper.find('input#audit-session-block-duration').exists()).toBe(false)

    await wrapper.get('button#audit-session-block').trigger('click')
    expect(wrapper.get<HTMLInputElement>('input#audit-session-block-duration').element.value).toBe('1800')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.updateSettings.mock.calls).toEqual([[{ cyber_session_block_enabled: true }]])
    wrapper.unmount()
  })
})
