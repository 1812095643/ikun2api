import { buildCcSwitchImportDeeplink } from '@/utils/ccswitchImport'
import { buildMagpieImportLinks } from '@/utils/magpieImport'
import { SetupError, type Client, type Profile } from './profile'
import type { Ready } from './access'
import type { ApiKey } from '@/types'

export function providerName(ready: Ready) {
  return ready.profile.site_name + ' · Codex #' + ready.text.id
}

export function importLink(client: Client, ready: Ready, model: string) {
  const { profile, text, group, art } = ready
  if (text.group_id !== group.id || ![profile.preferred_group_id, profile.general_group_id].includes(group.id) ||
      group.id === profile.image_group_id || text.key === art.key || !ready.models.includes(model)) {
    throw new SetupError('key')
  }
  const providerId = 'site-' + new URL(profile.origin).host.toLowerCase().replace(/[^a-z0-9]+/g, '-')
  const common = { providerId, baseUrl: profile.gateway, providerName: providerName(ready), apiKey: text.key }
  if (client === 'magpie') {
    return buildMagpieImportLinks({
      ...common, format: 'openai_responses', group: ready.group, models: [model],
      keyId: ready.text.id, siteOrigin: profile.origin
    }).url
  }
  const url = new URL(buildCcSwitchImportDeeplink({
    ...common, clientType: 'codex', apiFormat: 'openai_responses', platform: 'openai',
    usageEnabled: false, codexNativeImages: false, model
  }))
  url.searchParams.set('enabled', 'true')
  return url.toString()
}

export function imagePrompt(profile: Profile, art: ApiKey) {
  if (art.group_id !== profile.image_group_id || !/^[a-zA-Z0-9_-]{16,256}$/.test(art.key)) throw new SetupError('key')
  return profile.prompt.replace('{{IMAGE_KEY}}', art.key)
}
