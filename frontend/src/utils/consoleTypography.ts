// Canvas 不继承页面字体，图表从同一个控制台字族变量取值。
export function getConsoleFontFamily(): string | undefined {
  return getComputedStyle(document.documentElement).getPropertyValue('--ikun-font-ui').trim() || undefined
}
