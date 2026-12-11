import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en/user'
import zh from '@/i18n/locales/zh/user'

import TokenUsageTrend from '../TokenUsageTrend.vue'

vi.mock('vue-chartjs', () => ({
  Line: {
    name: 'Line',
    props: ['data', 'options'],
    template: '<div class="chart-data">{{ JSON.stringify(data) }}</div>',
  },
}))

function chartI18n(locale: 'en' | 'zh' = 'en') {
  return createI18n({ legacy: false, locale, fallbackLocale: false, messages: { en, zh } })
}

describe('TokenUsageTrend', () => {
  it('calculates cache hit rate against all prompt tokens', () => {
    const wrapper = mount(TokenUsageTrend, {
      props: {
        trendData: [
          {
            date: '2026-05-08',
            requests: 1,
            input_tokens: 500,
            output_tokens: 100,
            cache_creation_tokens: 0,
            cache_read_tokens: 1500,
            cost: 0.01,
            actual_cost: 0.005,
          },
        ],
      },
      global: {
        plugins: [chartI18n()],
        stubs: {
          LoadingSpinner: true,
        },
      },
    })

    const chartData = JSON.parse(wrapper.find('.chart-data').text())
    const hitRateDataset = chartData.datasets.find(
      (ds: any) => ds.yAxisID === 'yPercent'
    )
    // Hit rate = 1500 / (500 + 1500 + 0) * 100 = 75%
    expect(hitRateDataset.data[0]).toBe(75)
  })

  it('returns 0 hit rate when all prompt tokens are zero', () => {
    const wrapper = mount(TokenUsageTrend, {
      props: {
        trendData: [
          {
            date: '2026-05-08',
            requests: 0,
            input_tokens: 0,
            output_tokens: 0,
            cache_creation_tokens: 0,
            cache_read_tokens: 0,
            cost: 0,
            actual_cost: 0,
          },
        ],
      },
      global: {
        plugins: [chartI18n()],
        stubs: {
          LoadingSpinner: true,
        },
      },
    })

    const chartData = JSON.parse(wrapper.find('.chart-data').text())
    const hitRateDataset = chartData.datasets.find(
      (ds: any) => ds.yAxisID === 'yPercent'
    )
    expect(hitRateDataset.data[0]).toBe(0)
  })

  it('includes cache_creation_tokens in denominator for Anthropic models', () => {
    const wrapper = mount(TokenUsageTrend, {
      props: {
        trendData: [
          {
            date: '2026-05-08',
            requests: 1,
            input_tokens: 200,
            output_tokens: 50,
            cache_creation_tokens: 300,
            cache_read_tokens: 500,
            cost: 0.02,
            actual_cost: 0.01,
          },
        ],
      },
      global: {
        plugins: [chartI18n()],
        stubs: {
          LoadingSpinner: true,
        },
      },
    })

    const chartData = JSON.parse(wrapper.find('.chart-data').text())
    const hitRateDataset = chartData.datasets.find(
      (ds: any) => ds.yAxisID === 'yPercent'
    )
    // Hit rate = 500 / (200 + 500 + 300) * 100 = 50%
    expect(hitRateDataset.data[0]).toBe(50)
  })

  it('renders the title, legend and tooltip from the public locale and updates them on language change', async () => {
    const i18n = chartI18n('zh')
    const wrapper = mount(TokenUsageTrend, {
      props: {
        trendData: [{
          date: '2026-12-07 11:00:00',
          requests: 1,
          input_tokens: 100,
          output_tokens: 50,
          cache_creation_tokens: 40,
          cache_read_tokens: 60,
          cost: 0.02,
          actual_cost: 0.01,
        }],
      },
      global: { plugins: [i18n] },
    })
    const series = () => JSON.parse(wrapper.get('.chart-data').text()).datasets
    const tooltip = () => wrapper.getComponent({ name: 'Line' }).props('options').plugins.tooltip.callbacks

    expect(wrapper.get('h3').text()).toBe('使用趋势')
    expect(series().map((dataset: { label: string }) => dataset.label))
      .toEqual(['输入', '输出', '缓存创建', '缓存读取', '缓存命中率'])
    expect(tooltip().title([{ dataIndex: 0 }])).toBe('2026-12-07 11:00:00')
    expect(tooltip().footer([{ dataIndex: 0 }])).toContain('实际:')

    i18n.global.locale.value = 'en'
    await wrapper.vm.$nextTick()
    expect(wrapper.get('h3').text()).toBe('Usage trend')
    expect(series()[0].label).toBe('Input')
    expect(tooltip().footer([{ dataIndex: 0 }])).toContain('Actual:')
  })
})
