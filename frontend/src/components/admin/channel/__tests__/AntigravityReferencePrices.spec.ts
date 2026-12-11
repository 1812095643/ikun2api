import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import channelsAPI, { type ReferencePricesResult } from '@/api/admin/channels'
import AntigravityReferencePrices from '../AntigravityReferencePrices.vue'
import { exactTokenModels, fillReferencePrices, lookupReferences } from '../referencePrices'
import { createDefaultTimePricingForm, type PricingFormEntry } from '../types'

vi.mock('@/api/admin/channels', () => ({ default: { getAntigravityReferencePrices: vi.fn() } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, args?: unknown) => `${key} ${JSON.stringify(args ?? {})}` }) }))
const lookup = vi.mocked(channelsAPI.getAntigravityReferencePrices)
afterEach(() => vi.resetAllMocks())

function rule(...models: string[]): PricingFormEntry {
  return {
    models, billing_mode: 'token', input_price: null, output_price: null, cache_write_price: null,
    cache_read_price: null, image_input_price: null, image_output_price: null,
    per_request_price: null, intervals: [], time_pricing: createDefaultTimePricingForm(),
  }
}
const example: ReferencePricesResult = {
  prices: { one: { source: 'google', matched_model: 'official-one', input_price: 0.000002, cache_read_price: 0 } }, missing: ['two'],
}

describe('channel reference price drafts', () => {
  it('partitions only compatible blank-field updates within the original rule, isolating nested settings', () => {
    const entry = { ...rule('one', 'two', 'three', 'missing', 'unchanged-*'), input_price: '0', output_price: '4',
      intervals: [{ min_tokens: 100, max_tokens: null, tier_label: 'tier', input_price: 5, output_price: null,
        cache_write_price: null, cache_read_price: null, input_multiplier: null, output_multiplier: null,
        cache_write_multiplier: null, cache_read_multiplier: null, per_request_price: null, sort_order: 0 }],
      time_pricing: { timezone: 'UTC', weekdays_only: true, periods: [{ start_time: '10:00', end_time: '16:00', multiplier: '1.50' }] },
      fast_multiplier: 2, flex_multiplier: '0.5', reasoning_effort_multipliers: { high: 3 } }
    const other = rule('another')
    const nonToken = { ...rule('per-call'), billing_mode: 'per_request' as const, per_request_price: '2.25' }
    const { updated, filled } = fillReferencePrices([entry, other, nonToken], new Map([
      ['one', { source: 'catalog', matched_model: 'one', input_price: 1e-6, cache_read_price: 0 }],
      ['two', { source: 'google', matched_model: 'base', output_price: 9e-6, cache_read_price: 0 }],
      ['three', { source: 'google', matched_model: 'three', cache_read_price: 5e-8 }],
    ]))
    expect(filled).toBe(3)
    expect(updated.map(e => e.models)).toEqual([['one', 'two'], ['three'], ['missing', 'unchanged-*'], ['another'], ['per-call']])
    expect(updated.slice(0, 3).map(e => e.cache_read_price)).toEqual([0, 0.05, null])
    expect(updated.slice(0, 3).every(e => e.input_price === '0' && e.output_price === '4' && e.cache_write_price === null)).toBe(true)
    for (const e of updated.slice(0, 3)) expect(e).toMatchObject({ intervals: entry.intervals, time_pricing: entry.time_pricing,
      fast_multiplier: 2, flex_multiplier: '0.5', reasoning_effort_multipliers: { high: 3 } })
    expect(updated[0].time_pricing.periods[0]).not.toBe(updated[1].time_pricing.periods[0])
    expect(updated[0].intervals[0]).not.toBe(updated[1].intervals[0])
    expect(updated[3]).toBe(other)
    expect(updated[4]).toBe(nonToken)
    expect(entry.cache_read_price).toBeNull()
    expect(exactTokenModels([entry, rule('one'), nonToken])).toEqual(['one', 'two', 'three', 'missing'])
  })

  it('保留人民币单价、零价及拆分后每条规则的独立配置', () => {
    const cny = { ...rule('renminbi'), pricing_options: { currency: 'CNY' as const, cny_per_usd: 7.2 } }
    const usd = { ...rule('one', 'two'), output_price: 0, pricing_options: { currency: 'USD' as const } }
    const found = new Map<string, typeof example.prices.one>([
      ['renminbi', example.prices.one], ['one', example.prices.one],
    ])
    const { updated } = fillReferencePrices([cny, usd], found)
    expect(exactTokenModels([cny, usd])).toEqual(['one', 'two'])
    expect(updated[0]).toBe(cny)
    expect(updated[1].output_price).toBe(0)
    expect(updated[1].pricing_options).not.toBe(updated[2].pricing_options)
  })

  it('shows missing IDs and provenance, applies only through a draft event, without an account or proxy', async () => {
    lookup.mockResolvedValue(example)
    const entries = [rule('one', 'two')]
    const wrapper = mount(AntigravityReferencePrices, { props: { entries } })
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(lookup).toHaveBeenCalledWith(['one', 'two'], expect.any(AbortSignal))
    expect(wrapper.emitted('update:entries')?.[0]?.[0]).toEqual([
      { ...rule('one'), input_price: 2, cache_read_price: 0 }, rule('two'),
    ])
    expect(wrapper.text()).toContain('official-one')
    expect(wrapper.text()).toContain('referenceSource_google')
    expect(wrapper.text()).toContain('referenceUnknown')
    expect(wrapper.text()).toContain('two')
    expect(entries).toEqual([rule('one', 'two')])
  })

  it('discards a pending result when the draft changes or closes', async () => {
    for (const close of [false, true]) {
      let resolve!: (response: ReferencePricesResult) => void
      lookup.mockImplementationOnce(() => new Promise(r => { resolve = r }))
      const wrapper = mount(AntigravityReferencePrices, { props: { entries: [rule('one', 'two')] } })
      await wrapper.get('button').trigger('click')
      if (close) wrapper.unmount()
      else await wrapper.setProps({ entries: [{ ...rule('one', 'two'), input_price: '7' }] })
      resolve(example)
      await flushPromises()
      expect(wrapper.emitted('update:entries')).toBeUndefined()
      if (!close) expect(wrapper.text()).toContain('referenceChanged')
    }
  })

  it('chunks more than 512 unique IDs and never applies a successful first chunk if the second fails', async () => {
    const ids = Array.from({ length: 513 }, (_, i) => `model-${i}`)
    lookup.mockResolvedValueOnce({ prices: { [ids[0]]: example.prices.one }, missing: ids.slice(1, 512) })
      .mockRejectedValueOnce(new Error('lookup unavailable'))
    const wrapper = mount(AntigravityReferencePrices, { props: { entries: ids.map(id => rule(id)) } })
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(lookup.mock.calls.map(([batch]) => batch.length)).toEqual([512, 1])
    expect(wrapper.emitted('update:entries')).toBeUndefined()
    expect(wrapper.get('[role="alert"]').exists()).toBe(true)
  })

  it('rejects unaccounted IDs and malformed reference fields rather than fabricating free prices', async () => {
    const signal = new AbortController().signal
    for (const result of [ { prices: {}, missing: [] }, { prices: { one: { ...example.prices.one, input_price: -1 } }, missing: [] } ]) {
      await expect(lookupReferences(['one'], signal, async () => result as ReferencePricesResult)).rejects.toThrow()
    }
  })
})
