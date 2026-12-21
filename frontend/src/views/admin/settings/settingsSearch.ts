export interface SettingsSearchDocument {
  section: string
  field?: string
  element?: HTMLElement
  label: string
  path: string
  description?: string
  aliases?: string[]
  fallback?: string
}

export function normalizeSettingsSearchText(value: string): string {
  return value.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim()
}

function compact(value: string): string {
  return normalizeSettingsSearchText(value).replace(/ /g, '')
}

export function addPinyinSearchText(value: string, fullPinyin: (value: string) => string): string {
  return (value.match(/\p{Script=Han}+/gu) ?? []).flatMap(phrase => {
    const syllables = fullPinyin(phrase).trim().split(/\s+/)
    return [syllables.join(''), syllables.map(syllable => syllable[0]).join('')]
  }).join(' ')
}

export function rankSettingsSearch(
  documents: SettingsSearchDocument[],
  query: string,
  transliterate?: (value: string) => string,
): SettingsSearchDocument[] {
  const terms = normalizeSettingsSearchText(query).split(' ').filter(Boolean)
  if (!terms.length) return []
  const joined = terms.join('')
  const ranked = documents.flatMap(document => {
    const label = compact(document.label)
    const aliases = document.aliases ?? []
    const ownText = [document.label, ...aliases, document.description ?? '']
    const contains = (parts: string[], term: string) => parts.some(part => part.includes(term))
    const containsAll = (parts: string[]) => terms.every(term => contains(parts, term))
    const ownParts = ownText.map(compact)
    const labelPinyin = transliterate?.(document.label).split(' ').filter(Boolean) ?? []
    let score: number
    if (label === joined) score = 0
    else if (label.startsWith(joined)) score = 1
    else if (label.includes(joined)) score = 2
    else if (aliases.some(alias => compact(alias) === joined)) score = 3
    else if (labelPinyin.some(pinyin => pinyin.startsWith(joined) || (joined.length >= 3 && pinyin.includes(joined)))) score = 4
    else if (containsAll(ownParts)) score = 5
    else {
      const translated = transliterate ? ownText.flatMap(text => transliterate(text).split(' ').filter(Boolean)) : []
      const allOwn = [...ownParts, ...translated]
      if (containsAll(allOwn)) score = 6
      else if (terms.length > 1 && containsAll([...allOwn, compact(document.path), ...(transliterate?.(document.path).split(' ') ?? [])]) &&
        terms.some(term => contains(allOwn, term))) score = 7
      else return []
    }
    return [{ document, score }]
  })
  return ranked.sort((a, b) => a.score - b.score || a.document.label.length - b.document.label.length)
    .slice(0, 12).map(({ document }) => document)
}

const searchableText = 'h2, h3, h4, label, legend, .input-label, [data-settings-search-label]'
const excluded = 'table, [role="dialog"], [aria-hidden="true"], [data-settings-search-exclude], .ant-select-dropdown, .ant-tag, pre, code'

function safeText(element: Element): string {
  const copy = element.cloneNode(true) as Element
  copy.querySelectorAll(excluded + ',input,textarea,select,button:not([role="switch"])').forEach(node => node.remove())
  return copy.textContent?.replace(/\s+/g, ' ').trim() || ''
}

export function readSettingsSectionFields(section: HTMLElement, id: string, path: string): SettingsSearchDocument[] {
  const results: SettingsSearchDocument[] = []
  const seen = new Set<string>()
  const described = new Set<Element>()
  section.querySelectorAll<HTMLElement>(searchableText).forEach(label => {
    if (label.closest(excluded) || label.parentElement?.closest(searchableText)) return
    const name = safeText(label)
    if (!name || seen.has(name)) return
    seen.add(name)
    const explicit = label instanceof HTMLLabelElement ? label.control : null
    const nearby = label.matches('label, .input-label') ? label.parentElement?.querySelector<HTMLElement>('input:not([type="hidden"]), textarea, [role="combobox"], [role="switch"]') : null
    const target = explicit ?? label.querySelector<HTMLElement>('[role="switch"], input') ?? nearby ?? label
    const helpNodes = (target.getAttribute('aria-describedby') ?? '').split(/\s+/)
      .map(id => id && section.ownerDocument.getElementById(id)).filter((node): node is HTMLElement => !!node)
    if (helpNodes.length === 0) helpNodes.push(...Array.from(label.parentElement?.children ?? [])
      .filter((node): node is HTMLElement => node !== label && node instanceof HTMLElement && node.matches('p:not(.input-label), .settings-hint')).slice(0, 2))
    helpNodes.forEach(node => described.add(node))
    const description = helpNodes.map(safeText).join(' ')
    results.push({ section: id, field: target.id || label.id || undefined, element: target, label: name, path, description: description || undefined })
  })
  const sectionName = path.split(' › ').pop() || path
  section.querySelectorAll<HTMLElement>('p, .ant-alert-description').forEach(node => {
    if (described.has(node) || node.closest(excluded) || node.matches(searchableText)) return
    const description = safeText(node)
    if (description.length < 8) return
    const label = node.parentElement?.querySelector<HTMLElement>(searchableText)
    results.push({ section: id, element: node, label: label ? safeText(label) : sectionName, path, description })
  })
  return results
}
