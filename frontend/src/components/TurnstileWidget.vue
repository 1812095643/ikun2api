<template>
  <div v-if="siteKey" class="turnstile-wrapper relative" :class="{ 'is-compact': displaySize === 'compact' }">
    <div
      v-if="loading"
      role="status"
      class="turnstile-loading pointer-events-none absolute inset-0 flex items-center justify-center rounded-lg border text-sm"
    >
      {{ t('auth.captchaLoading') }}
    </div>
    <div ref="containerRef" class="turnstile-container"></div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import { useResizeObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'

interface TurnstileRenderOptions {
  sitekey: string
  callback: (token: string) => void
  'expired-callback'?: () => void
  'error-callback'?: () => void
  theme?: 'light' | 'dark' | 'auto'
  size?: 'normal' | 'compact' | 'flexible'
}

interface TurnstileAPI {
  render: (container: HTMLElement, options: TurnstileRenderOptions) => string
  reset: (widgetId?: string) => void
  remove: (widgetId?: string) => void
}

declare global {
  interface Window {
    turnstile?: TurnstileAPI
    onTurnstileLoad?: () => void
  }
}

const props = withDefaults(
  defineProps<{
    siteKey: string
    theme?: 'light' | 'dark' | 'auto'
    size?: 'normal' | 'compact' | 'flexible'
  }>(),
  {
    theme: 'auto',
    size: 'flexible'
  }
)

const emit = defineEmits<{
  (e: 'verify', token: string): void
  (e: 'expire'): void
  (e: 'error'): void
}>()

const { t } = useI18n()
const loading = ref(true)
const containerRef = ref<HTMLElement | null>(null)
const widgetId = ref<string | null>(null)
const scriptLoaded = ref(false)
const displaySize = ref(props.size)

function syncSize() {
  const width = containerRef.value?.clientWidth
  if (!width) return
  const next = props.size === 'flexible' && width < 300 ? 'compact' : props.size
  if (next === displaySize.value) return
  displaySize.value = next
  if (widgetId.value) {
    // 切换尺寸需要重新渲染，旧的验证结果不能随新组件提交。
    emit('expire')
    renderWidget()
  }
}
useResizeObserver(containerRef, syncSize)

const loadScript = (): Promise<void> => {
  return new Promise((resolve, reject) => {
    if (window.turnstile) {
      scriptLoaded.value = true
      resolve()
      return
    }

    // Check if script is already loading
    const existingScript = document.querySelector('script[src*="turnstile"]')
    if (existingScript) {
      window.onTurnstileLoad = () => {
        scriptLoaded.value = true
        resolve()
      }
      return
    }

    const script = document.createElement('script')
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?onload=onTurnstileLoad'
    script.async = true
    script.defer = true

    window.onTurnstileLoad = () => {
      scriptLoaded.value = true
      resolve()
    }

    script.onerror = () => {
      reject(new Error('Failed to load Turnstile script'))
    }

    document.head.appendChild(script)
  })
}

const renderWidget = () => {
  if (!window.turnstile || !containerRef.value || !props.siteKey) {
    return
  }

  // Remove existing widget if any
  if (widgetId.value) {
    try {
      window.turnstile.remove(widgetId.value)
    } catch {
      // Ignore errors when removing
    }
    widgetId.value = null
  }

  loading.value = true
  containerRef.value.innerHTML = ''

  widgetId.value = window.turnstile.render(containerRef.value, {
    sitekey: props.siteKey,
    callback: (token: string) => {
      loading.value = false
      emit('verify', token)
    },
    'expired-callback': () => {
      emit('expire')
    },
    'error-callback': () => {
      loading.value = false
      emit('error')
    },
    theme: props.theme,
    size: displaySize.value
  })
  loading.value = false
}

const reset = () => {
  if (window.turnstile && widgetId.value) {
    window.turnstile.reset(widgetId.value)
  }
}

// Expose reset method to parent
defineExpose({ reset })

onMounted(async () => {
  if (!props.siteKey) {
    return
  }

  try {
    syncSize()
    await loadScript()
    renderWidget()
  } catch (error) {
    console.error('Failed to initialize Turnstile:', error)
    loading.value = false
    emit('error')
  }
})

onUnmounted(() => {
  if (window.turnstile && widgetId.value) {
    try {
      window.turnstile.remove(widgetId.value)
    } catch {
      // Ignore errors when removing
    }
  }
})

// Re-render when siteKey changes
watch(
  () => props.siteKey,
  (newKey) => {
    if (newKey && scriptLoaded.value) {
      renderWidget()
    }
  }
)
</script>

<style scoped>
.turnstile-wrapper {
  width: 100%;
  min-width: 0;
}

.turnstile-container {
  position: relative;
  width: 100%;
  min-height: 65px;
  line-height: 0;
}

/* 验证控件异步挂载，提示层留在控件下方，始终允许用户操作真实验证。 */
.turnstile-loading {
  color: var(--ikun-muted);
  border-color: var(--ikun-line);
  background: var(--ikun-canvas);
}

.is-compact .turnstile-container {
  min-height: 140px;
  display: grid;
  justify-content: center;
}
.turnstile-wrapper:not(.is-compact) .turnstile-container :deep(iframe) {
  width: 100% !important;
}
</style>
