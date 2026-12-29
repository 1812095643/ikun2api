import { describe, expect, it } from 'vitest'
import { tutorialDocuments, tutorialFaqs, tutorialHtml } from '../tutorial'
import { searchTutorial } from '../tutorialSearch'

const apiBase = 'https://example.test'
const render = (body: string) => new DOMParser().parseFromString(tutorialHtml(body, apiBase, '测试站点'), 'text/html')

describe('使用文档链接与内容安全', () => {
  it('所有文章和常见问题引用的教程章节均存在', () => {
    const articles = new Map(tutorialDocuments.map(item => [item.id, item]))
    expect(articles.size).toBe(tutorialDocuments.length)
    expect(new Set(tutorialFaqs.map(item => item.id)).size).toBe(tutorialFaqs.length)
    for (const source of [...tutorialDocuments.map(item => item.body), ...tutorialFaqs.map(item => item.answer)]) {
      for (const link of render(source).querySelectorAll<HTMLAnchorElement>('a[href^="/tutorial/"]')) {
        const url = new URL(link.href, window.location.origin)
        const id = decodeURIComponent(url.pathname.split('/')[2])
        const article = articles.get(id)
        expect(article, link.getAttribute('href') || '').toBeDefined()
        if (url.hash) {
          const section = decodeURIComponent(url.hash.slice(1))
          const exists = article?.help
            ? tutorialFaqs.some(item => `faq-${item.id}` === section)
            : article && render(article.body).getElementById(section)
          expect(Boolean(exists), link.getAttribute('href') || '').toBe(true)
        }
        expect(link.hasAttribute('target')).toBe(false)
      }
    }
  })

  it('控制台业务入口在新标签页打开并保留当前站点', () => {
    const body = render('<a href="/redeem">兑换</a><a href="__IKUN_API_BASE__/keys">密钥</a><a href="#account">注册教程</a>')
    const links = [...body.querySelectorAll('a')]
    expect(links.map(link => link.getAttribute('href'))).toEqual(['/redeem', '/keys', '/tutorial/account'])
    for (const link of links.slice(0, 2)) {
      expect(link.target).toBe('_blank')
      expect(link.rel).toBe('noopener noreferrer')
    }
    expect(links[2].target).toBe('')
  })

  it('清除可执行 HTML，并转义站点名称和请求地址', () => {
    const body = render('<script>alert(1)</script><a href="javascript:alert(1)">链接</a><img src="x" onerror="alert(1)">')
    expect(body.querySelector('script')).toBeNull()
    expect(body.querySelector('[onerror]')).toBeNull()
    expect(body.querySelector('a')?.hasAttribute('href')).toBe(false)
    const html = tutorialHtml('<p>__IKUN_SITE_NAME__</p><code>__IKUN_API_BASE__</code>', '<img src=x onerror=alert(1)>', '<script>alert(1)</script>')
    expect(new DOMParser().parseFromString(html, 'text/html').querySelector('script, img')).toBeNull()
  })

  it('按请求路径和正文关键词定位具体章节', () => {
    const results = searchTutorial('　GET /V1BETA/MODELS　')
    expect(results[0]?.href).toBe('/tutorial/first-api#model-list')
    expect(searchTutorial('/v1beta/models')[0]?.href).toBe('/tutorial/first-api#model-list')
    expect(searchTutorial('response.incomplete').some(item =>
      item.href === '/tutorial/streaming#stream-end' && item.excerpt.includes('response.incomplete')
    )).toBe(true)
  })

  it('精确的常见问题优先于正文中的同词匹配', () => {
    const item = tutorialFaqs.find(faq => faq.id === '401')!
    expect(searchTutorial(item.question)[0]?.href).toBe('/tutorial/help#faq-401')
    expect(searchTutorial('无对应内容的查询')).toEqual([])
  })

  it('按当前站名检索费用、首页和已开放的奖励，不沿用之前站点的索引', () => {
    const reward = { minimum: '0.01', maximum: '0.15', updated_at: '2026-12-29 08:15' }
    expect(searchTutorial('白鹭云', '白鹭云', reward)[0]?.href).toBe('/')
    expect(searchTutorial('白鹭云费用', '白鹭云', reward)[0]?.href).toBe('/pricing-guide')
    expect(searchTutorial('白鹭云 费用', '白鹭云', reward)[0]?.href).toBe('/pricing-guide')
    expect(searchTutorial('0.01～0.15', '白鹭云', reward)[0]?.href).toBe('/pricing-guide#checkin')
    expect(searchTutorial('0.01～0.15', '白鹭云')).toEqual([])
    expect(searchTutorial('白鹭云', '另一家站点')).toEqual([])
  })
})
