import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createMemoryHistory, createRouter, RouterView, type Router } from 'vue-router'
import { createI18n } from 'vue-i18n'
import zhMisc from '@/i18n/locales/zh/misc'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import type { PublicSettings, User } from '@/types'
import { useOnboardingTour } from '../useOnboardingTour'

const SEEN_KEY = 'user_guide_21_user_v1_user_overview'

describe('用户端首次接入引导', () => {
  let wrapper: VueWrapper | undefined
  let tour: ReturnType<typeof useOnboardingTour>
  let router: Router
  const available = ref(true)

  async function mountTour(role: 'admin' | 'user' = 'user', id = 21) {
    useAuthStore().user = { id, role } as User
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
              ? h('input', { 'data-tour': 'key-form-name' })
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
        return () => h(RouterView)
      },
    }), {
      attachTo: document.body,
      global: { plugins: [router, createI18n({ legacy: false, locale: 'zh', messages: { zh: zhMisc } })] },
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

  it('以实际页面推进，表单和接入抽屉保留原生操作', async () => {
    await mountTour()
    useOnboardingStore().replay()
    expect(tour.steps.value.map(item => item.id)).toEqual(['models', 'create', 'connect', 'usage'])
    await tour.start()
    expect(router.currentRoute.value.path).toBe('/model-square')
    expect(document.querySelector('[data-tour="model-catalog-toolbar"]')?.classList.contains('ikun-tour-highlight')).toBe(true)
    await tour.nextStep()
    expect(tour.step.value?.id).toBe('create')
    expect(tour.targetAction.value).toBe(true)
    tour.openTarget()
    await settleTargets()
    expect(tour.dockOutlet.value?.dataset.tourDock).toBe('create')
    expect(document.querySelector('.ikun-tour-highlight')?.getAttribute('data-tour')).toBe('key-form-name')

    await tour.nextStep()
    expect(tour.step.value?.id).toBe('connect')
    expect(document.querySelector('[data-tour-dock="create"]')).toBeNull()
    tour.openTarget()
    await settleTargets()
    expect(tour.dockOutlet.value?.dataset.tourDock).toBe('connect')
    await tour.previous()
    expect(tour.step.value?.id).toBe('create')
    expect(document.querySelector('[data-tour-dock="connect"]')).toBeNull()

    await tour.nextStep()
    await tour.nextStep()
    expect(router.currentRoute.value.path).toBe('/usage')
    expect(document.querySelector('.ikun-tour-highlight')?.getAttribute('data-tour')).toBe('usage-records-head')
    await tour.nextStep()
    expect(tour.step.value).toBeUndefined()
    expect(document.querySelector('.ikun-tour-highlight')).toBeNull()
  })

  it('退出引导保留正在填写的表单，离开当前页面时清理高亮', async () => {
    await mountTour()
    useOnboardingStore().replay()
    await tour.start()
    await tour.nextStep()
    tour.openTarget()
    await settleTargets()
    const input = document.querySelector<HTMLInputElement>('[data-tour="key-form-name"]')!
    input.value = '未提交草稿'
    tour.stopTour()
    expect(document.querySelector('[data-tour-dock="create"]')).toBeTruthy()
    expect(input.value).toBe('未提交草稿')

    useOnboardingStore().replay()
    await tour.start()
    await router.push('/dashboard')
    await nextTick()
    expect(tour.step.value).toBeUndefined()
    expect(document.querySelector('.ikun-tour-highlight')).toBeNull()
  })

  it('跳过管理员隐藏的页面，拦截路由后不会停在载入状态', async () => {
    useAppStore().cachedPublicSettings = { menu_visibility: { '/model-square': false } } as PublicSettings
    await mountTour()
    useOnboardingStore().replay()
    expect(tour.steps.value.map(item => item.id)).toEqual(['create', 'connect', 'usage'])
    router.beforeEach(to => to.path !== '/keys')
    const warning = vi.spyOn(useAppStore(), 'showWarning')
    await tour.start()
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
