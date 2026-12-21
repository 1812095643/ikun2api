import type { Group } from '@/types'
import {
  CC_SWITCH_FORMATS, getCcSwitchFormats, normalizeCcSwitchBaseUrl, validCcSwitchModel,
  type CcSwitchApiFormat, type CcSwitchGroup,
} from '@/utils/ccswitchImport'

type MagpieGroup = CcSwitchGroup & Pick<Group, 'bridge_required'>
export type MagpieFormatSelection = 'auto' | CcSwitchApiFormat

export const MAGPIE_DOWNLOAD_URL = 'https://usemagpie.ai/#get'
export const MAGPIE_IMPORT_DOCS_URL = 'https://usemagpie.ai/docs/import'

const MAGPIE_FIELDS = {
  anthropic: 'anthropic',
  openai_chat: 'chat',
  openai_responses: 'responses',
  gemini_native: 'gemini',
} as const
const MAX_PROVIDER_NAME_BYTES = 80
const MAX_MODEL_COUNT = 200
const encoder = new TextEncoder()

function hasControl(value: string): boolean {
  return Array.from(value).some(character => character.charCodeAt(0) < 32 || character.charCodeAt(0) === 127)
}

export function magpieProviderName(value: string): string {
  let bytes = 0
  let name = ''
  for (const character of value) {
    if (hasControl(character)) continue
    bytes += encoder.encode(character).length
    if (bytes > MAX_PROVIDER_NAME_BYTES) break
    name += character
  }
  return name.trim()
}

export function getMagpieFormats(group: MagpieGroup | null): CcSwitchApiFormat[] {
  return group?.bridge_required ? [] : getCcSwitchFormats('opencode', group)
}

function isLocalMagpieHost(host: string): boolean {
  if (host === 'localhost' || host.endsWith('.local') || host === '[::1]' || /^\[f[cd][0-9a-f]{2}:/i.test(host)) return true
  // URL 会先规范化 IP。映射到 IPv6 的地址按内嵌的 IPv4 网段判断。
  const mapped = host.match(/^\[::ffff:([0-9a-f]+):[0-9a-f]+\]$/i)
  const [first, second] = mapped ? [parseInt(mapped[1], 16) >> 8, parseInt(mapped[1], 16) & 255]
    : /^\d+(?:\.\d+){3}$/.test(host) ? host.split('.').map(Number) : []
  return first === 127 || first === 10 || (first === 172 && second >= 16 && second <= 31) || (first === 192 && second === 168)
}

function magpieRoot(baseUrl: string): string {
  if (hasControl(baseUrl) || /[?#\\]/.test(baseUrl) || !/^https?:\/\/[^/]/i.test(baseUrl.trim())) throw new Error('invalidEndpoint')
  const root = normalizeCcSwitchBaseUrl(baseUrl)
  const url = new URL(root)
  if (url.protocol === 'http:' && !isLocalMagpieHost(url.hostname)) throw new Error('httpsRequired')
  return root
}

export function resolveMagpieEndpoints(baseUrl: string, selection: MagpieFormatSelection, group: MagpieGroup | null) {
  const allowed = getMagpieFormats(group)
  const formats = CC_SWITCH_FORMATS.filter(({ value }) => allowed.includes(value) && (selection === 'auto' || selection === value))
  if (!formats.length) throw new Error('unavailable')
  const root = magpieRoot(baseUrl)
  const antigravity = group?.platform === 'antigravity'
  const gatewayRoot = antigravity ? root.replace(/\/antigravity$/, '') : root
  const nativeRoot = antigravity ? gatewayRoot + '/antigravity' : root
  const endpoints = formats.map(({ value, label }) => {
    const url = value === 'anthropic' ? nativeRoot
      : value === 'gemini_native' ? nativeRoot + '/v1beta' : gatewayRoot + '/v1'
    return { label, field: MAGPIE_FIELDS[value], url }
  })
  return { gatewayRoot, endpoints }
}

export function buildMagpieImportLinks(input: {
  baseUrl: string
  group: MagpieGroup | null
  format: MagpieFormatSelection
  providerName: string
  providerId?: string
  apiKey: string
  keyId: number
  models?: string[]
  siteOrigin?: string
}) {
  const { gatewayRoot, endpoints } = resolveMagpieEndpoints(input.baseUrl, input.format, input.group)
  const name = input.providerName.trim()
  if (!name || encoder.encode(name).length > MAX_PROVIDER_NAME_BYTES || hasControl(input.providerName)) throw new Error('invalidName')
  if (!input.apiKey || encoder.encode(input.apiKey).length > 4096 || /\s/u.test(input.apiKey) || !Number.isSafeInteger(input.keyId) || input.keyId <= 0 || hasControl(input.apiKey)) {
    throw new Error('invalidKey')
  }
  const models = [...new Set((input.models ?? []).map(model => model.trim()))]
  if (models.length > MAX_MODEL_COUNT || !models.every(validCcSwitchModel)) throw new Error('invalidModel')

  // 用独立的供应商 ID 区分站点、密钥及接口范围，避免导入到厂商预设或覆盖其他配置。
  const siteId = gatewayRoot.replace(/^https?:\/\//, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/-+$/, '')
  const protocol = endpoints.length === 1 ? endpoints[0].field : 'all'
  const params = new URLSearchParams({ id: [input.providerId ?? 'ikun', siteId, input.keyId, protocol].join('-'), name })
  for (const { field, url } of endpoints) params.set(field, url)
  if (models.length) params.set('models', models.join(','))
  if (gatewayRoot.startsWith('https://')) {
    params.set('balance', gatewayRoot + '/v1/usage')
    params.set('balance_path', '$remaining')
  }
  if (input.siteOrigin) {
    const site = new URL(input.siteOrigin)
    if (site.protocol === 'https:' && !site.username && !site.password) {
      params.set('website', site.origin)
      params.set('keys', site.origin + '/keys')
    }
  }
  // 网页中转只携带配置。密钥只放在用户主动打开或复制的本机协议链接中。
  const webUrl = 'https://usemagpie.ai/import#' + params.toString()
  params.set('key', input.apiKey)
  return { url: 'magpie://import?' + params.toString(), webUrl }
}
