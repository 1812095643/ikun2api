import { computed, nextTick, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useEventListener, useMutationObserver, useResizeObserver } from '@vueuse/core'
import { driver, type Driver } from 'driver.js'
import 'driver.js/dist/driver.css'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import { useMenuVisibility } from './useMenuVisibility'
import { getUserSteps, type UserTourStep } from '@/components/Guide/userSteps'
import { userMenuPath } from '@/components/layout/userSidebarGroups'

interface OnboardingOptions {
  available: () => boolean
  autoStart?: boolean
}

const KEY_SUBMIT_TARGET = '[data-tour="key-form-submit"]'
const KEY_CREATE = '[data-tour-dock="create"]'
const KEY_CONNECT = '[data-tour-dock="connect"]'
const NOTICES = '[data-tour="announcements-panel"]'

function visibleTarget(selector: string) {
  return [...document.querySelectorAll<HTMLElement>(selector)].find(element => {
    const rect = element.getBoundingClientRect()
    return rect.width > 0 && rect.height > 0 && !element.closest('[inert]')
  })
}

function findTarget(item: UserTourStep) {
  if (item.menu && item.path) {
    const link = [...document.querySelectorAll<HTMLElement>('.ikun-sidebar [data-tour-path]')]
      .find(el => userMenuPath(el.dataset.tourPath!) === item.path)
    return link?.closest<HTMLElement>('.ant-menu-item') ?? link
  }
  if (item.id === 'connect') {
    if (document.querySelector(KEY_CONNECT)) {
      return visibleTarget('[data-tour="keys-connect-methods"]') ?? visibleTarget('.keys-access-head')
    }
    return visibleTarget(item.target) ?? visibleTarget('.keys-toolbar .setup-entry') ?? visibleTarget('[data-tour="keys-connect-help"]')
  }
  return visibleTarget(item.target)
    ?? (item.drawer === 'create' ? visibleTarget('[data-tour="key-form-group"]') : undefined)
    ?? (item.path && !item.menu ? visibleTarget('.ikun-page-breadcrumb') : undefined)
}

function rememberTarget(element: HTMLElement) {
  const attrs = ['aria-haspopup', 'aria-expanded', 'aria-controls']
  const saved = attrs.map(key => element.getAttribute(key))
  return () => {
    // 抽屉异步挂载可能在同一帧换两次目标，显式移除上个目标遗留的标记。
    element.classList.remove('driver-active-element', 'driver-no-interaction')
    attrs.forEach((key, i) => {
      const value = saved[i]
      if (value != null) element.setAttribute(key, value)
      else element.removeAttribute(key)
    })
  }
}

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
  const highlight = shallowRef<HTMLElement>()
  const step = computed(() => steps.value[stepIndex.value])
  const active = computed(() => welcomeOpen.value || Boolean(step.value) || moving.value)
  const canStart = computed(() => options.available() && !store.assistantOpen && route.path !== '/setup-assistant' &&
    (auth.isAdmin || (auth.user?.role === 'user' && !app.backendModeEnabled)))
  const observedPage = computed(() => step.value ? document.body : null)
  let spotlight: Driver | undefined
  let autoTimer: ReturnType<typeof setTimeout> | undefined
  let previousLayout: { collapsed: boolean; mobile: boolean; scrollTop: number } | undefined
  let consolePath = ''
  let seenKey = ''
  let generation = 0
  let frame = 0
  let noticesOpened = false
  let releaseTarget: (() => void) | undefined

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

  function closeNotices() {
    if (noticesOpened) window.dispatchEvent(new Event('ikun-tour-close-announcements'))
    noticesOpened = false
  }

  function stopTour() {
    if (!active.value) return
    generation++
    welcomeOpen.value = false
    stepIndex.value = -1
    moving.value = false
    cancelAnimationFrame(frame)
    frame = 0
    spotlight?.destroy()
    spotlight = undefined
    releaseTarget?.()
    releaseTarget = undefined
    highlight.value = undefined
    closeNotices()
    if (previousLayout) {
      app.setSidebarCollapsed(previousLayout.collapsed)
      app.setMobileOpen(previousLayout.mobile)
      const sidebar = document.querySelector('.ikun-sidebar-nav')
      if (sidebar) sidebar.scrollTop = previousLayout.scrollTop
      previousLayout = undefined
    }
    store.setUserPreview(false)
    markAsSeen(seenKey)
  }

  function openWelcome() {
    if (!canStart.value || active.value) return
    clearTimeout(autoTimer)
    steps.value = getUserSteps(store.userPages, menuVisible)
    seenKey = storageKey()
    welcomeOpen.value = true
  }

  function syncMenu(item: UserTourStep) {
    app.setMobileOpen(Boolean(item.menu && window.innerWidth < 1024))
  }

  function renderSpotlight(item: UserTourStep, element?: HTMLElement) {
    if (!spotlight) return
    const { id, label } = item
    const last = stepIndex.value === steps.value.length - 1
    const inAccess = id === 'connect' && Boolean(document.querySelector(KEY_CONNECT))
    const canConnect = id === 'connect' && !inAccess && element?.matches(item.target)
    const variant = inAccess ? 'inDrawer' : id === 'connect' && !canConnect ? 'empty' : 'description'
    const nextLabel = last ? t('onboarding.finishTour') :
      ['navigate', 'create', 'keySubmit', 'announcements'].includes(id) ? t(`onboarding.user.${id}.next`) : t('common.next')
    const restorePrevious = highlight.value !== element ? releaseTarget : undefined
    if (highlight.value !== element) {
      releaseTarget = element && rememberTarget(element)
      highlight.value = element
    }
    if (element) {
      const rect = element.getBoundingClientRect()
      if (item.menu || rect.top < 64 || rect.bottom > window.innerHeight - 60) {
        element.scrollIntoView?.({ block: 'center', inline: 'nearest', behavior: 'instant' })
      }
    }
    spotlight.highlight({
      element,
      disableActiveInteraction: !item.interactive || (id === 'connect' && !canConnect && !inAccess),
      popover: {
        side: item.menu && item.path ? 'right' : id === 'keySubmit' ? 'top' : 'bottom',
        align: 'center',
        showButtons: stepIndex.value ? ['previous', 'next', 'close'] : ['next', 'close'],
        showProgress: true,
        progressText: t('onboarding.user.progress', { current: stepIndex.value + 1, total: steps.value.length }),
        prevBtnText: t('onboarding.user.previous'),
        nextBtnText: nextLabel,
        onPopoverRender(popover) {
          // 站长可自定义菜单名，只写入纯文本，不交给 Driver 的 HTML 模板解析。
          popover.title.textContent = t(`onboarding.user.${id}.title`, { name: label })
          popover.description.textContent = t(`onboarding.user.${id}.${variant}`, { name: label })
          popover.title.style.display = popover.description.style.display = 'block'
          popover.closeButton.setAttribute('aria-label', t('onboarding.user.exit'))
          queueMicrotask(() => popover.nextButton.focus({ preventScroll: true }))
          if (id === 'create' || canConnect) {
            const button = document.createElement('button')
            button.type = 'button'
            button.className = 'tour-secondary'
            button.textContent = t(id === 'create' ? 'onboarding.user.create.skip' : 'onboarding.user.connect.open')
            button.onclick = () => id === 'create' ? goToConnect() : element?.click()
            popover.footerButtons.prepend(button)
          } else if (id === 'connect' && menuVisible('/tutorial')) {
            const link = document.createElement('a')
            link.className = 'tour-secondary'
            link.href = '/tutorial/import'
            link.target = '_blank'
            link.rel = 'noopener noreferrer'
            link.textContent = t('onboarding.user.connect.tutorial')
            popover.footerButtons.prepend(link)
          }
        },
      },
    })
    restorePrevious?.()
  }

  function syncTargets() {
    const item = step.value
    if (!item || moving.value || !spotlight) return
    if (item.id === 'create' && document.querySelector(KEY_CREATE)) {
      void nextStep()
      return
    }
    if (item.drawer === 'create' && !document.querySelector(KEY_CREATE)) {
      void moveTo(steps.value.findIndex(s => s.id === 'create'))
      return
    }
    if (item.id === 'announcements' && document.querySelector(NOTICES)) {
      void nextStep()
      return
    }
    const element = findTarget(item)
    if (element !== highlight.value) renderSpotlight(item, element)
    else spotlight.refresh()
  }

  function queueTargetSync() {
    if (!step.value || frame) return
    frame = requestAnimationFrame(() => {
      frame = 0
      syncTargets()
    })
  }

  async function moveTo(index = 0) {
    if (moving.value || index < 0 || index >= steps.value.length) return
    const destination = steps.value[index]
    const token = ++generation
    moving.value = true
    if (!previousLayout) {
      previousLayout = {
        collapsed: app.sidebarCollapsed,
        mobile: app.mobileOpen,
        scrollTop: document.querySelector('.ikun-sidebar-nav')?.scrollTop ?? 0,
      }
      store.setUserPreview(true)
      app.setSidebarCollapsed(false)
      consolePath = route.fullPath
      spotlight = driver({
        animate: false, allowKeyboardControl: false, overlayClickBehavior: () => {},
        overlayColor: '#101827', overlayOpacity: 0.62, stageRadius: 9, stagePadding: 5,
        popoverOffset: 12, popoverClass: 'ikun-tour-dock theme-tour-popover',
        onNextClick: () => void nextStep(), onPrevClick: () => void previous(), onCloseClick: stopTour,
      })
    }
    try {
      if (step.value?.drawer && step.value.drawer !== destination.drawer) store.closeKeyDrawer(step.value.drawer)
      if (destination.id !== 'notices') closeNotices()
      // 网页对话独占屏幕，没有控制台侧栏。下一次定位菜单前先返回进入对话前的页面。
      if (route.path === '/chat' && destination.id !== 'chat') {
        await router.push(consolePath)
        if (token !== generation) return
      }
      if (destination.path && !destination.menu && route.path !== destination.path) {
        if (destination.id === 'chat') consolePath = route.fullPath
        await router.push(destination.path)
        if (route.path !== destination.path) throw new Error('Navigation cancelled')
      }
      if (token !== generation) return
      stepIndex.value = index
      syncMenu(destination)
      await nextTick()
      if (token !== generation) return
      if (destination.drawer === 'create' && !document.querySelector(KEY_CREATE)) {
        visibleTarget('[data-tour="keys-create-btn"]')?.click()
        await nextTick()
      }
      if (destination.id === 'notices') {
        noticesOpened = true
        if (!document.querySelector(NOTICES)) window.dispatchEvent(new Event('ikun-open-announcements'))
        await nextTick()
        if (!visibleTarget(destination.target)) await new Promise(requestAnimationFrame)
      }
      if (token !== generation) return
      welcomeOpen.value = false
      renderSpotlight(destination, findTarget(destination))
      queueTargetSync()
    } catch {
      if (token === generation) {
        app.showWarning(t('onboarding.user.unavailable'))
        stopTour()
      }
    } finally {
      if (token === generation) moving.value = false
    }
  }

  async function nextStep(delay = 0) {
    const index = stepIndex.value
    const token = generation
    if (index < 0 || moving.value) return
    if (delay) await new Promise(resolve => setTimeout(resolve, delay))
    if (token !== generation || index !== stepIndex.value) return
    if (index === steps.value.length - 1) stopTour()
    else await moveTo(index + 1)
  }

  function goToConnect() {
    return moveTo(steps.value.findIndex(item => item.id === 'connect'))
  }

  function previous() {
    if (step.value?.id === 'connect') return moveTo(steps.value.findIndex(item => item.id === 'create'))
    return moveTo(stepIndex.value - 1)
  }

  function isCurrentStep(selector: string) {
    return route.path === '/keys' && selector === KEY_SUBMIT_TARGET &&
      (step.value?.id === 'create' || step.value?.drawer === 'create')
  }

  function scheduleAutoStart() {
    clearTimeout(autoTimer)
    if (route.path === '/keys' && (route.query?.setup === 'connect' || route.query?.setup === 'create')) return
    if (!options.autoStart || auth.user?.role !== 'user' || !canStart.value || !route.meta.requiresAuth || active.value || hasSeen()) return
    autoTimer = setTimeout(openWelcome, 1000)
  }

  watch(() => store.userPages, items => {
    if (welcomeOpen.value && !moving.value) steps.value = getUserSteps(items, menuVisible)
  })

  watch(() => route.path, path => {
    if (!moving.value && active.value && path !== step.value?.path) stopTour()
  }, { flush: 'post' })

  watch(canStart, allowed => {
    if (!allowed && route.path !== '/chat') stopTour()
  }, { flush: 'post' })
  watch([canStart, () => route.path, () => auth.user?.id], scheduleAutoStart, { flush: 'post' })

  // 点击真实菜单与浮层的“进入页面”走同一条路径，当前页重复点击也能推进。
  useEventListener(document, 'click', event => {
    if (step.value?.id !== 'navigate' || !(event.target instanceof Node) || !highlight.value?.contains(event.target)) return
    if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    event.stopPropagation()
    void nextStep()
  }, true)
  useEventListener(document, 'change', event => {
    if (step.value?.id === 'keyGroup' && event.target instanceof HTMLInputElement && event.target.name === 'key-group') void nextStep()
  })
  useEventListener(document, 'keydown', event => {
    if (!step.value || event.defaultPrevented || event.isComposing) return
    const target = event.target instanceof Element ? event.target : null
    if (target?.closest('.ant-select-open, .ant-select-dropdown')) return
    if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      stopTour()
      return
    }
    if (target?.closest('input, textarea, select, [contenteditable="true"], .ant-select')) return
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault()
      if (event.key === 'ArrowLeft') void previous()
      else void nextStep()
    }
  }, true)

  useMutationObserver(observedPage, queueTargetSync, {
    childList: true, subtree: true, attributeFilter: ['data-tour', 'data-tour-dock', 'inert'],
  })
  // Ant 菜单悬停会重写整段 class，不能让鼠标刚移入就丢失高亮和点击区域。
  useMutationObserver(highlight, () => {
    const element = highlight.value
    if (!element || element !== spotlight?.getActiveElement() || element.classList.contains('driver-active-element')) return
    element.classList.add('driver-active-element')
    element.classList.toggle('driver-no-interaction', Boolean(spotlight.getActiveStep()?.disableActiveInteraction))
  }, { attributes: true, attributeFilter: ['class'] })
  useResizeObserver(highlight, queueTargetSync)
  useEventListener(document, 'scroll', queueTargetSync, true)
  useEventListener(document, 'transitionend', queueTargetSync, true)
  useEventListener(window, 'resize', () => {
    if (step.value) syncMenu(step.value)
    queueTargetSync()
  })

  onMounted(() => {
    store.setReplayCallback(openWelcome)
    // 创建成功可能来自表单回车，不论停在哪个字段，都进入刚创建的密钥的接入抽屉。
    store.setControlMethods({ nextStep: delay => isCurrentStep(KEY_SUBMIT_TARGET) ? goToConnect() : nextStep(delay), isCurrentStep })
    scheduleAutoStart()
  })

  onUnmounted(() => {
    clearTimeout(autoTimer)
    stopTour()
    store.setReplayCallback(null)
    store.clearControlMethods()
  })

  return { welcomeOpen, steps, step, stepIndex, moving, highlight, stopTour, start: moveTo, previous, nextStep }
}
