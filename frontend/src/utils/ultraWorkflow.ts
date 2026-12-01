export function usesCodexUltraEffort(model: string | null | undefined, effort: string | null | undefined): boolean {
  if (effort?.trim().toLowerCase() !== 'xhigh') return false
  const name = model?.trim().toLowerCase().split('/').at(-1) ?? ''
  return /^(?:gpt-6-astra|gpt-6\.1-sol|gpt-6\.2-(?:astra|sol))(?:$|-)/.test(name)
}
