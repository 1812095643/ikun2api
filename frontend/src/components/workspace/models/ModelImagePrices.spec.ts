import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import ModelOfferPricing from './ModelOfferPricing.vue'
import ModelPriceList from './ModelPriceList.vue'

vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key.split('.').at(-1), locale: { value: 'zh' } }),
}))

const group = { id: 93, name: 'Adobe', platform: 'openai', rate_multiplier: 3, user_rate_multiplier: 5,
  image_rate_independent: true, image_rate_multiplier: 2 } as ModelPlazaGroup
const image = {
  name: 'gpt-image-2.6-sunburst', platform: 'openai', official_pricing: null,
  pricing: { billing_mode: 'image', per_request_price: 0.14859 },
  image_price_tiers: [{ quality: 'low', unit_price: 0.11141 }, { quality: 'medium', unit_price: 0.14859 },
    { quality: 'max', unit_price: 0.27859 }, { quality: 'default', unit_price: 0.14859 }],
} as PlazaModel

describe('模型广场的图片价格', () => {
  it('价目表和抽屉都显示质量档的实付单价，使用生图独立倍率', () => {
    const list = mount(ModelPriceList, { props: { groups: [{ ...group, models: [image] }], currency: 'cny', creditsPerCny: 1 } })
    const drawer = mount(ModelOfferPricing, { props: { offer: { group, model: image }, currency: 'cny', creditsPerCny: 1 },
      global: { plugins: [createPinia()] } })
    for (const wrapper of [list, drawer]) {
      expect(wrapper.text()).toContain('¥0.22282')
      expect(wrapper.text()).toContain('¥0.29718')
      expect(wrapper.text()).toContain('¥0.55718')
      expect(wrapper.text()).toContain('default')
      wrapper.unmount()
    }
  })

  it('分辨率固定价显示零元，并与同时存在的质量档分列', () => {
    const model = { ...image, image_price_tiers: [
      { resolution: '1K', unit_price: 0 }, { resolution: '4K', quality: 'high' as const, unit_price: 0.27859 },
    ] }
    const drawer = mount(ModelOfferPricing, { props: { offer: { group, model }, currency: 'usd' }, global: { plugins: [createPinia()] } })
    expect(drawer.get('thead').text()).toContain('imageResolution')
    expect(drawer.get('thead').text()).toContain('imageQuality')
    expect(drawer.findAll('tbody tr')[0].text()).toContain('1Kfixed$0.00')
    expect(drawer.findAll('tbody tr')[1].text()).toContain('4Khigh$0.55718')
    drawer.unmount()
  })

  it('官 Key 按 Token 展示图片和缓存价格，并使用分组倍率', () => {
    const channelPrice = { input_price: 8e-6, output_price: 30e-6, cache_read_price: 2e-6 }
    const model = {
      ...image, pricing: { billing_mode: 'token', input_price: 5e-6, output_price: 0, cache_read_price: 1.25e-6 },
      image_token_pricing: channelPrice,
      official_pricing: { input_price: 5e-6, output_price: null, cache_read_price: 1.25e-6, image_token_pricing: channelPrice },
    } as PlazaModel
    const drawer = mount(ModelOfferPricing, {
      props: { offer: { group: { ...group, user_rate_multiplier: 5 }, model }, currency: 'usd' },
      global: { plugins: [createPinia()] },
    })
    expect(drawer.text()).toContain('imageTokenInput$40.00$8.00')
    expect(drawer.text()).toContain('imageTokenOutput$150.00$30.00')
    expect(drawer.text()).toContain('imageTokenCacheRead$10.00$2.00')
    drawer.unmount()
  })
})
