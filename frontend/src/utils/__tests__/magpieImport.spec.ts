import { describe, expect, it } from 'vitest'
import { buildMagpieImportLinks, getMagpieFormats, magpieProviderName, resolveMagpieEndpoints } from '../magpieImport'
import type { MagpieFormatSelection } from '../magpieImport'
import type { CcSwitchGroup } from '../ccswitchImport'

const group = (platform: CcSwitchGroup['platform'] = 'anthropic', extra = {}): CcSwitchGroup => ({
  platform, claude_code_only: false, allow_claude_desktop: false,
  allow_messages_dispatch: false, default_mapped_model: '', ...extra
})
const base = { baseUrl: 'https://api.example.com/', providerName: '我的供应商 · 测试', apiKey: 'sk-synthetic+&?=#%', keyId: 18, group: group() }
const importUrl = (format: MagpieFormatSelection, extra: Partial<Parameters<typeof buildMagpieImportLinks>[0]> = {}) =>
  new URL(buildMagpieImportLinks({ ...base, format, ...extra }).url)

describe('Magpie provider import protocol', () => {
  it.each([
    ['anthropic', 'anthropic', 'https://api.example.com'],
    ['openai_chat', 'chat', 'https://api.example.com/v1'],
    ['openai_responses', 'responses', 'https://api.example.com/v1'],
    ['gemini_native', 'gemini', 'https://api.example.com/v1beta']
  ] as const)('encodes %s using Magpie’s exact %s field', (format, field, endpoint) => {
    const url = importUrl(format, { group: group('composite'), models: ['test-model-2026'] })
    expect(url.protocol).toBe('magpie:')
    expect(url.host).toBe('import')
    expect(url.searchParams.get(field)).toBe(endpoint)
    expect(url.searchParams.get('key')).toBe(base.apiKey)
    expect(url.searchParams.get('name')).toBe(base.providerName)
    expect(url.searchParams.get('models')).toBe('test-model-2026')
    expect(url.searchParams.get('id')).toMatch(/^ikun-[a-z0-9-]+$/)
    expect(url.searchParams.has('preset')).toBe(false)
    expect(url.searchParams.has('app')).toBe(false)
    expect([...url.searchParams.keys()].filter(k => ['anthropic', 'responses', 'chat', 'gemini'].includes(k))).toEqual([field])
  })
  it('keeps Chinese-only names importable without sharing ids across keys or formats', () => {
    const link = (keyId: number, format: 'anthropic' | 'openai_chat') => importUrl(format, { keyId, providerName: '自营' })
    expect(link(18, 'anthropic').searchParams.get('id')).not.toBe(link(19, 'anthropic').searchParams.get('id'))
    expect(link(18, 'anthropic').searchParams.get('id')).not.toBe(link(18, 'openai_chat').searchParams.get('id'))
    expect(link(18, 'anthropic').searchParams.has('models')).toBe(false)
    expect(magpieProviderName('中'.repeat(27))).toBe('中'.repeat(26))
  })
  it.each(['https://api.example.com', 'https://api.example.com/v1', 'https://api.example.com/v1/'])('normalizes SDK suffixes on %s', baseUrl => {
    expect(resolveMagpieEndpoints(baseUrl, 'openai_responses', group('openai')).endpoints[0].url).toBe('https://api.example.com/v1')
  })
  it('按分组导入所有接口，正确处理 Antigravity 地址、余额和无密钥的备用链接', () => {
    const { url, webUrl } = buildMagpieImportLinks({
      ...base, baseUrl: 'https://api.example.com/antigravity/v1beta', format: 'auto', group: group('antigravity'),
      models: ['claude-local', 'gemini-local', 'claude-local'], siteOrigin: 'https://console.example.com',
    })
    const params = new URL(url).searchParams
    expect(params.get('anthropic')).toBe('https://api.example.com/antigravity')
    expect(params.get('gemini')).toBe('https://api.example.com/antigravity/v1beta')
    expect(params.get('chat')).toBe('https://api.example.com/v1')
    expect(params.get('responses')).toBe('https://api.example.com/v1')
    expect(params.get('models')).toBe('claude-local,gemini-local')
    expect(params.get('balance')).toBe('https://api.example.com/v1/usage')
    expect(params.get('balance_path')).toBe('$remaining')
    expect(params.get('website')).toBe('https://console.example.com')
    expect(params.get('keys')).toBe('https://console.example.com/keys')
    const fallback = new URL(webUrl)
    expect(fallback.origin + fallback.pathname).toBe('https://usemagpie.ai/import')
    expect(fallback.search).toBe('')
    params.delete('key')
    expect(new URLSearchParams(fallback.hash.slice(1)).toString()).toBe(params.toString())
  })
  it('honors client and protocol restrictions without offering a bypass', () => {
    expect(getMagpieFormats(group('anthropic', { claude_code_only: true, allow_claude_desktop: true }))).toEqual([])
    expect(getMagpieFormats(group('typesafe'))).toEqual([])
    expect(getMagpieFormats(group('openai_bps'))).toEqual([])
    expect(getMagpieFormats({ ...group(), bridge_required: true })).toEqual([])
    expect(getMagpieFormats(null)).toEqual([])
    expect(getMagpieFormats(group('openai'))).toEqual(['openai_responses', 'openai_chat'])
    const openai = { group: group('openai') }
    expect(() => importUrl('anthropic', openai)).toThrow('unavailable')
    const params = importUrl('auto', openai).searchParams
    expect(params.has('anthropic')).toBe(false)
    expect(params.has('gemini')).toBe(false)
    expect(params.has('chat')).toBe(true)
    expect(params.has('responses')).toBe(true)
  })
  it.each(['localhost:18746', '127.0.0.1', '192.168.1.1', '[::1]', '[fd00::1]', 'relay.local'])('支持本机及内网 HTTP，跳过 HTTPS 余额地址: %s', host => {
    const baseUrl = 'http://' + host
    const params = importUrl('auto', { baseUrl }).searchParams
    expect(params.get('chat')).toBe(baseUrl + '/v1')
    expect(params.has('balance')).toBe(false)
  })
  it.each(['http://public.example.com', 'http://172.32.0.1', 'javascript:alert(1)', 'https://user:pass@example.com', 'https://example.com?key=bad', 'https://example.com/#bad'])('refuses unsafe or unsupported endpoints: %s', baseUrl => {
    expect(() => importUrl('anthropic', { baseUrl })).toThrow()
  })
  it.each([
    { providerName: '' }, { providerName: '中'.repeat(27) }, { providerName: 'bad\nname' },
    { apiKey: 'bad\nkey' }, { apiKey: 'a'.repeat(4097) }, { keyId: 0 }, { models: ['model,other'] },
    { models: Array.from({ length: 201 }, (_, index) => 'model-' + index) }
  ])('blocks invalid fields before opening the app: %s', extra => {
    expect(() => importUrl('anthropic', extra)).toThrow()
  })
})
