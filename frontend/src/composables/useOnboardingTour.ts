import { computed, nextTick, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useEventListener, useMutationObserver } from '@vueuse/core'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import { useMenuVisibility } from './useMenuVisibility'
import { getUserSteps, type UserTourStep } from '@/components/Guide/userSteps'

interface OnboardingOptions {
  available: () => boolean
  autoStart?: boolean
}

const KEY_SUBMIT_TARGET = '[data-tour="key-form-submit"]'

export function useOnboardingTour(options: OnboardingOptions) {
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const auth = useAuthStore()
  const app = useAppStore()
  const store = useOnboardingStore()
  const { menuVisible } = useMenuVisibility()
  const welcomeOpen = shallowRef(false)
  const stepIndex = shallowRef(-1)
  const steps = shallowRef<UserTourStep[]>([])
  const moving = shallowRef(false)
  const dockOutlet = shallowRef<HTMLElement | null>(null)
  const highlight = shallowRef<HTMLElement | null>(null)
  const step = computed(() => steps.value[stepIndex.value])
  const targetAction = computed(() => !dockOutlet.value && highlight.value?.matches('[data-tour="keys-create-btn"], [data-tour="keys-connect-button"]') === true)
  const active = computed(() => welcomeOpen.value || Boolean(step.value) || moving.value)
  const canStart = computed(() => options.available() && !store.assistantOpen && route.path !== '/setup-assistant' &&
    (auth.isAdmin || (auth.user?.role === 'user' && !app.backendModeEnabled)))
  const observedPage = computed(() => step.value ? document.body : null)
  let autoTimer: ReturnType<typeof setTimeout> | undefined
  let seenKey = ''
  let generation = 0
  let frame = 0

  // 保留已读记录，让已经看过或关闭引导的账号继续沿用原来的选择。
  const storageKey = () => `${auth.isAdmin ? 'admin_guide' : 'user_guide'}_${auth.user?.id ?? 'guest'}_${auth.user?.role ?? 'user'}_v1_user_overview`
  function hasSeen() {
    try {
      return localStorage.getItem(storageKey()) === 'true'
    } catch {
      return false
    }
  }

  function markAsSeen(key: string) {
    try {
      localStorage.setItem(key, 'true')
    } catch {
      // 浏览器禁用存储时，仍允许当前会话继续操作。
    }
  }

  function clearHighlight() {
    highlight.value?.classList.remove('ikun-tour-highlight')
    highlight.value = null
  }

  function syncTargets() {
    if (!step.value || moving.value || route.path !== step.value.path) return
    const { id, targets, drawerTarget } = step.value
    const outlet = document.querySelector<HTMLElement>(`[data-tour-dock="${id}"]`)
    dockOutlet.value = outlet
    const selectors = outlet && drawerTarget ? [drawerTarget] : targets
    const element = selectors.flatMap(selector => [...document.querySelectorAll<HTMLElement>(selector)])
      .find(candidate => candidate.getBoundingClientRect().height > 0) ?? null
    if (element === highlight.value) return

    clearHighlight()
    highlight.value = element
    if (!element) return
    element.classList.add('ikun-tour-highlight')
    const rect = element.getBoundingClientRect()
    // 页面入口移到可见位置，抽屉内则让焦点和滚动继续由表单控制。
    if (!outlet && (rect.top < 60 || rect.bottom > window.innerHeight - 170)) {
      element.scrollIntoView?.({ block: 'center', inline: 'nearest' })
    }
  }

  function queueTargetSync() {
    if (frame) return
    frame = requestAnimationFrame(() => {
      frame = 0
      syncTargets()
    })
  }

  useMutationObserver(observedPage, queueTargetSync, {
    childList: true, subtree: true, attributeFilter: ['data-tour', 'data-tour-dock'],
  })
  useEventListener(window, 'resize', queueTargetSync)

  function stopTour() {
    if (!active.value) return
    generation++
    welcomeOpen.value = false
    stepIndex.value = -1
    moving.value = false
    dockOutlet.value = null
    clearHighlight()
    store.setUserPreview(false)
    markAsSeen(seenKey)
  }

  function openWelcome() {
    if (!canStart.value || active.value) return
    clearTimeout(autoTimer)
    steps.value = getUserSteps(menuVisible, auth.isSimpleMode)
    if (!steps.value.length) return
    seenKey = storageKey()
    welcomeOpen.value = true
  }

  async function moveTo(index: number) {
    if (moving.value || index < 0 || index >= steps.value.length) return
    const destination = steps.value[index]
    const token = ++generation
    moving.value = true
    if (step.value?.path === destination.path && dockOutlet.value && (step.value.id === 'create' || step.value.id === 'connect')) {
      store.closeKeyDrawer(step.value.id)
    }
    store.setUserPreview(auth.isAdmin)
    try {
      if (route.path !== destination.path) await router.push(destination.path)
      if (token !== generation) return
      if (route.path !== destination.path) {
        app.showWarning(t('onboarding.user.unavailable'))
        stopTour()
        return
      }

      dockOutlet.value = null
      clearHighlight()
      stepIndex.value = index
      welcomeOpen.value = false
      await nextTick()
    } catch {
      if (token === generation) {
        app.showWarning(t('onboarding.user.unavailable'))
        stopTour()
      }
    } finally {
      if (token === generation) {
        moving.value = false
        syncTargets()
      }
    }
  }

  async function nextStep(delay = 0) {
    const index = stepIndex.value
    const token = generation
    if (index < 0) return
    if (delay) await new Promise(resolve => setTimeout(resolve, delay))
    if (token !== generation || index !== stepIndex.value) return
    if (index === steps.value.length - 1) stopTour()
    else await moveTo(index + 1)
  }

  function isCurrentStep(selector: string) {
    return step.value?.id === 'create' && route.path === '/keys' && selector === KEY_SUBMIT_TARGET
  }

  function openTarget() {
    syncTargets()
    if (targetAction.value && highlight.value?.isConnected && !moving.value) highlight.value.click()
  }

  function scheduleAutoStart() {
    clearTimeout(autoTimer)
    if (route.path === '/keys' && (route.query?.setup === 'connect' || route.query?.setup === 'create')) return
  if (!options.autoStart || auth.user?.role !== 'user' || !canStart.value || !route.meta.requiresAuth || active.value || hasSeen()) return
    autoTimer = setTimeout(openWelcome, 1000)
  }

  watch(() => route.path, path => {
    if (!moving.value && active.value && path !== step.value?.path) stopTour()
  }, { flush: 'post' })

  watch(canStart, allowed => {
    if (!allowed) stopTour()
  }, { flush: 'post' })
  watch([canStart, () => route.path, () => auth.user?.id], scheduleAutoStart, { flush: 'post' })

  useEventListener(document, 'keydown', event => {
    if (event.key !== 'Escape' || !step.value || welcomeOpen.value || event.defaultPrevented) return
    // 抽屉、下拉框和弹窗优先处理各自的 Escape，普通页面上则退出引导。
    if (event.target instanceof Element && event.target.closest('.ant-drawer, [role="dialog"], [aria-expanded="true"]')) return
    stopTour()
  })

  onMounted(() => {
    store.setReplayCallback(openWelcome)
    store.setControlMethods({ nextStep, isCurrentStep })
    scheduleAutoStart()
  })

  onUnmounted(() => {
    clearTimeout(autoTimer)
    cancelAnimationFrame(frame)
    stopTour()
    store.setReplayCallback(null)
    store.clearControlMethods()
  })

  return {
    welcomeOpen, steps, step, stepIndex, moving, dockOutlet, targetAction, openTarget, stopTour,
    start: () => moveTo(0), previous: () => moveTo(stepIndex.value - 1), nextStep,
  }
}
