/**
 * Model Plaza API（公开端点，可匿名访问）
 * 以分组为中心的模型价目：分组信息 + 模型渠道定价 + LiteLLM 官方参考价。
 * 带 token 请求时后端会额外返回专属分组与用户专属倍率。
 */

import { apiClient } from './client'
import type { UserPricingInterval, UserSupportedModelPricing } from './channels'

/** 官方参考价（USD per token，与计费目录同源；字段缺失 = 目录未覆盖）。 */
export interface PlazaImageTokenPricing {
  input_price?: number
  output_price?: number
  cache_read_price?: number
}

export interface PlazaOfficialPricing {
  image_token_pricing?: PlazaImageTokenPricing
  input_price: number | null
  output_price: number | null
  /** 5m 缓存写入（= LiteLLM cache_creation）。 */
  cache_write_price: number | null
  /** 1h 缓存写入（LiteLLM cache_creation_above_1hr），多数模型缺失。 */
  cache_write_1h_price?: number | null
  cache_write_12h_price?: number | null
  cache_read_price: number | null
  /** 官方长上下文阶梯（多档模型才有），不受分组开关影响。 */
  intervals?: UserPricingInterval[]
}

/**
 * 多档时的计价基准：
 * - whole_request：整单按所在档单价计价（目录阶梯、渠道区间）；
 * - marginal：仅超出阈值的部分按该档单价计价（平台旧规则）。
 */
export type PlazaLongContextBasis = 'whole_request' | 'marginal'

/** 分时倍率时段：配置时区当天 [start_time, end_time) 内整单实付乘 multiplier。 */
export interface PlazaTimePricingPeriod {
  start_time: string
  end_time: string
  multiplier: number
}

/** 计费会生效的分时倍率（仅倍率 ≠ 1 的时段，已按开始时间升序）。 */
export interface PlazaTimePricing {
  /** IANA 时区名，如 Asia/Shanghai。 */
  timezone: string
  /** true 时时段仅周一至周五生效，周末整天按标准价计费。 */
  weekdays_only?: boolean
  exclude_china_holidays?: boolean
  periods: PlazaTimePricingPeriod[]
}

export interface PlazaImagePriceTier {
  resolution?: string
  quality?: 'low' | 'medium' | 'high' | 'xhigh' | 'max' | 'default'
  unit_price: number
}

export interface PlazaModel {
  video_tiers?: import('./admin/channels').ChannelVideoRateTier[]
  video_unit?: 'request'|'second'|'token'
  metadata?: {
    vendor?: string
    description_zh?: string
    description_en?: string
    tags_zh?: string[]
    tags_en?: string[]
    catalog_context?: number
    catalog_endpoints?: string[]
    context_window?: number
    max_output_tokens?: number
    capabilities: string[]
    ultra_effort?: string
  } | null
  name: string
  platform: string
  /** 实际计费基价与上下文阶梯，乘分组或个人倍率后展示；官方参考另列。 */
  pricing: UserSupportedModelPricing | null
  official_pricing: PlazaOfficialPricing | null
  image_price_tiers?: PlazaImagePriceTier[]
  image_token_pricing?: PlazaImageTokenPricing
  /** 仅多档模型返回。 */
  long_context_basis?: PlazaLongContextBasis
  /** 仅配置了分时倍率的模型返回。 */
  time_pricing?: PlazaTimePricing
  short_context_reply?: { output_threshold: number; input_multiplier: number; output_multiplier: number }
}

export interface PlazaToolPrice {
  tool: 'search' | 'fetch' | 'ocr' | 'tts' | 'asr'
  path: string
  unit: 'request' | 'page' | 'million_characters' | 'hour'
  unit_price: number
}

export interface ModelPlazaGroup {
  allow_messages_dispatch?: boolean
  claude_code_only?: boolean
  allow_claude_desktop?: boolean
  allow_image_generation?: boolean
  id: number
  name: string
  description: string
  platform: string
  /** 'standard' | 'subscription' */
  subscription_type: string
  rate_multiplier: number
  previous_rate_multiplier?: number | null
  rate_multiplier_changed_at?: string | null
  created_at?: string
  /** 登录且管理员为该用户配了专属倍率时返回；生效倍率 = user_rate ?? rate_multiplier。 */
  user_rate_multiplier?: number
  peak_rate_enabled: boolean
  peak_start: string
  peak_end: string
  peak_rate_multiplier: number
  is_exclusive: boolean
  /** 生图独立倍率：true 时图片计费模型的实付倍率取 image_rate_multiplier，不取分组/专属倍率。 */
  image_rate_independent: boolean
  image_rate_multiplier: number
  /** 视频独立倍率开启时，覆盖视频模型的分组/用户专属倍率。 */
  video_rate_independent: boolean
  video_rate_multiplier: number
  /** 分组是否启用长上下文阶梯计费；false 时实付列只展示最低档，官方阶梯仅供参考。 */
  long_context_pricing_enabled: boolean
  models: PlazaModel[]
  tool_prices?: PlazaToolPrice[]
}

export interface ModelPlazaResponse {
  /** 管理员配置的全局价格说明（Markdown）。 */
  description: string
  /** Display conversion only: 1 CNY buys this many balance credits; 0 means unset. */
  credits_per_cny?: number
  groups: ModelPlazaGroup[]
}

/** 获取模型广场数据。开关未启用时后端返回 404。 */
export async function getModelPlaza(options?: { signal?: AbortSignal }): Promise<ModelPlazaResponse> {
  const { data } = await apiClient.get<ModelPlazaResponse>('/model-plaza', {
    signal: options?.signal
  })
  return data
}

export const modelPlazaAPI = { getModelPlaza }

/** 登录后的原生工作台复用相同计价与分组权限，不改变公开广场开关。 */
export async function getWorkspaceModels(options?: { signal?: AbortSignal }): Promise<ModelPlazaResponse> {
  return (await apiClient.get<ModelPlazaResponse>('/workspace/models', { signal: options?.signal })).data
}

export default modelPlazaAPI
