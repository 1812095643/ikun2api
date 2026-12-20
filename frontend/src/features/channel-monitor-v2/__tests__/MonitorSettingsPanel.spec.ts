import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { MonitorConfig } from '@/api/channelMonitorV2'
import ChannelMonitorView from '@/views/admin/ChannelMonitorView.vue'

const { getConfig, updateConfig, getGroups, settings, notify } = vi.hoisted(() => ({
  getConfig: vi.fn(), updateConfig: vi.fn(), getGroups: vi.fn(), notify: vi.fn(),
  settings: { channel_monitor_enabled: true },
}))

vi.mock('@/api/channelMonitorV2', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/api/channelMonitorV2')>(), getConfig, updateConfig,
}))
vi.mock('@/api/admin', () => ({
  adminAPI: { groups: { getAllIncludingInactive: getGroups } },
}))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: settings, showSuccess: notify }),
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, te: () => false }),
}))

function config(): MonitorConfig {
  return {
    version: 7, enabled: true, refresh_interval_seconds: 60,
    hide_throughput: true, hide_user_ranking: false,
    platforms: [{ platform: 'openai', enabled: true, models: ['gpt-test'] }],
    group_ids: [12], ignored_error_categories: [],
    health_thresholds: {
      minimum_sample: 50, warning_error_rate: 0.05, critical_error_rate: 0.2,
      target_ttft_ms: 3000, warning_ttft_ms: 3000, critical_ttft_ms: 10000,
      warning_cache_rate: 0, critical_cache_rate: 0, error_weight: 0.6, ttft_weight: 0.2, cache_weight: 0.2,
    },
  }
}

async function mountPage() {
  const wrapper = mount(ChannelMonitorView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        RouterLink: { template: '<a><slot /></a>' },
        PlatformBrandIcon: true,
        BusinessDrawer: { props: ['open'], template: '<section v-if="open"><slot /><slot name="footer" /></section>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

function button(wrapper: Awaited<ReturnType<typeof mountPage>>, key: string) {
  const result = wrapper.findAll('button').find(node => node.text() === key)
  if (!result) throw new Error(`Missing button: ${key}`)
  return result
}

describe('管理员渠道监控', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    settings.channel_monitor_enabled = true
    getConfig.mockResolvedValue(config())
    updateConfig.mockImplementation(async (payload: MonitorConfig) => ({ ...payload, version: payload.version + 1 }))
    getGroups.mockResolvedValue([{ id: 12, name: '文本分组', platform: 'openai' }])
  })

  it('总开关关闭仍能保存可见性，不显示用户状态入口', async () => {
    settings.channel_monitor_enabled = false
    const wrapper = await mountPage()
    expect(getConfig).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('channelMonitorV2.settings.platformsTitle')
    expect(wrapper.text()).toContain('channelMonitorV2.settings.featureOff')
    expect(wrapper.text()).not.toContain('channelMonitorV2.settings.viewStatus')
    expect(wrapper.get('#monitor-hide-throughput').attributes('aria-checked')).toBe('true')
    await wrapper.get('#monitor-hide-throughput').trigger('click')
    await wrapper.get('#monitor-hide-ranking').trigger('click')
    await button(wrapper, 'common.save').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({ hide_throughput: false, hide_user_ranking: true }))
    wrapper.unmount()
  })

  it('保存失败后保留输入，允许直接重试并保留监控口径', async () => {
    updateConfig.mockRejectedValueOnce({ status: 503 })
    getGroups.mockRejectedValueOnce(new Error('groups unavailable'))
    const wrapper = await mountPage()
    const models = wrapper.get<HTMLTextAreaElement>('textarea.monitor-model-input')
    await models.setValue('gpt-test，gpt-new,gpt-test')
    await button(wrapper, 'common.save').trigger('click')
    await flushPromises()
    expect(models.element.value).toBe('gpt-test，gpt-new,gpt-test')
    expect(getConfig).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('channelMonitorV2.settings.groupsLoadError')
    await button(wrapper, 'common.save').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenLastCalledWith(expect.objectContaining({
      version: 7, group_ids: [12], ignored_error_categories: [],
      platforms: [{ platform: 'openai', enabled: true, models: ['gpt-new', 'gpt-test'] }],
      health_thresholds: expect.objectContaining({ warning_cache_rate: 0, critical_cache_rate: 0 }),
    }))
    expect(notify).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('抽屉取消不改草稿，应用后才随主配置保存', async () => {
    const wrapper = await mountPage()
    const editErrors = wrapper.get('.monitor-scoring .monitor-detail-row button')
    await editErrors.trigger('click')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await button(wrapper, 'common.cancel').trigger('click')
    expect(button(wrapper, 'common.save').attributes('disabled')).toBeDefined()
    await editErrors.trigger('click')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await button(wrapper, 'common.apply').trigger('click')
    expect(updateConfig).not.toHaveBeenCalled()
    await button(wrapper, 'common.save').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({ ignored_error_categories: ['content_policy'] }))
    wrapper.unmount()
  })
})
