<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { useDocumentVisibility, useElementSize, useFocusWithin, usePreferredReducedMotion } from '@vueuse/core'
import { CloseOutlined, RightOutlined, SoundOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import type { UserAnnouncement } from '@/types'

const props = defineProps<{ items: UserAnnouncement[]; paused: boolean }>()
const emit = defineEmits<{ open: [id: number]; dismiss: [] }>()
const { t } = useI18n()
const ticker = useTemplateRef<HTMLElement>('ticker')
const viewport = useTemplateRef<HTMLElement>('viewport')
const title = useTemplateRef<HTMLElement>('title')
const { width: viewportWidth } = useElementSize(viewport)
const { width: titleWidth } = useElementSize(title, undefined, { box: 'border-box' })
const hovered = shallowRef(false)
const { focused } = useFocusWithin(ticker)
const reducedMotion = usePreferredReducedMotion()
const visibility = useDocumentVisibility()

const index = shallowRef(0)
const enterFromRight = shallowRef(false)
const current = computed(() => props.items[index.value] ?? props.items[0])
const firstId = computed(() => props.items[0]?.id)
watch(firstId, () => {
  index.value = 0
  enterFromRight.value = false
})
const scrolling = computed(() => props.items.length > 1 && reducedMotion.value !== 'reduce'
  && viewportWidth.value > 0 && titleWidth.value > 0)
const paused = computed(() => props.paused || hovered.value || focused.value || visibility.value !== 'visible')
const scrollStyle = computed(() => {
  const start = enterFromRight.value ? Math.ceil(viewportWidth.value) : 0
  const width = Math.ceil(titleWidth.value)
  const distance = start + width
  // 每步移动一个像素，减少滚动时细笔画落在小数像素上的发虚。
  return {
    '--ticker-start': `${start}px`,
    '--ticker-end': `${-width}px`,
    '--ticker-steps': Math.max(1, distance),
    '--ticker-duration': `${Math.max(2.8, distance / 58)}s`,
    '--ticker-delay': enterFromRight.value ? '0s' : '1.8s',
  }
})

function next(automatic: boolean) {
  if (props.items.length < 2) return
  enterFromRight.value = automatic
  index.value = (index.value + 1) % props.items.length
}
</script>

<template>
  <aside v-if="current" ref="ticker" class="announcement-ticker" :aria-label="t('dashboard.latestAnnouncements')"
    @mouseenter="hovered = true" @mouseleave="hovered = false">
    <div class="announcement-ticker-inner">
      <span class="ticker-label" aria-hidden="true"><SoundOutlined /></span>
      <AntButton type="text" class="ticker-title" aria-haspopup="dialog" :aria-label="current.title" :title="current.title"
        @click="emit('open', current.id)">
        <span ref="viewport" class="ticker-viewport" aria-hidden="true">
          <span :key="current.id" ref="title" class="ticker-text"
            :class="{ 'is-scrolling': scrolling, 'is-paused': paused }" :style="scrollStyle"
            @animationend="next(true)">{{ current.title }}</span>
        </span>
      </AntButton>
      <div class="ticker-controls">
        <AntButton v-if="items.length > 1" type="text" class="ticker-control ticker-next"
          :aria-label="t('announcements.ticker.next')" :title="t('announcements.ticker.next')" @click="next(false)">
          <template #icon><RightOutlined /></template>
        </AntButton>
        <AntButton type="text" class="ticker-control ticker-dismiss"
          :aria-label="t('announcements.ticker.dismiss')" :title="t('announcements.ticker.dismiss')" @click="emit('dismiss')">
          <template #icon><CloseOutlined /></template>
        </AntButton>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.announcement-ticker {
  --ticker-height: 34px;
  --ticker-surface: color-mix(in srgb, var(--ikun-accent) 8%, var(--ikun-panel));
  position: absolute;
  inset-block: 0;
  inset-inline-end: 0;
  inline-size: var(--ikun-ticker-width);
  block-size: var(--ticker-height);
  margin-block: auto;
  border-radius: 999px;
  background: color-mix(in srgb, var(--ticker-surface) 80%, transparent);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--ikun-muted) 22%, transparent),
    0 3px 9px rgb(0 0 0 / .1), 0 8px 24px rgb(0 0 0 / .07);
}
.announcement-ticker-inner {
  display: flex;
  align-items: center;
  height: 100%;
  padding-inline: 11px 4px;
}
.ticker-label {
  display: inline-flex;
  flex: none;
  align-items: center;
  color: var(--ikun-accent);
  font-size: 15px;
}
.ticker-title.ant-btn {
  display: flex;
  align-items: center;
  flex: 1;
  min-width: 0;
  height: 100%;
  padding-inline: 3px;
  border-color: transparent;
  box-shadow: none;
  color: var(--ikun-text);
  font-size: var(--ikun-nav-font-size, 14px);
  font-weight: 400;
  text-align: start;
}
.ticker-title.ant-btn:hover { color: var(--ikun-text); background: var(--ikun-nav-hover); }
.ticker-viewport {
  display: block;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}
.ticker-text {
  display: block;
  overflow: hidden;
  padding-inline: 6px;
  text-overflow: ellipsis;
  white-space: nowrap;
  line-height: 1.5;
}
.ticker-text.is-scrolling {
  width: max-content;
  animation: ticker-scroll var(--ticker-duration) steps(var(--ticker-steps), end) var(--ticker-delay) both;
}
.ticker-text.is-paused { animation-play-state: paused; }
@keyframes ticker-scroll {
  from { transform: translateX(var(--ticker-start)); }
  to { transform: translateX(var(--ticker-end)); }
}
.ticker-controls { display: flex; flex: none; align-items: center; }
.ticker-control.ant-btn {
  display: grid;
  width: 27px;
  height: 27px;
  padding: 0;
  place-items: center;
  border-color: transparent;
  border-radius: 50%;
  box-shadow: none;
  color: var(--ikun-muted);
  font-size: 11px;
}
.ticker-control :deep(.anticon), .ticker-label :deep(.anticon) { display: flex; }
.ticker-control.ant-btn:hover { color: var(--ikun-text); background: var(--ikun-nav-hover); }
@media (prefers-reduced-motion: reduce) {
  .ticker-text.is-scrolling { width: auto; animation: none; }
}
@media (max-width: 600px) {
  .announcement-ticker { --ticker-height: 44px; }
  .announcement-ticker-inner { padding-inline-end: 0; }
  .ticker-control.ant-btn { width: 44px; height: 44px; font-size: 12px; }
}
@container ikun-topbar-center (max-width: 264px) {
  .announcement-ticker-inner { padding-inline-start: 3px; }
  .ticker-label, .ticker-next.ant-btn { display: none; }
}
</style>
