import { flushPromises, mount } from '@vue/test-utils'
import { shallowRef } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AffiliateView from '../AffiliateView.vue'

const { appStoreState, copyToClipboard, getAffiliateDetail } = vi.hoisted(() => ({
  appStoreState: { siteName: 'Preview site', cachedPublicSettings: null as null | { affiliate_promo_template: string } },
  copyToClipboard: vi.fn(),
  getAffiliateDetail: vi.fn(),
}))

vi.mock('@/api/user', () => ({
  default: {
    getAffiliateDetail,
    transferAffiliateQuota: vi.fn(),
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    ...appStoreState,
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    refreshUser: vi.fn(),
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, values?: Record<string, string>) => values ? `${key} ${JSON.stringify(values)}` : key,
      locale: shallowRef('zh-CN'),
    }),
  }
})

describe('AffiliateView', () => {
  const affiliateCode = 'affiliate-code-that-is-long-enough-to-overflow-a-mobile-viewport'

  beforeEach(() => {
    vi.clearAllMocks()
    appStoreState.siteName = 'Preview site'
    appStoreState.cachedPublicSettings = null
    copyToClipboard.mockResolvedValue(true)
    getAffiliateDetail.mockResolvedValue({
      user_id: 1,
      aff_code: affiliateCode,
      inviter_id: null,
      aff_count: 0,
      aff_quota: 0,
      aff_frozen_quota: 0,
      aff_history_quota: 0,
      effective_rebate_rate_percent: 10,
      invitees: [],
    })
  })

  it('shows both commissions outside the discount scope without advertising a discount', async () => {
    getAffiliateDetail.mockResolvedValueOnce({
      user_id: 1, aff_code: affiliateCode, aff_count: 0, aff_quota: 0, aff_history_quota: 0, aff_frozen_quota: 0,
      effective_rebate_rate_percent: 20, invitees: [],
      recharge_rates: { first_rebate_percent: 16, repeat_rebate_percent: 3 },
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, 'i18n-t': true } },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('affiliate.firstRecharge.firstRate')
    expect(wrapper.text()).toContain('affiliate.firstRecharge.inviterReward {"rate":16}')
    expect(wrapper.text()).toContain('affiliate.firstRecharge.followup {"rate":3}')
    expect(wrapper.text()).not.toContain('affiliate.firstRecharge.headline')
    await wrapper.get('[data-test="affiliate-copy-promo"]').trigger('click')
    expect(copyToClipboard.mock.calls[0][0]).not.toContain('affiliate.firstRecharge')
    wrapper.unmount()
  })

  it('copies the complete code, link and ready-to-share invitation', async () => {
    const wrapper = mount(AffiliateView, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          'i18n-t': { template: '<span><slot name="rate" /></span>' },
        },
      },
    })

    await flushPromises()

    const link = `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`
    const linkField = wrapper.get<HTMLInputElement>('input[id$="-link"]').element
    expect(wrapper.get('code.affiliate-code').text()).toBe(affiliateCode)
    expect(linkField.value).toBe(link)
    expect(linkField.readOnly).toBe(true)

    await wrapper.get('[data-test="affiliate-copy-code"]').trigger('click')
    await wrapper.get('[data-test="affiliate-copy-link"]').trigger('click')
    await flushPromises()
    const promo = wrapper.get('.affiliate-share > header [data-test="affiliate-copy-promo"]')
    await promo.trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenNthCalledWith(1, affiliateCode, 'affiliate.codeCopied')
    expect(copyToClipboard).toHaveBeenNthCalledWith(2, link, 'affiliate.linkCopied')
    expect(copyToClipboard).toHaveBeenNthCalledWith(3, [
      'affiliate.promoIntro {"site":"Preview site"}',
      link,
      `affiliate.promoCode ${JSON.stringify({ code: affiliateCode })}`,
    ].join('\n'), 'affiliate.promoCopied')
    expect(promo.find('.anticon-check').exists()).toBe(true)
    wrapper.unmount()
  })

  it('fills the administrator template with configured site name, invite link and code', async () => {
    appStoreState.cachedPublicSettings = { affiliate_promo_template: '{site}\n{link}\n邀请码：{code}' }
    const wrapper = mount(AffiliateView, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          'i18n-t': { template: '<span><slot name="rate" /></span>' },
        },
      },
    })

    await flushPromises()

    const link = `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`
    await wrapper.get('[data-test="affiliate-copy-promo"]').trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenCalledWith(`Preview site\n${link}\n邀请码：${affiliateCode}`, 'affiliate.promoCopied')
    wrapper.unmount()
  })
})
