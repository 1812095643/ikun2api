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
    if (/[\u0000-\u001f\u007f]/.test(username + password)) return null
    return { protocol: match[1].toLowerCase() as ProxyProtocol, host: proxyHost, port: portNumber, username, password }
  } catch {
    return null
  }
}

export function proxyHostPort(host: string, port: number) {
  return host.includes(':') ? `[${host.replace(/^\[|\]$/g, '')}]:${port}` : `${host}:${port}`
}
