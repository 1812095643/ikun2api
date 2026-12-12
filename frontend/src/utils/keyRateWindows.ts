export const KEY_RATE_WINDOWS = [
  { label: '5h', fieldLabel: 'keys.rateLimit5h', limit: 'rate_limit_5h', used: 'usage_5h', reset: 'reset_5h_at' },
  { label: '1d', fieldLabel: 'keys.rateLimit1d', limit: 'rate_limit_1d', used: 'usage_1d', reset: 'reset_1d_at' },
  { label: '7d', fieldLabel: 'keys.rateLimit7d', limit: 'rate_limit_7d', used: 'usage_7d', reset: 'reset_7d_at' },
] as const
