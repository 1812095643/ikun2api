// @vitest-environment-options {"url":"https://panel.invalid/"}
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiKey, Group } from '@/types'
import { prepare, existingImage, hasSetup, checkGroups } from '../access'
import { loadProfile, type Profile, type Session } from '../profile'
import { imagePrompt, importLink } from '../delivery'

const api = vi.hoisted(() => ({
  me: vi.fn(), get: vi.fn(), groups: vi.fn(), rates: vi.fn(), list: vi.fn(), post: vi.fn(), models: vi.fn()
}))
vi.mock('@/api/auth', () => ({ getCurrentUser: api.me }))
vi.mock('@/api/groups', () => ({ getAvailable: api.groups, getUserGroupRates: api.rates }))
vi.mock('@/api/keys', () => ({ keysAPI: { list: api.list } }))
vi.mock('@/api/client', () => ({ apiClient: { post: api.post, get: api.get } }))
vi.mock('@/api/ccswitch', () => ({ fetchCcSwitchModels: api.models }))

const profile: Profile = {
  enabled: true, origin: 'https://panel.invalid', gateway: 'https://edge.invalid/prefix', site_name: 'Sample',
  general_group_id: 71, preferred_group_id: 82, image_group_id: 93, image_rate: 0.7, revision: 'a',
  text_model: 'gpt-7-sample', prompt: 'https://edge.invalid/prefix/v1/images/generations {{IMAGE_KEY}} sample-image'
}
const session: Session = { profile, user: { id: 51, name: 'test' }, current: () => true }
const groups = [71, 82, 93].map(id => ({
  id, status: 'active', platform: 'openai', is_exclusive: id === 82,
  allow_image_generation: id === 93, rate_multiplier: 0.7
} as Group))
let keys: ApiKey[]
function key(id: number, name = id === 93 ? 'Codex-图片生成' : 'Codex-日常对话') {
  return { id: 100 + id, user_id: 51, key: 'only-a-mock-value-' + id, group_id: id,
    group_ids: [id], status: 'active', name } as ApiKey
}
beforeEach(() => {
  vi.resetAllMocks()
  keys = []
  api.me.mockResolvedValue({ data: { id: 51 } })
  api.get.mockResolvedValue({ data: profile })
  api.groups.mockResolvedValue(groups)
  api.rates.mockResolvedValue({})
  api.models.mockResolvedValue(['gpt-other', 'gpt-7-sample'])
  api.list.mockImplementation(async (_p, _s, { search, group_id }) => {
    const items = keys.filter(k => k.name === search && k.group_id === group_id)
    return { items, total: items.length }
  })
  api.post.mockImplementation(async (_path, { group_id, name }) => {
    const data = key(group_id, name)
    keys.push(data)
    return { data }
  })
})

describe('setup assistant', () => {
  it('prefers the eligible exclusive group, reuses both keys and isolates image credentials', async () => {
    const first = await prepare(session, 'ccswitch')
    expect(first.model).toBe(profile.text_model)
    expect(await prepare(session, 'magpie')).toEqual(first)
    expect(api.post.mock.calls).toEqual([82, 93].map(id => ['/keys',
      { name: key(id).name, group_id: id }, { headers: { 'Idempotency-Key': 'setup-assistant-v1-51-' + id } }]))
    for (const args of api.models.mock.calls) expect(args.slice(0, 2)).toEqual([profile.gateway, first.text.key])
  })
  it('uses general group if not granted priority and never rebinds a pre-existing key', async () => {
    keys = [key(82)]
    api.groups.mockResolvedValue([groups[0], groups[2]])
    expect((await prepare(session, 'ccswitch')).group.id).toBe(71)
    expect(keys.map(k => k.group_id)).toEqual([82, 71, 93])
    expect(checkGroups({ ...profile, preferred_group_id: 0 }, groups, {}, 'magpie').group.id).toBe(71)
  })
  it('recovers the previous site-specific names without writing or requesting a model to give the image prompt', async () => {
    keys = [key(82, 'Sample-教师专用'), key(93, 'Sample-生图专用')]
    expect(await hasSetup(session)).toBe(true)
    expect(await existingImage(session)).toBe(keys[1])
    expect(api.models).not.toHaveBeenCalled()
    expect((await prepare(session, 'ccswitch', true)).text).toBe(keys[0])
    expect(api.post).not.toHaveBeenCalled()
  })
  it('never writes during checks or recovery', async () => {
    expect(await hasSetup(session)).toBe(false)
    await expect(existingImage(session)).rejects.toThrow('incomplete')
    await expect(prepare(session, 'ccswitch', true)).rejects.toThrow('incomplete')
    expect(api.post).not.toHaveBeenCalled()
  })
  it('resumes after partial failure', async () => {
    api.models.mockRejectedValueOnce(new Error('offline'))
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('catalog')
    expect(keys).toEqual([key(82)])
    await prepare(session, 'ccswitch')
    expect(api.post).toHaveBeenCalledTimes(2)
  })
  it.each([
    [[groups[2]], {}, 'text'], [groups.slice(0, 2), {}, 'art'], [groups, { 93: 0.4 }, 'art'],
    [[groups[0], { ...groups[2], image_rate_independent: true, image_rate_multiplier: 4 }], {}, 'art']
  ] as const)('refuses unusable groups before any write (%#)', async (available, rates, expected) => {
    api.groups.mockResolvedValue(available)
    api.rates.mockResolvedValue(rates)
    await expect(prepare(session, 'ccswitch')).rejects.toThrow(expected)
    expect(api.post).not.toHaveBeenCalled()
  })
  it('prevents accepting a different origin or deployment', async () => {
    expect(() => checkGroups(profile, [{ ...groups[0], bridge_required: true }, groups[2]], {}, 'magpie')).toThrow()
    api.get.mockResolvedValueOnce({ data: { ...profile, origin: 'https://other.invalid' } })
    await expect(loadProfile()).rejects.toThrow('site')
    api.get.mockResolvedValue({ data: { ...profile, revision: 'b' } })
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('changed')
    expect(api.post).not.toHaveBeenCalled()
  })
  it('rejects user changes or closing the drawer during approval', async () => {
    await expect(prepare({ ...session, current: () => false }, 'ccswitch')).rejects.toThrow('account')
    api.me.mockResolvedValueOnce({ data: { id: 51 } }).mockResolvedValue({ data: { id: 52 } })
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('account')
    expect(api.post).not.toHaveBeenCalled()
  })
  it.each([{ status: 'inactive' }, { group_ids: [93, 82] }, { user_id: 45 },
    { expires_at: '2020-01-01' }, { key: '****' }, { quota: 10, quota_used: 10 }])('refuses conflicting keys (%#)', async patch => {
    keys.push({ ...key(93), ...patch } as ApiKey)
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('key')
    expect(api.post).not.toHaveBeenCalled()
  })
  it('rejects multiple matches, stale replays and non-text catalogs', async () => {
    keys = [key(93), key(93)]
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('ambiguous')
    keys = []
    api.post.mockResolvedValueOnce({ data: key(82), headers: { 'x-idempotency-replayed': 'true' } })
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('key')
    api.models.mockResolvedValueOnce(['sample-image', 'gpt-4-audio'])
    await expect(prepare(session, 'ccswitch')).rejects.toThrow('models')
  })
  it('uses the configured origin, gateway prefix, prompt and model in both protocols', async () => {
    const ready = await prepare(session, 'ccswitch')
    const ccs = new URL(importLink('ccswitch', ready, ready.model))
    const magpie = new URL(importLink('magpie', ready, ready.model))
    const config = atob(ccs.searchParams.get('config')!)
    expect(ccs.searchParams.get('app')).toBe('codex')
    expect(ccs.searchParams.get('enabled')).toBe('true')
    expect(ccs.searchParams.get('apiKey')).toBe(ready.text.key)
    expect(ccs.searchParams.get('endpoint')).toBe(profile.gateway + '/v1')
    expect(config).toContain(ready.text.key)
    expect(config).toContain('[model_providers.site-panel-invalid]')
    expect(magpie.searchParams.get('id')).toMatch(/^site-panel-invalid-/)
    expect(config).not.toContain('local-image-extension')
    expect(magpie.searchParams.get('key')).toBe(ready.text.key)
    expect(magpie.searchParams.get('responses')).toBe(profile.gateway + '/v1')
    expect(magpie.searchParams.get('website')).toBe(profile.origin)
    expect(ccs.href + config + magpie.href).not.toContain(ready.art.key)
    expect(() => importLink('ccswitch', ready, 'sample-image')).toThrow()
    expect(imagePrompt(profile, ready.art)).toBe(profile.prompt.replace('{{IMAGE_KEY}}', ready.art.key))
    expect(() => imagePrompt(profile, ready.text)).toThrow()
  })
})
