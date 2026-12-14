// Canvas 不继承页面字体，图表从全站字族变量取值。
export function getConsoleFontFamily(): string | undefined {
  if (typeof document === 'undefined') return undefined
  return getComputedStyle(document.documentElement).getPropertyValue('--ikun-font-ui').trim() || undefined
}
