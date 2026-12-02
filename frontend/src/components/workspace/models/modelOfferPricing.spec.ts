import { describe, expect, it } from 'vitest'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { modelOfferReferenceSummary, modelOfferSummary, modelOfferTokenLevels, offerPaidPrice } from './modelOfferPricing'
import { modelGatewayProtocols } from './modelGatewayProtocols'

const group = { platform: 'openai', rate_multiplier: 2, user_rate_multiplier: 1.5 } as ModelPlazaGroup
const model = {
  name: 'gpt-4o-mini', platform: 'openai',
  pricing: { billing_mode: 'token', input_price: .000001, output_price: .000003, cache_read_price: .00000025,
    intervals: [{ min_tokens: 0, max_tokens: 120000, input_multiplier: 1 }, { min_tokens: 120000, max_tokens: null, input_multiplier: 2 }] },
  official_pricing: { input_price: .000009, output_price: .000009, cache_write_price: null, cache_read_price: null },
} as unknown as PlazaModel

describe('模型抽屉和价目表', () => {
  it('按实付倍率展示基础档、阶梯和分时价格，参考价不参与实付', () => {
    const offer = { group, model }
    expect(modelOfferSummary(group, model)).toMatchObject({ input: '$1.50', output: '$4.50', cacheRead: '$0.375', hasLevels: true })
    expect(offerPaidPrice(offer, modelOfferTokenLevels(model)[1].terms.input_price, 1_000_000, 'usd', 0, 1.5)).toBe('$4.50')
    expect(modelOfferTokenLevels(model, true)[0].terms.cache_read_price).toBeNull()
    expect(modelOfferSummary(group, { ...model, official_pricing: null })).toEqual(modelOfferSummary(group, model))
    expect(modelOfferSummary(group, model, 'cny', 0.5)).toMatchObject({ input: '¥3.00' })
  })

  it('区分图片和视频独立倍率，不把单价换成 Token', () => {
    const offerGroup = { ...group, image_rate_independent: true, image_rate_multiplier: 0, video_rate_independent: true, video_rate_multiplier: 4 }
    for (const [mode, price] of [['image', '$0.00'], ['video', '$0.80']] as const) {
      const offerModel = { ...model, pricing: { ...model.pricing!, billing_mode: mode, per_request_price: 0.2, intervals: [] } }
      expect(modelOfferSummary(offerGroup, offerModel)).toMatchObject({ mode, unit: price })
    }
  })

  it('外层价目表区分原价和未乘倍率的渠道基价，不填补官方缺失项', () => {
    expect(modelOfferReferenceSummary(model)).toMatchObject({
      source: 'original', input: '$9.00', output: '$9.00', cacheRead: '—', cacheWrite: '—',
    })
    expect(modelOfferReferenceSummary({ ...model, official_pricing: null })).toMatchObject({
      source: 'channelBaseShort', input: '$1.00', output: '$3.00', cacheRead: '$0.25',
    })
    const perRequest = { ...model, pricing: { ...model.pricing!, billing_mode: 'per_request' as const, per_request_price: 0.02 } }
    expect(modelOfferReferenceSummary(perRequest)).toMatchObject({ source: 'original', input: '—', output: '—' })
  })

  it('只显示网关入口，BPS 不会标成支持 Chat Completions', () => {
    const result = modelGatewayProtocols({ group: { ...group, platform: 'openai_bps' }, model })
    expect(result.map(item => item.path)).toEqual(['/v1/responses'])
    expect(modelGatewayProtocols({ group, model: { ...model, name: 'gpt-image-1' } }).map(item => item.path)).toEqual(['/v1/images/generations'])
  })
})
