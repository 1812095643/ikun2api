export type OpenAIRequestCompression = '' | 'off' | 'auto' | 'gzip' | 'zstd'

const compressionKey = 'openai_apikey_request_compression'

export function supportsCustomRequestCompression(baseURL: string): boolean {
  try {
    const url = new URL(baseURL.trim())
    const host = url.hostname.toLowerCase().replace(/\.$/, '')
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password &&
      !!host && !/(^|\.)(openai|chatgpt)\.com$/.test(host)
  } catch {
    return false
  }
}

export function readRequestCompression(extra?: Record<string, unknown> | null): OpenAIRequestCompression {
  const value = extra?.[compressionKey]
  return value === 'off' || value === 'auto' || value === 'gzip' || value === 'zstd' ? value : ''
}

export function setRequestCompression(extra: Record<string, unknown>, baseURL: string, mode: OpenAIRequestCompression) {
  if (mode && supportsCustomRequestCompression(baseURL)) extra[compressionKey] = mode
  else delete extra[compressionKey]
}
