import type { OAuthLoginProvider } from '@/api/auth'

type LoginMethod = OAuthLoginProvider | 'password' | 'passkey'
const KEY = 'ikun_last_sign_in_method'

export function lastLoginMethod() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

// 仅在认证成功后记录方式，不保存邮箱或任何凭据。
export function rememberLoginMethod(method: LoginMethod | null) {
  try {
    if (method) localStorage.setItem(KEY, method)
    else localStorage.removeItem(KEY)
  } catch {
    // 浏览器禁用存储时不影响登录。
  }
}
