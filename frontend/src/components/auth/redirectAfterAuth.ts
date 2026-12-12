// 仅保留本站的目标路径，避免账号流程结束后再次回到登录表单。
export function redirectAfterAuth(value: unknown): string {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || value.includes('\\')) return '/dashboard'
  try {
    const url = new URL(value, window.location.origin)
    if (url.origin !== window.location.origin || /^\/(login|register|email-verify|forgot-password|reset-password)(?:\/|$)/.test(url.pathname)) return '/dashboard'
    return url.pathname + url.search + url.hash
  } catch {
    return '/dashboard'
  }
}
