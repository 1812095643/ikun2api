<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { drawFlight } from './flightShapes'

const props = defineProps<{ story: HTMLElement }>()
const canvas = useTemplateRef<HTMLCanvasElement>('art')
const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
let frame = 0
let observer: ResizeObserver | undefined
let lastProgress = -1
let slots: HTMLElement[] = []
let captions: HTMLElement[] = []
let stops: { scroll: number; center: number; width: number; height: number }[] = []

function measure() {
  const { story } = props
  const base = story.parentElement!.getBoundingClientRect().top
  stops = slots.map(slot => {
    const section = slot.closest<HTMLElement>('section')!
    const rect = slot.getBoundingClientRect()
    const offset = section.offsetTop
    return { scroll: offset, center: rect.top + rect.height / 2 - base + story.scrollTop - offset, width: rect.width, height: rect.height }
  })
  lastProgress = -1
  schedule()
}

function schedule() {
  if (!frame) frame = requestAnimationFrame(render)
}

function render() {
  frame = 0
  const image = canvas.value
  if (!image || stops.length !== 3) return
  const y = props.story.scrollTop
  const i = y <= stops[1].scroll ? 0 : 1
  const start = stops[i], end = stops[i + 1]
  const ratio = (y - start.scroll) / Math.max(1, end.scroll - start.scroll)
  const t = Math.max(0, Math.min(1, ratio))
  // 章节内共用一张画布，首尾则随对应页面正常进出视口。
  const fixed = motion.matches ? Math.round(t) : t
  const mix = (from: number, to: number) => from + fixed * (to - from)
  const center = mix(start.center, end.center) + mix(start.scroll, end.scroll) - y
  const size = Math.min(mix(start.width, end.width) / 1224, mix(start.height, end.height) / 355)
  const top = center - size * 177.5
  // 两屏交接时让上一段正文先隐去，不穿过纸张。
  captions.forEach((caption, j) => {
    const distance = Math.abs(i + t - j)
    const opacity = motion.matches || distance === 0 ? '' : String(Math.max(0, 1 - distance * 5))
    if (caption.style.opacity !== opacity) caption.style.opacity = opacity
  })
  image.hidden = top + size * 355 < props.story.offsetTop || top > props.story.offsetTop + props.story.clientHeight
  if (image.hidden || size <= 0) return
  image.style.transform = 'translate3d(-50%, ' + top + 'px, 0)'
  const progress = i + fixed
  if (progress === lastProgress) return
  lastProgress = progress
  const density = Math.min(window.devicePixelRatio || 1, 1.5)
  const width = Math.round(1224 * size * density)
  if (image.width !== width) {
    image.width = width
    image.height = Math.round(355 * size * density)
    image.style.width = 1224 * size + 'px'
  }
  const ctx = image.getContext('2d')
  if (ctx) drawFlight(ctx, progress)
}

onMounted(() => {
  slots = Array.from(props.story.querySelectorAll<HTMLElement>('.gateway-flight-slot'))
  captions = Array.from(props.story.querySelectorAll<HTMLElement>('.gateway-vision-copy'))
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(measure)
    observer.observe(props.story)
    for (const slot of slots) observer.observe(slot.parentElement!)
  }
  props.story.addEventListener('scroll', schedule, { passive: true })
  motion.addEventListener?.('change', measure)
  measure()
})

onBeforeUnmount(() => {
  props.story.removeEventListener('scroll', schedule)
  motion.removeEventListener?.('change', measure)
  observer?.disconnect()
  cancelAnimationFrame(frame)
})
</script>

<template>
  <canvas ref="art" class="gateway-flight-art" hidden aria-hidden="true" />
</template>

<style scoped>
.gateway-flight-art { position: absolute; left: 50%; top: 0; z-index: 1; pointer-events: none; max-width: none; }
</style>
