<script setup lang="ts" generic="Value extends string">
import { onMounted, shallowRef, watch, type CSSProperties } from 'vue'
import { useResizeObserver } from '@vueuse/core'

const props = defineProps<{
  label: string
  options: readonly { value: Value; label: string }[]
}>()
const selected = defineModel<Value>({ required: true })
const group = shallowRef<HTMLDivElement | null>(null)
const thumb = shallowRef<CSSProperties>()

function alignThumb() {
  const button = group.value?.querySelector<HTMLButtonElement>('button[aria-pressed="true"]')
  if (!button) return
  // 使用布局坐标，按压时的缩放不会改变滑块的目标位置。
  thumb.value = {
    translate: `${button.offsetLeft}px ${button.offsetTop}px`,
    width: `${button.offsetWidth}px`,
    height: `${button.offsetHeight}px`,
  }
}

onMounted(alignThumb)
watch([selected, () => props.options], alignThumb, { flush: 'post' })
useResizeObserver(group, alignThumb)
</script>

<template>
  <div ref="group" class="dash-segment" role="group" :aria-label="label">
    <span v-if="thumb" class="dash-segment-thumb" :style="thumb" aria-hidden="true" />
    <button
      v-for="option in options" :key="option.value" type="button"
      :aria-pressed="selected === option.value" @click="selected = option.value"
    >
      {{ option.label }}
    </button>
  </div>
</template>
