import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createMemoryHistory, createRouter, RouterView, type Router } from 'vue-router'
import { createI18n } from 'vue-i18n'
import zhMisc from '@/i18n/locales/zh/misc'
import zhCommon from '@/i18n/locales/zh/common'
import { getUserSteps } from '@/components/Guide/userSteps'
import { menuPageGroups } from '@/config/menuPages'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import type { PublicSettings, User } from '@/types'
import { useOnboardingTour } from '../useOnboardingTour'

const SEEN_KEY = 'user_guide_21_user_v1_user_overview'

describe('用户端全站聚光灯引导', () => {
  let wrapper: VueWrapper | undefined
  let tour: ReturnType<typeof useOnboardingTour>
  let router: Router
  const available = ref(true)

  async function mountTour(role: 'admin' | 'user' = 'user', id = 21) {
    useAuthStore().user = { id, role } as User
    const pages = ['/dashboard', '/model-square', '/keys', '/usage'].map(path => ({ path, label: path }))
    useOnboardingStore().userPages = pages
    const ModelPage = { render: () => h('div', { 'data-tour': 'model-catalog-toolbar' }) }
    const UsagePage = { render: () => h('header', { 'data-tour': 'usage-records-head' }) }
    const KeysPage = defineComponent({
      setup() {
        const drawer = ref<'create' | 'connect' | null>(null)
        const store = useOnboardingStore()
        store.setKeyDrawerCloseCallback(kind => { if (drawer.value === kind) drawer.value = null })
        return () => h('main', [
          h('button', { 'data-tour': 'keys-create-btn', onClick: () => { drawer.value = 'create' } }),
          h('button', { 'data-tour': 'keys-connect-button', onClick: () => { drawer.value = 'connect' } }),
          drawer.value && h('section', { role: 'dialog' }, [
            h('div', { 'data-tour-dock': drawer.value }),
            drawer.value === 'create'
              ? h('div', { class: 'keys-editor-fields' }, [
                h('input', { 'data-tour': 'key-form-name' }),
                h('section', { id: 'key-form-group', 'data-tour': 'key-form-group' }, [
                  h('nav', { 'data-tour': 'key-form-provider' }),
                  h('div', { class: 'picker-results' }, [h('input', { type: 'radio', name: 'key-group' })]),
                  h('aside', { class: 'group-detail' }),
                ]),
                h('div', { class: 'keys-advanced' }),
                h('button', { 'data-tour': 'key-form-submit' }),
              ])
              : h('div', { 'data-tour': 'keys-connect-methods' }),
          ]),
        ])
      },
    })
    router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/setup-assistant', component: { render: () => h('main') }, meta: { requiresAuth: true } },
      { path: '/dashboard', component: { render: () => h('main') }, meta: { requiresAuth: true } },
      { path: '/model-square', component: ModelPage, meta: { requiresAuth: true } },
      { path: '/keys', component: KeysPage, meta: { requiresAuth: true } },
      { path: '/usage', component: UsagePage, meta: { requiresAuth: true } },
    ] })
    await router.push('/dashboard')
    wrapper = mount(defineComponent({
      setup() {
        tour = useOnboardingTour({ available: () => available.value, autoStart: true })
        return () => h('div', [
          h('nav', { class: 'ikun-sidebar' }, pages.map(page => h('a', { 'data-tour-path': page.path }, page.label))),
          h('button', { 'data-tour': 'header-user-menu' }),
          h(RouterView),
        ])
      },
    }), {
      attachTo: document.body,
      global: { plugins: [router, createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zhCommon, ...zhMisc } } })] },
    })
  }

  async function settleTargets() {
    await nextTick()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(32)
    await nextTick()
  }

  beforeEach(() => {
    setActivePinia(createPinia())
    available.value = true
    localStorage.clear()
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'requestAnimationFrame', 'cancelAnimationFrame'] })
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(30, 70, 160, 40))
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = undefined
    vi.useRealTimers()
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('接入助手全页和侧栏均暂停新手弹窗，退出后恢复', async () => {
    await mountTour()
    await router.push('/setup-assistant')
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(false)
    await router.push('/keys')
    useOnboardingStore().assistantOpen = true
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(false)
    useOnboardingStore().assistantOpen = false
    await nextTick()
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(true)
  })

  it('首次只打开欢迎面板，跳过后按账号记住选择，并允许从菜单重播', async () => {
    await mountTour()
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(true)
    expect(router.currentRoute.value.path).toBe('/dashboard')
    tour.stopTour()
    expect(localStorage.getItem(SEEN_KEY)).toBe('true')
    wrapper!.unmount()

    await mountTour()
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(false)
    useOnboardingStore().replay()
    expect(tour.welcomeOpen.value).toBe(true)
    wrapper!.unmount()

    await mountTour('user', 22)
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(true)
  })

  it('逐项覆盖用户菜单，隐藏页不引导，独立画布不跳转，站点扩展页可进入', () => {
    const pages = menuPageGroups.find(group => group.id === 'user')!.pages.map(page => ({ path: page.path, label: page.zh }))
    const all = getUserSteps(pages, () => true)
    expect(all.filter(s => s.chapter).map(s => s.path).sort()).toEqual(pages.map(p => p.path).sort())
    for (const page of pages) {
      expect(all.some(s => s.path === page.path && !['navigate', 'custom'].includes(s.id))).toBe(true)
    }
    expect(all.filter(s => s.path === '/image-studio')).toMatchObject([{ id: 'studio', menu: true }])
    const visible = getUserSteps([...pages, { path: '/custom/docs', label: '帮助' }], path =>
      !['/keys', '/announcements', '/tutorial'].includes(path))
    expect(visible.some(s => s.path === '/keys' || ['announcements', 'notices', 'tutorial'].includes(s.id))).toBe(false)
    expect(visible).toContainEqual(expect.objectContaining({ id: 'custom', path: '/custom/docs', label: '帮助' }))
  })

  it('从高亮菜单进入实际页面，逐步定位新版密钥表单与接入抽屉', async () => {
    await mountTour()
    useOnboardingStore().replay()
    await tour.start(tour.steps.value.findIndex(s => s.path === '/model-square'))
    await settleTargets()
    expect(document.querySelector('.driver-overlay path')).toBeTruthy()
    expect(document.querySelector('.driver-active-element')?.getAttribute('data-tour-path')).toBe('/model-square')
    tour.highlight.value!.click()
    await settleTargets()
    expect(router.currentRoute.value.path).toBe('/model-square')
    expect(tour.highlight.value?.dataset.tour).toBe('model-catalog-toolbar')
    await tour.nextStep()
    expect(tour.highlight.value?.dataset.tourPath).toBe('/keys')
    await tour.nextStep()
    expect(tour.step.value?.id).toBe('create')
    tour.highlight.value!.click()
    await settleTargets()
    expect(tour.highlight.value?.dataset.tour).toBe('key-form-name')
    await tour.nextStep()
    expect(tour.step.value?.id).toBe('keyFunding')
    await tour.nextStep()
    expect(tour.highlight.value?.dataset.tour).toBe('key-form-provider')
    await tour.nextStep()
    tour.highlight.value!.querySelector('input')!.click()
    await settleTargets()
    expect(tour.step.value?.id).toBe('keyDetail')
    await tour.nextStep()
    expect(tour.step.value?.id).toBe('keyLimits')
    await tour.nextStep()
    expect(tour.highlight.value?.dataset.tour).toBe('key-form-submit')
    await tour.nextStep()
    expect(tour.step.value?.id).toBe('connect')
    expect(document.querySelector('[data-tour-dock="create"]')).toBeNull()
    tour.highlight.value!.click()
    await settleTargets()
    expect(tour.highlight.value?.dataset.tour).toBe('keys-connect-methods')
    await tour.previous()
    expect(tour.step.value?.id).toBe('create')
    expect(document.querySelector('[data-tour-dock="connect"]')).toBeNull()

    document.querySelector<HTMLButtonElement>('.tour-secondary')!.click()
    await settleTargets()
    await tour.nextStep()
    await tour.nextStep()
    expect(router.currentRoute.value.path).toBe('/usage')
    expect(tour.highlight.value?.dataset.tour).toBe('usage-records-head')
    tour.stopTour()
    expect(tour.step.value).toBeUndefined()
    expect(document.querySelector('.driver-active-element, .driver-overlay, .driver-popover')).toBeNull()
  })

  it('退出引导保留正在填写的表单，离开当前页面时清理高亮', async () => {
    await mountTour()
    useOnboardingStore().replay()
    await tour.start(tour.steps.value.findIndex(s => s.path === '/keys'))
    await tour.nextStep()
    await tour.nextStep()
    await settleTargets()
    const input = document.querySelector<HTMLInputElement>('[data-tour="key-form-name"]')!
    input.value = '未提交草稿'
    tour.stopTour()
    expect(document.querySelector('[data-tour-dock="create"]')).toBeTruthy()
    expect(input.value).toBe('未提交草稿')

    useOnboardingStore().replay()
    await tour.start(tour.steps.value.findIndex(s => s.id === 'models'))
    await router.push('/dashboard')
    await nextTick()
    expect(tour.step.value).toBeUndefined()
    expect(document.querySelector('.driver-overlay')).toBeNull()
  })

  it('跳过管理员隐藏的页面，拦截路由后不会停在载入状态', async () => {
    useAppStore().cachedPublicSettings = { menu_visibility: { '/model-square': false } } as PublicSettings
    await mountTour()
    useOnboardingStore().replay()
    expect(tour.steps.value.some(item => item.path === '/model-square')).toBe(false)
    router.beforeEach(to => to.path !== '/keys')
    const warning = vi.spyOn(useAppStore(), 'showWarning')
    await tour.start(tour.steps.value.findIndex(s => s.path === '/keys'))
    await tour.nextStep()
    expect(tour.moving.value).toBe(false)
    expect(tour.welcomeOpen.value).toBe(false)
    expect(router.currentRoute.value.path).toBe('/dashboard')
    expect(warning).toHaveBeenCalledOnce()
  })

  it('管理员可手动预览，普通用户受后台模式限制', async () => {
    useAppStore().cachedPublicSettings = { backend_mode_enabled: true } as PublicSettings
    await mountTour('admin')
    await vi.advanceTimersByTimeAsync(1100)
    expect(tour.welcomeOpen.value).toBe(false)
    useOnboardingStore().replay()
    await tour.start()
    expect(useOnboardingStore().userPreview).toBe(true)
    tour.stopTour()
    expect(useOnboardingStore().userPreview).toBe(false)
    wrapper!.unmount()

    await mountTour('user')
    useOnboardingStore().replay()
    expect(tour.welcomeOpen.value).toBe(false)
  })
})
