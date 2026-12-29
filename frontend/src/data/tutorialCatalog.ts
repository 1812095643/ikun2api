import content from './tutorial.json'
import siteContent from './tutorial-site.json'

export interface TutorialDocument {
  id: string
  category: string
  title: string
  description: string
  body: string
  minutes?: number
  help?: boolean
}
export interface TutorialFaq {
  id: string
  category: string
  question: string
  answer: string
}

const categoryOrder = new Map([
  '开始使用', '工具接入', '开发者指南', '账户与用量', '站点服务', '排错与帮助',
].map((category, index) => [category, index]))
const siteDocumentIds = new Set(siteContent.docs.map(item => item.id))
const siteFaqIds = new Set(siteContent.faqs.map(item => item.id))
const documents: TutorialDocument[] = [
  ...siteContent.docs,
  ...content.docs.filter(item => !siteDocumentIds.has(item.id)),
].sort((a, b) => (categoryOrder.get(a.category) ?? categoryOrder.size) - (categoryOrder.get(b.category) ?? categoryOrder.size))
const faqs: TutorialFaq[] = [
  ...siteContent.faqs,
  ...content.faqs.filter(item => !siteFaqIds.has(item.id))
]
export const tutorialFeedback = content.feedback

const documentIds = new Set(documents.map(item => item.id))
const localPages: Record<string, string> = {
  '/home': '/',
  '/custom/tickets': '/tickets',
  '/donate': '/purchase',
  '/status-detection': '/monitor'
}
const sitePages = new Set([
  '/dashboard', '/keys', '/usage', '/register', '/login', '/forgot-password',
  '/redeem', '/purchase', '/profile', '/model-square', '/monitor', '/tickets', '/teams',
  '/', '/pricing-guide', '/orders', '/subscriptions', '/affiliate', '/available-channels',
  '/image-studio', '/batch-image', '/news', '/reset-monitor', '/lottery', '/checkin'
])

export function tutorialHref(id = 'start', section = ''): string {
  const path = id === 'pricing-guide' ? '/pricing-guide' : `/tutorial/${encodeURIComponent(id)}`
  return `${path}${section ? `#${encodeURIComponent(section)}` : ''}`
}

// 打包与浏览器使用同一份文章目录和链接映射，保留原来的章节锚点。
export function tutorialDestination(href: string, apiBase: string): string {
  if (href.startsWith('#')) {
    const [articleId, section] = href.slice(1).split('/')
    if (documentIds.has(articleId)) return tutorialHref(articleId, section)
  }
  if (href.startsWith(apiBase + '/')) {
    const pathname = href.slice(apiBase.length).replace(/\/$/, '')
    const localPath = localPages[pathname] || pathname
    if (sitePages.has(localPath)) return localPath
    if (pathname === '/tutorial/ccswitch-claude-desktop') return tutorialHref('desktop')
  }
  return href
}

function normalizeLinks(html: string): string {
  return html.replace(/href="([^"]+)"/g, (_, href) => 'href="' + tutorialDestination(href, '__IKUN_API_BASE__') + '"')
}

export const tutorialDocuments = documents.map(doc => ({ ...doc, body: normalizeLinks(doc.body) }))
export const tutorialFaqs = faqs.map(faq => ({ ...faq, answer: normalizeLinks(faq.answer) }))
