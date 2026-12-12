import { nextTick } from 'vue'
import './gatewayMotion.css'

// 只给本次点击的入口和落地表单配对。直达、组合键开新页和减少动态效果仍由路由处理。
export async function openAuthGateway(event: MouseEvent, navigate: (event?: MouseEvent) => Promise<unknown>) {
  const button = event.currentTarget as HTMLElement
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey ||
    !document.startViewTransition || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    return navigate(event)
  }

  event.preventDefault()
  const root = document.documentElement
  if (root.classList.contains('gateway-morph')) return
  root.classList.add('gateway-morph')
  button.style.viewTransitionName = 'gateway-surface'
  root.style.setProperty('--gateway-origin', getComputedStyle(button).backgroundColor)
  try {
    const transition = document.startViewTransition(async () => {
      await navigate()
      await nextTick()
    })
    await transition.finished
  } finally {
    button.style.removeProperty('view-transition-name')
    root.style.removeProperty('--gateway-origin')
    root.classList.remove('gateway-morph')
  }
}
