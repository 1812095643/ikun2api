import { describe, expect, it } from 'vitest'

import { formatBitRate, formatMemorySizeMB, formatTrafficBytes } from '../opsFormatters'

describe('网卡流量与带宽', () => {
  it('区分无采样和真实零值', () => {
    expect(formatTrafficBytes(null)).toBe('—')
    expect(formatTrafficBytes(0, true)).toBe('0 B/s')
    expect(formatTrafficBytes(0)).toBe('0 B')
    expect(formatBitRate(undefined)).toBe('')
  })

  it('流量按容量换算，带宽另以十进制比特率显示', () => {
    expect(formatTrafficBytes(1024 ** 3)).toBe('1 GB')
    expect(formatTrafficBytes(1536, true)).toBe('1.5 KB/s')
    expect(formatBitRate(125_000)).toBe('1 Mbps')
    expect(formatBitRate(125_000_000)).toBe('1 Gbps')
  })
})

describe('formatMemorySizeMB', () => {
  it('keeps capacities below one GiB in MB', () => {
    expect(formatMemorySizeMB(61)).toBe('61 MB')
    expect(formatMemorySizeMB(1023)).toBe('1023 MB')
  })

  it('converts capacities at or above one GiB to GB', () => {
    expect(formatMemorySizeMB(1024)).toBe('1 GB')
    expect(formatMemorySizeMB(1536)).toBe('1.5 GB')
    expect(formatMemorySizeMB(32768)).toBe('32 GB')
  })

  it('handles zero and invalid values without producing a misleading unit', () => {
    expect(formatMemorySizeMB(0)).toBe('0 MB')
    expect(formatMemorySizeMB(-1)).toBe('-')
    expect(formatMemorySizeMB(Number.NaN)).toBe('-')
    expect(formatMemorySizeMB(Number.POSITIVE_INFINITY)).toBe('-')
    expect(formatMemorySizeMB(null)).toBe('-')
    expect(formatMemorySizeMB(undefined)).toBe('-')
  })
})
