import { createI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { formatSiteBranding } from '@/utils/branding'

type LocaleCode = 'en' | 'zh'

type LocaleMessages = Record<string, any>

const LOCALE_KEY = 'sub2api_locale'
const DEFAULT_LOCALE: LocaleCode = 'en'

const localeLoaders: Record<LocaleCode, () => Promise<{ default: LocaleMessages }>> = {
  en: () => import('./locales/en/user'),
  zh: () => import('./locales/zh/user')
}

function isLocaleCode(value: string): value is LocaleCode {
  return value === 'en' || value === 'zh'
}

function getDefaultLocale(): LocaleCode {
  let saved: string | null = null
  try { saved = localStorage.getItem(LOCALE_KEY) } catch { /* Third-party frames can deny storage. */ }
  if (saved && isLocaleCode(saved)) {
    return saved
  }

  const browserLang = navigator.language.toLowerCase()
  if (browserLang.startsWith('zh')) {
    return 'zh'
  }

  return DEFAULT_LOCALE
}

export const i18n = createI18n({
  legacy: false,
  locale: getDefaultLocale(),
  fallbackLocale: DEFAULT_LOCALE,
  messages: {},
  // 禁用 HTML 消息警告 - 引导步骤使用富文本内容（driver.js 支持 HTML）
  // 这些内容是内部定义的，不存在 XSS 风险
  warnHtmlMessage: false,
  postTranslation: message => typeof message === 'string' ? formatSiteBranding(message, useAppStore().siteName) : message
})

const loadedLocales = new Set<LocaleCode>()

export async function loadLocaleMessages(locale: LocaleCode): Promise<void> {
  if (loadedLocales.has(locale)) {
    return
  }

  const loader = localeLoaders[locale]
  const module = await loader()
  i18n.global.setLocaleMessage(locale, module.default)
  loadedLocales.add(locale)
}

const adminLocaleLoaders = {
  en: () => import('./locales/en/adminMessages'),
  zh: () => import('./locales/zh/adminMessages'),
}
const activeAdminLoads = new Map<LocaleCode, Promise<void>>()

export async function loadAdminLocaleMessages(locale: LocaleCode = getLocale()): Promise<void> {
  let load = activeAdminLoads.get(locale)
  if (!load) {
    load = (async () => {
      await loadLocaleMessages(locale)
      const { default: adminMessages } = await adminLocaleLoaders[locale]()
      // 管理端包包含完整的 admin 词条，替换该命名空间，避免原地改写公共包的共享对象。
      i18n.global.setLocaleMessage(locale, {
        ...i18n.global.getLocaleMessage(locale),
        ...adminMessages,
      })
    })().catch(error => { activeAdminLoads.delete(locale); throw error })
    activeAdminLoads.set(locale, load)
  }
  await load
}

export async function initI18n(): Promise<void> {
  const current = getLocale()
  await loadLocaleMessages(current)
  document.documentElement.setAttribute('lang', current)
}

export async function setLocale(locale: string): Promise<void> {
  if (!isLocaleCode(locale)) {
    return
  }

  await loadLocaleMessages(locale)
  const { useAuthStore } = await import('@/stores/auth')
  const authStore = useAuthStore()
  if (authStore.isAdmin) await loadAdminLocaleMessages(locale)
  i18n.global.locale.value = locale
  localStorage.setItem(LOCALE_KEY, locale)
  document.documentElement.setAttribute('lang', locale)

  // 同步更新浏览器页签标题，使其跟随语言切换
  const { resolveRouteDocumentTitle } = await import('@/router/title')
  const { default: router } = await import('@/router')
  const { useAppStore } = await import('@/stores/app')
  const { useAdminSettingsStore } = await import('@/stores/adminSettings')
  const route = router.currentRoute.value
  const appStore = useAppStore()
  const adminSettingsStore = useAdminSettingsStore()
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems, { menuLabels: { ...appStore.cachedPublicSettings?.menu_labels, ...(authStore.isAdmin ? adminSettingsStore.menuLabels : {}) } })
}

export function getLocale(): LocaleCode {
  const current = i18n.global.locale.value
  return isLocaleCode(current) ? current : DEFAULT_LOCALE
}

export const availableLocales = [
  { code: 'en', name: 'English', flag: '🇺🇸' },
  { code: 'zh', name: '中文', flag: '🇨🇳' }
] as const

export default i18n
