export type TimezoneMode = 'proxy' | 'inherit' | 'preserve' | 'omit' | 'override'
export type CountryMode = 'proxy' | 'preserve' | 'omit' | 'override_if_present' | 'override'

export interface OpenAIRequestLocale {
  timezoneMode: TimezoneMode
  timezone: string
  countryMode: CountryMode
  country: string
}

export function readOpenAIRequestLocale(extra?: Record<string, unknown> | null): OpenAIRequestLocale {
  const timezone = extra?.openai_request_timezone_mode
  const country = extra?.openai_request_country_mode
  return {
    timezoneMode: timezone === 'proxy' || timezone === 'omit' || timezone === 'override' || timezone === 'preserve' ? timezone : 'inherit',
    timezone: typeof extra?.openai_request_timezone === 'string' ? extra.openai_request_timezone : '',
    countryMode: country === 'proxy' || country === 'omit' || country === 'override_if_present' || country === 'override' ? country : 'preserve',
    country: typeof extra?.openai_request_country === 'string' ? extra.openai_request_country : ''
  }
}

export function writeOpenAIRequestLocale(extra: Record<string, unknown>, locale: OpenAIRequestLocale) {
  // 无显式策略的老账号保留原存储格式，避免普通编辑顺带改变历史行为。
  const legacy = locale.timezoneMode === 'inherit' && locale.countryMode === 'preserve'
    && !('openai_request_timezone_mode' in extra) && !('openai_request_country_mode' in extra)
  if (!legacy) {
    extra.openai_request_timezone_mode = locale.timezoneMode
    extra.openai_request_country_mode = locale.countryMode
  }
  if ((locale.timezoneMode === 'inherit' || locale.timezoneMode === 'override') && locale.timezone) {
    extra.openai_request_timezone = locale.timezone
  } else {
    delete extra.openai_request_timezone
  }
  if (locale.countryMode === 'override' || locale.countryMode === 'override_if_present') {
    extra.openai_request_country = locale.country.trim().toUpperCase()
  } else {
    delete extra.openai_request_country
  }
}
