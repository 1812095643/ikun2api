import DOMPurify from 'dompurify'
import { resolveApiBase } from '@/utils/url'
import { tutorialDestination, type TutorialDocument } from '@/data/tutorialCatalog'
import site from '@/data/seo-site.json'
import type { PublicSettings } from '@/types'
export * from '@/data/tutorialCatalog'

export interface TutorialHeading {
  id: string
  title: string
  level: 2 | 3
}

export const tutorialApiBase = resolveApiBase

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, character => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  })[character] || character)
}

export function withPublicPricing(doc: TutorialDocument, checkin?: PublicSettings['checkin']): TutorialDocument {
  if (doc.id !== 'pricing-guide') return doc
  let section = ''
  if (checkin) {
    const { minimum, maximum, updated_at } = checkin
    const amount = minimum === maximum ? minimum : minimum + '～' + maximum
    section = site.checkin_html.replace('__AMOUNT__', () => escapeHtml(amount)).replace('__UPDATED__', () => escapeHtml(updated_at))
  }
  return { ...doc, body: doc.body.replace('<!--checkin-->', () => section) }
}

export function tutorialText(html: string): string {
  return new DOMParser().parseFromString(html, 'text/html').body.textContent?.replace(/\s+/g, ' ').trim() || ''
}

export function tutorialHeadingElements(root: ParentNode): HTMLHeadingElement[] {
  return Array.from(root.querySelectorAll<HTMLHeadingElement>('h2[id], h3[id]'))
}

export function tutorialHtml(html: string, apiBase: string, siteName: string): string {
  const template = document.createElement('template')
  template.innerHTML = DOMPurify.sanitize(
    html.split('__IKUN_API_BASE__').join(escapeHtml(apiBase)).split('__IKUN_SITE_NAME__').join(escapeHtml(siteName)),
    { USE_PROFILES: { html: true, svg: true }, FORBID_TAGS: ['style', 'form', 'input'] }
  )

  // 旧教程中的站点入口统一指向当前站点；业务页面另开标签，保留文档阅读位置。
  template.content.querySelectorAll<HTMLAnchorElement>('a[href]').forEach(anchor => {
    const href = anchor.getAttribute('href') || ''
    const destination = tutorialDestination(href, apiBase)
    if (destination !== href) anchor.setAttribute('href', destination)
    if (destination === '/pricing-guide' || destination === '/tutorial' || destination.startsWith('/tutorial/')) {
      anchor.removeAttribute('target')
      anchor.removeAttribute('rel')
    } else if (destination.startsWith('/') && !destination.startsWith('//')) {
      anchor.target = '_blank'
      anchor.rel = 'noopener noreferrer'
    } else if (anchor.target === '_blank') {
      anchor.rel = 'noopener noreferrer'
    }
  })
  return template.innerHTML
}
