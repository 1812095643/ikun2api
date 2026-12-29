import type { PublicSettings } from '@/types'
import { withPublicPricing, tutorialDocuments, tutorialFaqs, tutorialHeadingElements, tutorialHref, tutorialText } from './tutorial'

interface SearchEntry {
  href: string
  title: string
  category: string
  article?: string
  text: string
}

interface IndexedEntry extends SearchEntry {
  titleTerm: string
  textTerm: string
  contextTerm: string
}

export type TutorialSearchResult = Omit<SearchEntry, 'text'> & { excerpt: string }

const starterPages = ['start', 'pricing-guide', 'first-api', 'import', 'endpoints', 'errors', 'help']
let index: IndexedEntry[] | undefined
let indexedSettings = ''

function normalize(value: string) {
  return value.normalize('NFKC').toLowerCase().replace(/\s+/g, ' ').trim()
}

function buildIndex(siteName: string, checkin?: PublicSettings['checkin']): IndexedEntry[] {
  const pages = tutorialDocuments.flatMap(doc => {
    const article = withPublicPricing(doc, checkin)
    const description = article.description
    const main: SearchEntry = {
      href: tutorialHref(article.id), title: article.title, category: article.category, text: description,
    }
    const parsed = new DOMParser().parseFromString(article.body, 'text/html')
    // 表格、段落和列表之间补空格，摘要沿用正文的分隔关系。
    parsed.body.querySelectorAll('p, li, h2, h3, td, th, br, pre').forEach(element => element.after(' '))
    const headings = tutorialHeadingElements(parsed.body)
    const sections = headings.map((heading, position): SearchEntry => {
      const range = parsed.createRange()
      range.setStartAfter(heading)
      const next = headings[position + 1]
      if (next) range.setEndBefore(next)
      else range.setEnd(parsed.body, parsed.body.childNodes.length)
      return {
        href: tutorialHref(article.id, heading.id), title: heading.textContent?.trim() || article.title,
        category: article.category, article: article.title,
        text: range.toString().replace(/__IKUN_API_BASE__/g, '本站地址').replace(/\s+/g, ' ').trim(),
      }
    })
    return [main, ...sections]
  })
  const faqs = tutorialFaqs.map((item): SearchEntry => ({
    href: tutorialHref('help', `faq-${item.id}`), title: item.question,
    category: '常见问题', article: item.category, text: tutorialText(item.answer),
  }))
  const home: SearchEntry = { href: '/', title: siteName, category: '首页', text: '模型 API 接入与按量计费' }
  return [home, ...pages, ...faqs].map(entry => {
    const text = entry.text.replace(/__IKUN_SITE_NAME__/g, () => siteName).replace(/__IKUN_API_BASE__/g, '本站地址')
    return {
      ...entry, text, titleTerm: normalize(entry.title), textTerm: normalize(text),
      contextTerm: normalize([entry.category, entry.article].filter(Boolean).join(' ')),
    }
  })
}

function containsEndpoint(text: string, term: string) {
  let offset = text.indexOf(term)
  while (offset >= 0) {
    if (!/[a-z0-9_./:{}-]/i.test(text.charAt(offset + term.length))) return true
    offset = text.indexOf(term, offset + term.length)
  }
  return false
}

function relevance(entry: IndexedEntry, query: string, terms: string[]) {
  let score = 0
  for (const term of terms) {
    if (entry.titleTerm.includes(term)) score += 8
    else if (entry.textTerm.includes(term)) {
      score += term.startsWith('/') && containsEndpoint(entry.textTerm, term) ? 7 : 4
    }
    else if (entry.contextTerm.includes(term)) score += 1
    else return 0
  }
  if (entry.titleTerm === query) return score + 24
  if (entry.titleTerm.startsWith(query)) return score + 12
  if (entry.titleTerm.includes(query)) return score + 6
  return score
}

function result(entry: SearchEntry, terms: string[]): TutorialSearchResult {
  const { href, title, category, article, text } = entry
  const length = 112
  const match = terms.map(term => text.toLowerCase().indexOf(term)).find(position => position >= 0) ?? 0
  const start = Math.max(0, match - 30)
  const excerpt = `${start ? '…' : ''}${text.slice(start, start + length).trim()}${text.length > start + length ? '…' : ''}`
  return { href, title, category, article, excerpt }
}

export function searchTutorial(value: string, siteName = '本站', checkin?: PublicSettings['checkin']): TutorialSearchResult[] {
  const key = JSON.stringify([siteName, checkin])
  if (!index || indexedSettings !== key) {
    index = buildIndex(siteName, checkin)
    indexedSettings = key
  }
  const brand = normalize(siteName)
  const raw = normalize(value)
  // 中文输入常把站名和关键词连在一起，精确查询站名时仍优先给出首页。
  const query = brand && raw.startsWith(brand) && raw !== brand ? raw.slice(brand.length).trim() : raw
  if (!query) {
    return starterPages.flatMap(id => {
      const entry = index?.find(item => item.href === tutorialHref(id))
      return entry ? [result(entry, [])] : []
    })
  }
  const terms = [...new Set(query.split(' '))]
  return index.map(entry => ({ entry, score: relevance(entry, query, terms) }))
    .filter(item => item.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 20)
    .map(({ entry }) => result(entry, terms))
}
