import { computed, nextTick, onScopeDispose, shallowRef, watch, type ShallowRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useEventListener } from '@vueuse/core'
import { useAppStore } from '@/stores/app'
import { withPublicPricing, tutorialDocuments, tutorialHeadingElements, tutorialHref, type TutorialHeading } from '@/utils/tutorial'
import { useAuthStore } from '@/stores/auth'
import { useNavigationStore } from '@/stores/navigation'

export function useTutorial(content: Readonly<ShallowRef<HTMLElement | null>>) {
  const route = useRoute()
  const router = useRouter()
  const authStore = useAuthStore()
  const navigationStore = useNavigationStore()
  const app = useAppStore()
  const active = computed(() => {
    const id = route.name === 'PricingGuide' ? 'pricing-guide' : route.params.article
    const doc = tutorialDocuments.find(item => item.id === id) || tutorialDocuments[0]
    return withPublicPricing(doc, app.cachedPublicSettings?.checkin)
  })
  const toc = computed<TutorialHeading[]>(() => {
    if (active.value.help) return []
    const body = new DOMParser().parseFromString(active.value.body, 'text/html')
    return tutorialHeadingElements(body).map(item => ({
      id: item.id, title: item.textContent?.trim() || '', level: item.tagName === 'H3' ? 3 : 2,
    }))
  })
  const activeIndex = computed(() => tutorialDocuments.findIndex(item => item.id === active.value.id))
  const previous = computed(() => tutorialDocuments[activeIndex.value - 1])
  const next = computed(() => tutorialDocuments[activeIndex.value + 1])
  const activeSection = shallowRef('')
  let frame = 0

  function updateActiveSection() {
    if (frame) return
    frame = requestAnimationFrame(() => {
      frame = 0
      const body = content.value?.querySelector('.tutorial-main > .tutorial-body')
      const headings = body ? tutorialHeadingElements(body) : []
      let visible = ''
      for (const heading of headings) {
        if (heading.getBoundingClientRect().top > 112) break
        visible = heading.id
      }
      // 短章节在滚动到底时可能到不了页首，仍让可见的锚点获得高亮。
      const atBottom = window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 2
      if (atBottom && headings.length) {
        const linked = headings.find(heading => `#${heading.id}` === route.hash)
        const top = linked?.getBoundingClientRect().top
        visible = linked && top !== undefined && top >= 56 && top < window.innerHeight
          ? linked.id
          : headings[headings.length - 1].id
      }
      activeSection.value = visible || headings[0]?.id || ''
    })
  }

  watch([toc, content], updateActiveSection, { immediate: true, flush: 'post' })
  useEventListener(window, 'scroll', updateActiveSection, { passive: true })
  useEventListener(window, 'resize', updateActiveSection)
  onScopeDispose(() => cancelAnimationFrame(frame))

  // 文档独立展示后不再挂载控制台侧栏，已登录用户仍需确认教程更新已读。
  watch(() => authStore.user?.id, userID => {
    if (userID) void navigationStore.viewed('/tutorial')
  }, { immediate: true })

  watch(() => [route.name, route.params.article, route.hash], async () => {
    if (route.name !== 'WorkspaceTutorial' && route.name !== 'PricingGuide') return
    let hash = route.hash.slice(1)
    try {
      hash = decodeURIComponent(hash)
    } catch {
      hash = ''
    }
    const [legacyId, section] = hash.split('/')
    if (route.name === 'WorkspaceTutorial' && !route.params.article && tutorialDocuments.some(item => item.id === legacyId)) {
      await router.replace(tutorialHref(legacyId, section))
      return
    }
    if (route.params.article && !tutorialDocuments.some(item => item.id === route.params.article)) {
      await router.replace(tutorialHref())
      return
    }
    await nextTick()
    if (hash) {
      const element = document.getElementById(hash)
      if (element instanceof HTMLDetailsElement) element.open = true
    }
    updateActiveSection()
  }, { immediate: true, flush: 'post' })

  return { active, toc, activeSection, previous, next }
}
