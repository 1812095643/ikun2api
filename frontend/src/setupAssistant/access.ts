import type { ApiKey, Group } from '@/types'
import { getAvailable, getUserGroupRates } from '@/api/groups'
import { keysAPI } from '@/api/keys'
import { apiClient } from '@/api/client'
import { fetchCcSwitchModels } from '@/api/ccswitch'
import { getCcSwitchFormats, validCcSwitchModel } from '@/utils/ccswitchImport'
import { getMagpieFormats } from '@/utils/magpieImport'
import { SetupError, verify, type Client, type Session, type Profile } from './profile'

interface KeySpec { id: number; name: string; legacy?: string }

function imageGroup(p: Profile, groups: Group[], rates: Record<number, number>): KeySpec {
  const art = groups.find(g => g.id === p.image_group_id && g.status === 'active')
  if (!art || art.platform !== 'openai' || !art.allow_image_generation) throw new SetupError('art')
  const rate = art.image_rate_independent ? art.image_rate_multiplier : rates[art.id] ?? art.rate_multiplier
  if (rate !== p.image_rate || art.rate_multiplier !== p.image_rate) throw new SetupError('art')
  return { id: art.id, name: 'Codex-图片生成', legacy: p.site_name + '-生图专用' }
}

export function checkGroups(p: Profile, groups: Group[], rates: Record<number, number>, client: Client) {
  const preferred = p.preferred_group_id && groups.find(g => g.id === p.preferred_group_id && g.status === 'active')
  const group = preferred || groups.find(g => g.id === p.general_group_id && g.status === 'active')
  if (!group || group.platform !== 'openai' || (preferred && !group.is_exclusive) || group.id === p.image_group_id) {
    throw new SetupError('text')
  }
  const formats = client === 'ccswitch' ? getCcSwitchFormats('codex', group) : getMagpieFormats(group)
  if (!formats.includes('openai_responses')) throw new SetupError('format')
  const text = { id: group.id, name: 'Codex-日常对话', legacy: preferred ? p.site_name + '-教师专用' : undefined }
  return { group, text, art: imageGroup(p, groups, rates) }
}

function validate(row: ApiKey, user: number, spec: KeySpec) {
  if ((row.name !== spec.name && row.name !== spec.legacy) || row.user_id !== user ||
      !Number.isSafeInteger(row.id) || row.id <= 0 || row.group_id !== spec.id ||
      row.group_ids?.some(id => id !== spec.id) || row.status !== 'active' ||
      (row.expires_at && !(Date.parse(row.expires_at) > Date.now())) ||
      (row.quota > 0 && row.quota_used >= row.quota) || !/^[a-zA-Z0-9_-]{16,256}$/.test(row.key || '')) {
    throw new SetupError('key')
  }
  return row
}

async function findExisting(user: number, spec: KeySpec) {
  const matches = await Promise.all([spec.name, spec.legacy].filter((s): s is string => !!s).map(async search => {
    const result = await keysAPI.list(1, 100, { search, group_id: spec.id })
    if (result.items.length < result.total) throw new SetupError('ambiguous')
    return result.items.filter(item => item.name === search)
  }))
  const rows = matches.flat()
  if (rows.length > 1) throw new SetupError('ambiguous')
  return rows[0] && validate(rows[0], user, spec)
}

async function ensure(session: Session, spec: KeySpec, existing?: ApiKey) {
  if (existing) return existing
  await verify(session)
  const user = session.user.id
  const { data, headers } = await apiClient.post<ApiKey>('/keys', { name: spec.name, group_id: spec.id }, {
    headers: { 'Idempotency-Key': 'setup-assistant-v1-' + user + '-' + spec.id }
  })
  if (headers?.['x-idempotency-replayed']) {
    const current = await findExisting(user, spec)
    if (!current || current.id !== data.id) throw new SetupError('key')
    return current
  }
  return validate(data, user, spec)
}

async function existing(session: Session, client: Client) {
  const [groups, rates] = await Promise.all([getAvailable(), getUserGroupRates(), verify(session)])
  const specs = checkGroups(session.profile, groups, rates, client)
  const [text, art] = await Promise.all([findExisting(session.user.id, specs.text), findExisting(session.user.id, specs.art)])
  if (!session.current()) throw new SetupError('account')
  return { specs, text, art }
}

export async function hasSetup(session: Session) {
  const { text, art } = await existing(session, 'ccswitch')
  return !!(text && art)
}

export async function existingImage(session: Session) {
  const [groups, rates] = await Promise.all([getAvailable(), getUserGroupRates(), verify(session)])
  const art = await findExisting(session.user.id, imageGroup(session.profile, groups, rates))
  if (!art) throw new SetupError('incomplete')
  await verify(session)
  return art
}

export async function prepare(session: Session, client: Client, readOnly = false) {
  const { specs, text: oldText, art: oldArt } = await existing(session, client)
  if (readOnly && (!oldText || !oldArt)) throw new SetupError('incomplete')
  const text = await ensure(session, specs.text, oldText)
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 15000)
  let catalog: string[]
  try {
    catalog = await fetchCcSwitchModels(session.profile.gateway, text.key, 'openai', controller.signal)
  } catch {
    throw new SetupError('catalog')
  } finally {
    clearTimeout(timer)
  }
  const models = catalog.filter(m => validCcSwitchModel(m) &&
    !/image|realtime|audio|tts|embedding|transcribe|search-preview|moderation|whisper|sora/i.test(m))
  const model = [session.profile.text_model, specs.group.default_mapped_model]
    .find(m => m && models.includes(m)) || models.find(m => /^gpt-/i.test(m)) || models[0]
  if (!model) throw new SetupError('models')
  const art = await ensure(session, specs.art, oldArt)
  if (art.key === text.key || art.id === text.id) throw new SetupError('key')
  await verify(session)
  return { profile: session.profile, group: specs.group, text, art, model, models }
}

export type Ready = Awaited<ReturnType<typeof prepare>>
