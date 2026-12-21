// @vitest-environment-options {"url":"https://console.example.com/"}
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchCcSwitchModels } from '../ccswitch'

const consoleOrigin = window.location.origin
const publicOrigin = 'https://gateway.example.com'
const catalog = () => Response.json({ data: [{ id: 'current-model' }] })

afterEach(() => vi.unstubAllGlobals())

describe('CCS directory fetch', () => {
  it('loads the current key catalog through the console when the published gateway is cross-origin', async () => {
    const fetch = vi.fn().mockImplementation(async (url: string) => {
      if (new URL(url).origin !== consoleOrigin) throw new TypeError('CORS preflight rejected')
      return catalog()
    })
    vi.stubGlobal('fetch', fetch)
    expect(await fetchCcSwitchModels(publicOrigin + '/v1/', 'sk-test', 'openai')).toEqual(['current-model'])
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(fetch).toHaveBeenCalledWith(consoleOrigin + '/v1/models', expect.objectContaining({
      method: 'GET', credentials: 'omit', redirect: 'error', cache: 'no-store', referrerPolicy: 'no-referrer',
      headers: { Accept: 'application/json', Authorization: 'Bearer sk-test' }
    }))
  })

  it('preserves a same-origin gateway path and the Antigravity prefix', async () => {
    const fetch = vi.fn().mockResolvedValue(catalog())
    vi.stubGlobal('fetch', fetch)
    await fetchCcSwitchModels(consoleOrigin + '/proxy/antigravity/v1', 'sk-test', 'antigravity')
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([consoleOrigin + '/proxy/antigravity/v1/models'])
  })

  it('keeps an HTTPS key request on HTTPS when the console is served over HTTP', async () => {
    vi.stubGlobal('window', { location: new URL('http://console.example.com') })
    const fetch = vi.fn().mockResolvedValue(catalog())
    vi.stubGlobal('fetch', fetch)
    await fetchCcSwitchModels(publicOrigin, 'sk-test')
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([publicOrigin + '/v1/models'])
  })

  it.each([
    new Response(null, { status: 404 }),
    new Response('<html></html>', { headers: { 'Content-Type': 'text/html; charset=utf-8' } })
  ])('uses the published gateway when the console serves no model route', async (missingRoute) => {
    const fetch = vi.fn().mockResolvedValueOnce(missingRoute).mockResolvedValueOnce(catalog())
    vi.stubGlobal('fetch', fetch)
    expect(await fetchCcSwitchModels(publicOrigin + '/client/proxy', 'sk-test', 'antigravity')).toEqual(['current-model'])
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([
      consoleOrigin + '/antigravity/v1/models', publicOrigin + '/client/proxy/antigravity/v1/models'
    ])
  })

  it.each([401, 403, 429, 500])('propagates HTTP %i without retrying elsewhere', async (status) => {
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status }))
    vi.stubGlobal('fetch', fetch)
    await expect(fetchCcSwitchModels(publicOrigin, 'sk-test')).rejects.toThrow('modelsUnavailable')
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('propagates cancellation without retrying elsewhere', async () => {
    const controller = new AbortController()
    const fetch = vi.fn().mockImplementation(() => {
      controller.abort()
      throw controller.signal.reason
    })
    vi.stubGlobal('fetch', fetch)
    await expect(fetchCcSwitchModels(publicOrigin, 'sk-test', undefined, controller.signal)).rejects.toThrow()
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('rejects invalid directory data', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ error: 'no' })))
    await expect(fetchCcSwitchModels(publicOrigin, 'sk-test')).rejects.toThrow('invalidModels')
  })
})
