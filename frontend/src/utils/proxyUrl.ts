import type { ProxyProtocol } from '@/types'

/** 仅接受单个带端口的代理地址，分别解码认证字段以保留转义的分隔符。 */
export function parseProxyUrl(line: string) {
  const text = line.trim()
  const match = /^(https?|socks5h?):\/\/(?:(?<user>[^:@/?#\s]+):(?<pass>[^@/?#\s]+)@)?(?<host>\[[\da-f:.]+\]|[^:@/?#\[\]\\\s]+):(?<port>\d+)\/?$/i.exec(text)
  if (!match?.groups) return null
  const { user, pass, host, port } = match.groups
  const portNumber = Number(port)
  if (portNumber < 1 || portNumber > 65535) return null
  try {
    const proxyHost = new URL(`http://${host}:${port}`).hostname.replace(/^\[|\]$/g, '')
    const username = decodeURIComponent(user || '')
    const password = decodeURIComponent(pass || '')
    if (/\p{Cc}/u.test(username + password)) return null
    return { protocol: match[1].toLowerCase() as ProxyProtocol, host: proxyHost, port: portNumber, username, password }
  } catch {
    return null
  }
}

export function proxyHostPort(host: string, port: number) {
  return host.includes(':') ? `[${host.replace(/^\[|\]$/g, '')}]:${port}` : `${host}:${port}`
}

/** 简写地址仅更新明确给出的字段，未提供的端口和认证留给原代理。 */
export function parseProxyReplacement(input: string, protocol: ProxyProtocol) {
  const text = input.trim()
  if (!text || /[\s\p{Cc}]/u.test(text)) return null
  if (text.includes('://')) return parseProxyUrl(text)
  // 无方括号的 IPv6 整体作为主机，不能把末段误当作端口。
  if (text.includes(':') && /^[a-f\d:.]+$/i.test(text) && text.split(':').length > 2) {
    const parsed = parseProxyUrl(`${protocol}://[${text}]:1`)
    if (parsed) return { host: parsed.host }
  }
  const match = /^(\[[a-f\d:.]+\]|[a-z\d.-]+)(?::(\d+)(?::([^:]+):(.+))?)?$/i.exec(text)
  if (!match) return text.includes('@') ? parseProxyUrl(`${protocol}://${text}`) : null
  const [, host, port, username, password] = match
  const ipv4 = /^(?:\d{1,3}\.){3}\d{1,3}$/.test(host)
  if (!port && !ipv4 && !host.startsWith('[')) return null
  if (!host.startsWith('[')) {
    if (/^[\d.]+$/.test(host) && !ipv4) return null
    if (ipv4 && host.split('.').some(part => Number(part) > 255 || String(Number(part)) !== part)) return null
    if (host.split('.').some(label => !/^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i.test(label))) return null
  }
  const parsed = parseProxyUrl(`${protocol}://${host}:${port || 1}`)
  if (!parsed) return null
  if (username && password) return { host: parsed.host, port: parsed.port, username, password }
  return port ? { host: parsed.host, port: parsed.port } : { host: parsed.host }
}
