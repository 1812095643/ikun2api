import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Channel, CreateChannelRequest, UpdateChannelRequest } from '@/api/admin/channels'
import { mountChannelPricing as mountView, clickChannelButton as clickButton, chooseChannelTab, selectChannelGroup } from './channelPricingTestHelpers'
import PricingEntryCard from '@/components/admin/channel/PricingEntryCard.vue'

const { list, create, update, getGroups, showError } = vi.hoisted(() => ({
  list: vi.fn(), create: vi.fn(), update: vi.fn(), getGroups: vi.fn(), showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    channels: { list, create, update },
    groups: { getAllIncludingInactive: getGroups },
    settings: { getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false }) }
  }
}))
vi.mock('@/api/admin/channels', () => ({
  default: { getModelDefaultPricing: vi.fn().mockResolvedValue({ found: false }) }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } })
}))

type View = ReturnType<typeof mountView>

function multiplierInput(wrapper: View) {
  return wrapper.findAll('label')
    .find(label => label.text() === 'admin.channels.form.ultrafastMultiplier')!
    .element.querySelector('input')!
}

function makeChannel(): Channel {
  return {
    id: 1, name: 'Ultra Fast channel', description: '', status: 'active',
    billing_model_source: 'channel_mapped', restrict_models: false,
    features_config: {}, group_ids: [22], model_pricing: [], model_mapping: {},
    apply_pricing_to_account_stats: false, account_stats_pricing_rules: [],
    created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
  }
}

describe('ChannelsView Ultra Fast pricing', () => {
  let stored: Channel[]

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    stored = []
    list.mockImplementation(async () => ({ items: stored, total: stored.length }))
    getGroups.mockResolvedValue([{ id: 22, name: 'OpenAI group', platform: 'openai', rate_multiplier: 1 }])
    create.mockImplementation(async (request: CreateChannelRequest) => {
      stored = [{ ...makeChannel(), ...request } as Channel]
      return stored[0]
    })
    update.mockImplementation(async (_id: number, request: UpdateChannelRequest) => {
      stored = [{ ...stored[0], ...request } as Channel]
      return stored[0]
    })
  })

  async function createPricingForm() {
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'admin.channels.createChannel')
    await wrapper.get('input[required]').setValue('Ultra Fast channel')
    await clickButton(wrapper, 'admin.groups.platforms.openai')
    await chooseChannelTab(wrapper, 'admin.groups.platforms.openai')
    await selectChannelGroup(wrapper, 22)
    await clickButton(wrapper, 'admin.channels.workspace.addPricing')
    await flushPromises()
    const modelInput = wrapper.get('input[placeholder="admin.channels.form.modelsPlaceholder"]')
    await modelInput.setValue('gpt-6-astra')
    await modelInput.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    return wrapper
  }

  async function setMultiplier(wrapper: View, value: string) {
    multiplierInput(wrapper).value = value
    multiplierInput(wrapper).dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
  }

  it('persists, reopens, updates and clears the multiplier through the real pricing card', async () => {
    const wrapper = await createPricingForm()
    await setMultiplier(wrapper, '3')
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    expect(showError).not.toHaveBeenCalled()
    expect(create).toHaveBeenCalledOnce()
    expect(create.mock.calls[0][0].model_pricing[0].ultrafast_multiplier).toBe(3)

    for (const [previous, next] of [['3', '1.25'], ['1.25', '']]) {
      await clickButton(wrapper, 'common.edit')
      await chooseChannelTab(wrapper, 'admin.groups.platforms.openai')
      expect(multiplierInput(wrapper).value).toBe(previous)
      await setMultiplier(wrapper, next)
      await wrapper.get('#channel-form').trigger('submit')
      await flushPromises()
      expect(showError).not.toHaveBeenCalled()
      expect(update.mock.lastCall![1].model_pricing[0].ultrafast_multiplier).toBe(next ? Number(next) : null)
    }
    await clickButton(wrapper, 'common.edit')
    await chooseChannelTab(wrapper, 'admin.groups.platforms.openai')
    expect(multiplierInput(wrapper).value).toBe('')
    wrapper.unmount()
  })

  it('下游生效开关关闭和开启后，刷新页面重开仍保留已保存状态', async () => {
    let wrapper = await createPricingForm()
    for (const enabled of [false, true]) {
      await wrapper.get('input[data-test="pricing-downstream-scope"]').setValue(enabled)
      await wrapper.get('#channel-form').trigger('submit')
      await flushPromises()
      const request = enabled ? update.mock.lastCall![1] : create.mock.lastCall![0]
      expect(request.model_pricing[0].apply_to_downstream).toBe(enabled)
      expect(showError).not.toHaveBeenCalled()

      wrapper.unmount()
      wrapper = mountView()
      await flushPromises()
      await clickButton(wrapper, 'common.edit')
      await chooseChannelTab(wrapper, 'admin.groups.platforms.openai')
      expect(wrapper.get<HTMLInputElement>('input[data-test="pricing-downstream-scope"]').element.checked).toBe(enabled)
    }
    wrapper.unmount()
  })

  it('只编辑渠道名称时，保留已有定价及账号统计规则的下游范围', async () => {
    const pricing = {
      platform: 'openai', models: ['gpt-6-astra'], billing_mode: 'token' as const,
      apply_to_downstream: false, intervals: [], time_pricing: null,
      input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null, per_request_price: null
    }
    stored = [{
      ...makeChannel(), model_pricing: [pricing],
      account_stats_pricing_rules: [{ name: '本地回归规则', group_ids: [22], account_ids: [], pricing: [pricing] }]
    }]
    const wrapper = mountView()
    await flushPromises()
    await clickButton(wrapper, 'common.edit')
    await chooseChannelTab(wrapper, 'admin.channels.form.basicSettings')
    await wrapper.get('input[required]').setValue('仅修改渠道名称')
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    expect(showError).not.toHaveBeenCalled()
    expect(update.mock.lastCall![1]).toEqual({ name: '仅修改渠道名称' })
    expect(stored[0].model_pricing[0].apply_to_downstream).toBe(false)
    expect(stored[0].account_stats_pricing_rules[0].pricing[0].apply_to_downstream).toBe(false)
    wrapper.unmount()
  })

  it('通过模型搜索进入规则，同时保留组合分组绑定', async () => {
    getGroups.mockResolvedValue([{ id: 99, name: '混合分组', platform: 'composite', rate_multiplier: 1 }])
    stored = [{
      ...makeChannel(),
      group_ids: [99],
      model_pricing: [{
        platform: 'openai', models: ['gpt-6-astra'], billing_mode: 'token',
        intervals: [], time_pricing: null, input_price: null, output_price: null,
        cache_write_price: null, cache_read_price: null, image_input_price: null,
        image_output_price: null, per_request_price: null,
      }],
    }]
    const wrapper = mountView()
    await flushPromises()
    const search = wrapper.get('input[placeholder="admin.channels.workspace.search"]')
    await search.setValue('gpt-6-astra')
    await search.trigger('keydown', { key: 'Enter', keyCode: 13 })
    await flushPromises()
    expect(list.mock.lastCall![2]).toMatchObject({ search: 'gpt-6-astra' })
    await clickButton(wrapper, 'common.edit')
    expect(wrapper.findAll('#channel-platform-tabs [role="tab"]').map(tab => tab.text())).toEqual([
      'admin.channels.form.basicSettings', 'admin.groups.platforms.openai',
    ])
    expect(wrapper.get('.pricing-rule-toggle').attributes('aria-expanded')).toBe('true')
    await setMultiplier(wrapper, '2')
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    expect(update.mock.lastCall![1]).not.toHaveProperty('group_ids')
    expect(stored[0].group_ids).toEqual([99])
    expect(stored[0].model_pricing[0].ultrafast_multiplier).toBe(2)
    wrapper.unmount()
  })

  it.each(['0', '-1'])('rejects a non-positive multiplier %s before sending a request', async value => {
    const wrapper = await createPricingForm()
    await setMultiplier(wrapper, value)
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('.channel-form-error').text()).toContain('admin.channels.form.multiplierPositive')
    expect(create).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows Ultra Fast only for OpenAI channel pricing', async () => {
    const wrapper = await createPricingForm()
    const entry = wrapper.findComponent(PricingEntryCard).props('entry')
    for (const [platform, enabled, visible] of [
      ['openai', true, true], ['anthropic', true, false], ['openai', false, false]
    ] as const) {
      const card = mount(PricingEntryCard, { props: { entry, platform, enableTierMultipliers: enabled } })
      expect(card.text().includes('admin.channels.form.ultrafastMultiplier')).toBe(visible)
      card.unmount()
    }
    wrapper.unmount()
  })
})
