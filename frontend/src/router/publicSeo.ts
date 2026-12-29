import type { RouteLocationNormalizedLoaded } from 'vue-router'
import type { PublicSettings } from '@/types'
import site from '@/data/seo-site.json'
import { resolveApiBase } from '@/utils/url'
import { resolveSiteName } from '@/utils/branding'
import { resolveRouteDocumentTitle } from './title'

interface PageInfo {
  path: string
  description: string
  articleTitle?: string
  schemas?: object[]
  keywords?: string
}

// 只在教程中加载正文和问答，首页与控制台不预载整套文档。
async function pageInfo(route: RouteLocationNormalizedLoaded, name: string, origin: string, config: PublicSettings | null): Promise<PageInfo | undefined> {
  const fill = (text: string) => text.replace(/__IKUN_SITE_NAME__/g, () => name)
  const org = { '@type': 'Organization', name, url: origin + '/', ...(site.legal_name && { legalName: site.legal_name }) }
  if (route.name === 'Home') {
    const description = fill(site.description)
    return { path: '/', description, keywords: site.keywords, schemas: [
      { '@type': 'WebSite', name, url: origin + '/', inLanguage: 'zh-CN', description, publisher: org },
      { '@type': 'Service', name: name + ' 模型 API', serviceType: '大模型 API 接入', provider: org, url: origin + '/', description },
    ] }
  }
  if (route.name === 'LegalDocument') {
    const doc = config?.login_agreement_documents?.find(item => item.id === route.params.documentId)
    if (!doc?.title) return
    const content = doc.content_md.split('\n').map(line => line.trim().replace(/^(?:#{1,3}|[-*]) /, '')).join(' ').replace(/\s+/g, ' ').trim()
    const chars = Array.from(content)
    const description = chars.length > 120 ? chars.slice(0, 120).join('') + '…' : content
    return { path: '/legal/' + encodeURIComponent(doc.id), articleTitle: doc.title, description }
  }
  const crumbs = (items: string[][]) => ({
    '@type': 'BreadcrumbList', itemListElement: items.map(([label, path], i) => ({
      '@type': 'ListItem', name: label, position: i + 1, item: origin + path,
    })),
  })
  const links = [[name, '/'], ['新手教程', '/tutorial']]
  if (route.name === 'WorkspaceTutorial' && !route.params.article) {
    return { path: '/tutorial', description: fill(site.tutorial_description), schemas: [crumbs(links)] }
  }
  const { tutorialDocuments, tutorialFaqs, tutorialHref } = await import('@/data/tutorialCatalog')
  const id = route.name === 'PricingGuide' ? 'pricing-guide' : route.params.article
  const doc = tutorialDocuments.find(item => item.id === id)
  if (!doc) return
  const path = tutorialHref(doc.id)
  const description = fill(doc.description)
  const schemas: object[] = [
    { '@type': 'TechArticle', headline: doc.title, description, inLanguage: 'zh-CN', articleSection: doc.category, author: org, publisher: org, mainEntityOfPage: origin + path },
    crumbs([...links, [doc.title, path]]),
  ]
  if (doc.help && tutorialFaqs.length) {
    const apiBase = resolveApiBase(config?.api_base_url || '', origin)
    const { tutorialText } = await import('@/utils/tutorial')
    schemas.push({ '@type': 'FAQPage', mainEntity: tutorialFaqs.map(item => ({
      '@type': 'Question', name: item.question, url: origin + path + '#faq-' + item.id,
      acceptedAnswer: { '@type': 'Answer', text: fill(tutorialText(item.answer)).replace(/__IKUN_API_BASE__/g, () => apiBase) },
    })) })
  }
  return { path, description, articleTitle: doc.title, schemas }
}

let revision = 0
// 导航完成后再替换服务端元数据。快速离开教程时，旧请求不能把公开标签写入控制台。
export async function syncPublicSeo(route: RouteLocationNormalizedLoaded, siteName: string, config: PublicSettings | null, fallback: string) {
  const current = ++revision
  const name = resolveSiteName(siteName)
  const origin = 'https://' + location.host.toLowerCase()
  const isPublic = ['Home', 'WorkspaceTutorial', 'PricingGuide', 'LegalDocument'].includes(String(route.name))
  const info = isPublic ? await pageInfo(route, name, origin, config) : undefined
  if (current !== revision) return
  const head = document.head
  head.querySelectorAll('meta[name="robots"],meta[name="description"],meta[name="keywords"],meta[property^="og:"],meta[name="twitter:card"],link[rel="canonical"],script[type="application/ld+json"]').forEach(node => node.remove())
  function meta(key: string, content: string) {
    const node = document.createElement('meta')
    node.setAttribute(key.startsWith('og:') ? 'property' : 'name', key)
    node.content = content
    head.append(node)
  }
  document.title = info ? resolveRouteDocumentTitle(route, name, [], { articleTitle: info.articleTitle, checkinEnabled: !!config?.checkin }) : fallback
  meta('robots', info ? 'index, follow, max-snippet:-1, max-image-preview:large' : 'noindex, nofollow')
  if (!info) return
  const link = document.createElement('link')
  link.rel = 'canonical'
  link.href = origin + info.path
  head.append(link)
  meta('description', info.description)
  if (info.keywords) meta('keywords', info.keywords)
  meta('og:type', info.articleTitle ? 'article' : 'website')
  meta('og:site_name', name)
  meta('og:title', document.title)
  meta('og:description', info.description)
  meta('og:url', link.href)
  meta('og:locale', 'zh_CN')
  meta('twitter:card', 'summary')
  for (const schema of info.schemas || []) {
    const node = document.createElement('script')
    node.type = 'application/ld+json'
    node.textContent = JSON.stringify({ '@context': 'https://schema.org', ...schema }).replace(/</g, '\u003c')
    head.append(node)
  }
}
