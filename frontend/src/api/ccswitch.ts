import { ccSwitchModelsUrl, parseCcSwitchModels } from '@/utils/ccswitchImport'
import type { GroupPlatform } from '@/types'
import { buildGatewayUrl } from './url'

/** A directory read only; never starts a model generation or follows a redirect with the user's key. */
export async function fetchCcSwitchModels(baseUrl: string, apiKey: string, platform?: GroupPlatform, signal?: AbortSignal): Promise<string[]> {
  const publishedUrl = ccSwitchModelsUrl(baseUrl, platform)
  const consoleRoot = buildGatewayUrl('/')
  const request: RequestInit = {
    method: 'GET',
    headers: { Accept: 'application/json', Authorization: `Bearer ${apiKey}` },
    credentials: 'omit', redirect: 'error', referrerPolicy: 'no-referrer', cache: 'no-store', signal
  }
  // The console's gateway can serve the catalog even if the published client
  // endpoint does not allow cross-origin browser requests with Authorization.
  const sameGateway = publishedUrl.startsWith(consoleRoot)
  const wouldDowngrade = publishedUrl.startsWith('https://') && consoleRoot.startsWith('http://')
  const directoryUrl = sameGateway || wouldDowngrade ? publishedUrl : buildGatewayUrl(
    publishedUrl.endsWith('/antigravity/v1/models') ? '/antigravity/v1/models' : '/v1/models'
  )
  let response = await fetch(directoryUrl, request)
  const missingRoute = response.status === 404 || response.status === 405 ||
    (response.ok && response.headers.get('content-type')?.includes('text/html'))
  if (directoryUrl !== publishedUrl && missingRoute) {
    response = await fetch(publishedUrl, request)
  }
  if (!response.ok) throw new Error('modelsUnavailable')
  const text = await response.text()
  if (text.length > 2 * 1024 * 1024) throw new Error('modelsTooLarge')
  return parseCcSwitchModels(JSON.parse(text))
}
