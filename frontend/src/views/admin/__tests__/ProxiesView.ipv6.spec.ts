import { describe, expect, it } from 'vitest'
import { parseProxyUrl, proxyHostPort } from '@/utils/proxyUrl'

describe('代理 URL 导入', () => {
  it.each([
    ['socks5://[2001:db8::1]:1080', '2001:db8::1', 1080],
    ['socks5h://[2001:db8::1]:1080', '2001:db8::1', 1080],
    ['http://[::1]:80', '::1', 80],
    ['https://proxy.example:443', 'proxy.example', 443],
    ['http://192.168.1.1:8080', '192.168.1.1', 8080],
  ])('解析 %s', (url, host, port) => {
    expect(parseProxyUrl(String(url))).toMatchObject({ host, port })
  })

  it('解析百分号认证并按带方括号的 IPv6 地址复制', () => {
    expect(parseProxyUrl('socks5://u%40ser:p%3Ass%25@[2001:db8::1]:1080')).toEqual({
      protocol: 'socks5', host: '2001:db8::1', port: 1080, username: 'u@ser', password: 'p:ss%',
    })
    expect(proxyHostPort('2001:db8::1', 1080)).toBe('[2001:db8::1]:1080')
  })

  it.each([
    'socks5://2001:db8::1:1080', 'ftp://proxy.example:21', 'http://proxy.example:99999',
    'http://proxy.example:port', 'socks5://bad%zz:pass@proxy.example:1080',
    'http://example.com/path:1080', 'http://example.com:1080?q=x', 'http://[::::]:80',
    'http://user:space%0a@host:1080', 'https://proxy.example',
  ])('拒绝不完整或含非代理内容的地址 %s', url => expect(parseProxyUrl(url)).toBeNull())
})
