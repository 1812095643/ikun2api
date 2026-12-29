import { describe, expect, it, vi } from 'vitest'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import type { PublicSettings } from '@/types'
import { syncPublicSeo } from '../publicSeo'

vi.mock('@/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }))

function navigate(name: string, article?: string, checkin?: PublicSettings['checkin']) {
  const route = { name, meta: {}, params: { article } } as unknown as RouteLocationNormalizedLoaded
  return syncPublicSeo(route, '林间 & 云', { checkin } as PublicSettings, '控制台')
}

describe('公开网页元数据', () => {
  it('页面切换时只有一份品牌信息、规范地址及对应问答', async () => {
    await navigate('Home')
    expect(document.title).toContain('林间 & 云｜')
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toContain('林间 & 云')
    expect(document.head.innerHTML).not.toContain('FAQPage')
    await navigate('WorkspaceTutorial', 'help')
    expect(document.querySelectorAll('link[rel="canonical"]')).toHaveLength(1)
    expect(document.head.innerHTML).toContain('FAQPage')
    expect(document.head.innerHTML).toContain('/tutorial/help#faq-401')
    await navigate('PricingGuide', undefined, { minimum: '1', maximum: '1', updated_at: '2026-12-29' })
    expect(document.title).toContain('每日签到')
    expect(document.head.innerHTML).not.toContain('FAQPage')
    await navigate('PricingGuide')
    expect(document.title).not.toContain('每日签到')
    expect(document.querySelector('meta[property="og:title"]')?.getAttribute('content')).toBe(document.title)
  })

  it('离开教程后异步返回的内容不会覆盖私有页面', async () => {
    const pending = navigate('WorkspaceTutorial', 'help')
    await navigate('Dashboard')
    await pending
    expect(document.title).toBe('控制台')
    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toContain('noindex')
    expect(document.querySelector('link[rel="canonical"],script[type="application/ld+json"],meta[property="og:title"]')).toBeNull()
  })
})
