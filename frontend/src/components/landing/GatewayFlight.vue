<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { drawFlight } from './flightShapes'

const props = defineProps<{ story: HTMLElement }>()
const canvas = useTemplateRef<HTMLCanvasElement>('art')
const motion = window.matchMedia('(prefers-reduced-motion: reduce)')
let frame = 0
let observer: ResizeObserver | undefined
let lastProgress = Number.NaN
const flightDuration = 3600
let arrival = 0
let lastTime = 0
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
  lastProgress = Number.NaN
  schedule()
}

function schedule() {
  if (!frame) frame = requestAnimationFrame(render)
}

function render(now: number) {
  frame = 0
  const image = canvas.value
  if (!image || stops.length !== 3) return
  const y = props.story.scrollTop
  const i = y <= stops[1].scroll ? 0 : 1
  const start = stops[i], end = stops[i + 1]
  const ratio = (y - start.scroll) / Math.max(1, end.scroll - start.scroll)
  const t = Math.max(0, Math.min(1, ratio))
  const fixed = motion.matches ? Math.round(t) : t
  const mix = (from: number, to: number) => from + fixed * (to - from)
  // 原生滚动吸附通常比飞行更快。只限制进场速度，不拦截翻页或反向滚动。
  const target = Math.max(0, Math.min(1, (y / Math.max(1, stops[0].scroll) - 0.24) / 0.76))
  const step = lastTime ? Math.min(64, now - lastTime) / flightDuration : 0
  lastTime = now
  if (motion.matches || i > 0 || t >= 0.5) arrival = 1
  else if (target === 0) arrival = 0
  else arrival = Math.min(target, Math.max(arrival + step, t * 2))
  if (arrival < target) schedule()
  const entering = arrival < 1
  const size = Math.min(mix(start.width, end.width) / 1224, mix(start.height, end.height) / 355)
  const center = entering
    ? stops[0].center + (stops[0].scroll - Math.min(y, stops[0].scroll)) * 0.65
    : mix(start.center, end.center) + mix(start.scroll, end.scroll) - y
  const top = center - size * 177.5
  // 两屏交接时让上一段正文先隐去，不穿过纸张。
  captions.forEach((caption, j) => {
    const distance = Math.abs(i + t - j)
    const opacity = motion.matches || distance === 0 ? '' : String(Math.max(0, 1 - distance * 5))
    if (caption.style.opacity !== opacity) caption.style.opacity = opacity
  })
  image.hidden = arrival === 0 || top + size * 355 < props.story.offsetTop || top > props.story.offsetTop + props.story.clientHeight
  if (image.hidden || size <= 0) return
  // 仅进场时多留翼尖空间，落位后沿用折纸动画的原始画幅。
  const viewport = props.story.clientWidth / size
  const artWidth = entering ? Math.max(1224, viewport) : 1224
  const artHeight = entering ? 700 : 355
  image.style.transform = 'translate3d(-50%, ' + (center - size * artHeight / 2) + 'px, 0)'
  const progress = entering ? arrival - 1 : i + fixed
  if (progress === lastProgress) return
  lastProgress = progress
  const density = Math.min(window.devicePixelRatio || 1, 1.5)
  const width = Math.round(artWidth * size * density)
  const height = Math.round(artHeight * size * density)
  if (image.width !== width || image.height !== height) {
    image.width = width
    image.height = height
  }
  image.style.width = artWidth * size + 'px'
  image.style.height = artHeight * size + 'px'
  const ctx = image.getContext('2d')
  if (!ctx) return
  ctx.setTransform(width / artWidth, 0, 0, height / artHeight, width / 2, height / 2)
  ctx.clearRect(-artWidth / 2, -artHeight / 2, artWidth, artHeight)
  ctx.translate(-612, -177.5)
  drawFlight(ctx, entering ? 0 : i + fixed, arrival, viewport)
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
