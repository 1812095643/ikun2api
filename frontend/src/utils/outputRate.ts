export type OutputRateMode = 'total' | 'generation'

interface OutputTiming {
  output_tokens: number
  duration_ms?: number | null
  first_token_ms?: number | null
  stream?: boolean
}

export function measureOutputRate(row: OutputTiming, mode: OutputRateMode): { value: number; basis: OutputRateMode } | null {
  const { output_tokens: tokens, duration_ms: duration, first_token_ms: firstToken } = row
  if (!Number.isFinite(tokens) || tokens < 0 || duration == null || !Number.isFinite(duration) || duration <= 0) return null
  if (mode === 'generation' && row.stream !== false && firstToken != null) {
    // 必须使用与 duration 相同起点的上游计时，不减去客户端上传或排队。
    if (!Number.isFinite(firstToken) || firstToken < 0 || firstToken > duration) return null
    if (firstToken < duration) {
      const value = tokens * 1000 / (duration - firstToken)
      if (value <= 3000) return { value, basis: 'generation' }
    }
  }
  const value = tokens * 1000 / duration
  return Number.isFinite(value) ? { value, basis: 'total' } : null
}

export function getOutputRate(row: OutputTiming, mode: OutputRateMode): number | null {
  return measureOutputRate(row, mode)?.value ?? null
}
