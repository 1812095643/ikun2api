import { describe, expect, it } from 'vitest'
import { readOpenAIRequestLocale, writeOpenAIRequestLocale } from '../openaiRequestLocale'

describe('OpenAI 请求地域设置', () => {
  it('编辑旧账号时保留账号时区和原有代理回落', () => {
    const extra = { openai_request_timezone: 'Asia/Tokyo', unrelated: true }
    writeOpenAIRequestLocale(extra, readOpenAIRequestLocale(extra))
    expect(extra).toEqual({ openai_request_timezone: 'Asia/Tokyo', unrelated: true })
  })
  it('代理模式清除旧的手动地区值并可回读', () => {
    const extra = { openai_request_timezone: 'Asia/Tokyo', openai_request_country: 'JP' }
    writeOpenAIRequestLocale(extra, { ...readOpenAIRequestLocale(extra), timezoneMode: 'proxy', countryMode: 'proxy' })
    expect(extra).toEqual({ openai_request_timezone_mode: 'proxy', openai_request_country_mode: 'proxy' })
    expect(readOpenAIRequestLocale(extra)).toMatchObject({ timezoneMode: 'proxy', countryMode: 'proxy' })
  })
  it('国家和时区分别保存，切换到省略时移除旧值', () => {
    const extra: Record<string, unknown> = { unrelated: true }
    writeOpenAIRequestLocale(extra, { timezoneMode: 'preserve', timezone: '', countryMode: 'override_if_present', country: ' fr ' })
    expect(extra).toMatchObject({ openai_request_country_mode: 'override_if_present', openai_request_country: 'FR', openai_request_timezone_mode: 'preserve' })
    writeOpenAIRequestLocale(extra, { ...readOpenAIRequestLocale(extra), countryMode: 'omit', timezoneMode: 'override', timezone: 'Europe/Paris' })
    expect(extra).not.toHaveProperty('openai_request_country')
    expect(extra).toMatchObject({ openai_request_country_mode: 'omit', openai_request_timezone: 'Europe/Paris', unrelated: true })
  })
})
