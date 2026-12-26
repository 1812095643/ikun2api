<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import AntPopover from 'ant-design-vue/es/popover'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import ChatIcon from './ChatIcon.vue'

const props = defineProps<{ model: string; levels: string[]; effort?: string; disabled: boolean }>()
const emit = defineEmits<{ change: [effort?: string]; picker: [] }>()
const { tr } = useChatText()
const button = ref<HTMLButtonElement>()
const slider = ref<HTMLInputElement>()
const open = shallowRef(false)
const preview = shallowRef<number>()
const steps = computed(() => {
  const names: Record<string, [string, string]> = {
    low: [tr('轻量', 'Light'), tr('快速处理简单问题', 'Quick responses for simpler questions')],
    medium: [tr('标准', 'Standard'), tr('平衡回答速度与思考深度', 'A balance of speed and reasoning')],
    high: [tr('深入', 'Extended'), tr('花更多时间思考复杂问题', 'Thinks longer about complex questions')],
  }
  return [
    [tr('默认', 'Default'), tr('由模型决定思考强度', 'Let the model choose how much to think')],
    ...props.levels.map(level => names[level] ?? [level, '']),
  ]
})
// 只有服务端允许的档位才能显式发送，默认档不传 effort。拖动仅预览，松手后才写入本机对话。
const current = computed(() => props.levels.indexOf(props.effort ?? '') + 1)
const index = computed(() => preview.value ?? current.value)
const title = computed(() => tr('思考强度','Thinking effort') + ' · ' + steps.value[current.value][0])
function commit(event: Event) {
  const i = (event.target as HTMLInputElement).valueAsNumber
  preview.value = undefined
  if (!props.disabled && i !== current.value) emit('change', i === 0 ? undefined : props.levels[i - 1])
}
function escape(event: KeyboardEvent) {
  if (!open.value) return
  event.stopPropagation()
  close()
}
function close() {
  open.value = false
  button.value?.focus({ preventScroll: true })
}
watch(() => props.disabled, disabled => { if (disabled) open.value = false })
watch([open, slider], ([visible, input]) => {
  if (!visible) preview.value = undefined
  // 弹层挂载时仍为隐藏状态，等定位完成再让方向键交给滑块。
  if (visible && input) requestAnimationFrame(() => {
    if (open.value && input === slider.value) input.focus({ preventScroll:true })
  })
}, { flush:'post' })
</script>

<template>
  <AntPopover v-model:open="open" trigger="click" placement="topRight" :arrow="false" destroy-tooltip-on-hide
    :align="{ offset:[36, -8] }" overlay-class-name="chat-effort-popover">
    <button ref="button" class="effort-trigger" :disabled="disabled" aria-haspopup="dialog" :aria-expanded="open"
      :aria-label="title" :title="open ? undefined : title" @keydown.esc="escape">
      {{ tr('思考', 'Thinking') }}<ChatIcon name="ChevronDownMd" :size="16" />
    </button>
    <template #content>
      <section class="effort-panel" role="dialog" :aria-label="tr('思考强度','Thinking effort')" @keydown.esc.prevent.stop="close">
        <button class="effort-model" :title="tr('选择模型与分组','Choose model and group')" :disabled="disabled"
          @click="close(); emit('picker')" @keydown.shift.tab.prevent="close">
          <span>{{ model }}</span><ChatIcon name="ChevronRight" :size="15" />
        </button>
        <div class="effort-level">{{ steps[index][0] }}</div>
        <div class="effort-scale" :style="{ '--fraction': index / levels.length }">
          <input ref="slider" type="range" min="0" :max="levels.length" step="1" :value="index" :disabled="disabled"
            :aria-label="tr('思考强度','Thinking effort')" :aria-valuetext="steps[index].join(' · ')"
            @input="preview = ($event.target as HTMLInputElement).valueAsNumber" @pointercancel="preview = undefined"
            @change="commit" @keydown.tab.exact.prevent="close" @keydown.enter.prevent="close">
          <div class="effort-track" aria-hidden="true">
            <div class="effort-fill" :class="{ empty: !index }" />
            <i v-for="(_, i) in steps" :key="i" :class="{ filled: i <= index }" />
          </div>
        </div>
        <p>{{ steps[index][1] }}</p>
      </section>
    </template>
  </AntPopover>
</template>

<style scoped>
.chat-tools .effort-trigger {
  flex:none; margin-left:auto; gap:4px; border-radius:20px; padding:0 11px;
  height:36px; font-size:14px; font-weight:500; color:var(--ink);
}
.effort-trigger[aria-expanded=true] { background:var(--hover) }
.effort-trigger .work-icon { color:var(--muted) }
:global(.chat-effort-popover.ant-popover .ant-popover-inner) {
  background:transparent; padding:0; border-radius:18px; box-shadow:none;
}
.effort-panel {
  --surface:#fff; --primary:#181818; --secondary:#646464; --track:#e7e7e7; --dot:#bcbcbc; --fill:#0285ff;
  --ring:rgb(0 0 0 / 7%); --shadow:rgb(0 0 0 / 13%);
  display:flex; flex-direction:column; align-items:center; width:min(320px,100vw - 24px);
  padding:9px 30px 22px; border-radius:18px; text-align:center;
  background:var(--surface); color:var(--primary); box-shadow:0 0 0 1px var(--ring), 0 4px 10px rgb(0 0 0 / 5%), 0 12px 34px var(--shadow);
  font:14px/1.45 -apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif;
}
:global(.dark .chat-effort-popover .effort-panel) {
  --surface:#303030; --primary:#f3f3f3; --secondary:#b4b4b4; --track:#525252; --dot:#383838; --fill:#519bff;
  --ring:rgb(255 255 255 / 9%); --shadow:rgb(0 0 0 / 26%);
}
.effort-model {
  display:inline-flex; gap:3px; align-items:center; justify-content:center; padding:6px 10px;
  max-width:100%; font-weight:500; line-height:20px; border-radius:9px; cursor:pointer;
}
.effort-model span { white-space:nowrap; overflow:hidden; text-overflow:ellipsis }
.effort-model:hover { background:var(--ring) }
.effort-model .work-icon { color:var(--secondary) }
.effort-level { font-size:15px; line-height:22px; margin-top:2px; font-weight:500 }
.effort-scale {
  --knob:24px; --rail:22px; --radius:calc(var(--knob) / 2);
  --center:calc(var(--radius) + (100% - var(--knob)) * var(--fraction));
  position:relative; width:100%; height:44px;
}
.effort-track {
  display:flex; align-items:center; justify-content:space-between; position:absolute;
  inset:0; height:var(--rail); margin:auto; pointer-events:none; border-radius:999px;
  background:var(--track); padding-inline:calc(var(--radius) - 2px);
}
.effort-fill {
  position:absolute; left:0; top:0; height:100%; width:var(--center); background:var(--fill);
  border-radius:var(--radius) 0 0 var(--radius); transition:width .14s cubic-bezier(.2,.7,.3,1);
}
.effort-fill.empty { width:0 }
.effort-track i { width:4px; height:4px; border-radius:50%; background:var(--dot); position:relative }
.effort-track .filled { background:rgb(255 255 255 / 40%) }
.effort-track::after {
  content:''; position:absolute; top:50%; left:var(--center); transform:translate(-50%,-50%);
  width:var(--knob); height:var(--knob); background:white; border-radius:50%;
  box-shadow:0 0 0 1px rgb(0 0 0 / 5%),0 1px 5px rgb(0 0 0 / 20%);
  transition:left .14s cubic-bezier(.2,.7,.3,1),transform .12s ease-out;
}
.effort-scale input {
  position:absolute; inset:0; height:100%; width:100%; margin:0; padding:0; border:none;
  appearance:none; opacity:0; cursor:pointer; touch-action:pan-y;
}
.effort-scale input::-webkit-slider-thumb { appearance:none; width:var(--knob); height:var(--knob) }
.effort-scale input::-moz-range-thumb { border:0; width:var(--knob); height:var(--knob) }
.effort-model:focus-visible, .effort-scale input:focus-visible + .effort-track { outline:2px solid var(--fill); outline-offset:4px }
.effort-scale input:active + .effort-track::after { transform:translate(-50%,-50%) scale(1.07) }
.effort-panel p { margin:4px 0 0; display:grid; align-items:center; min-height:40px; line-height:20px; color:var(--secondary); text-wrap:balance }
@media (max-width:760px) {
  .chat-tools .effort-trigger { height:44px; padding-inline:7px; gap:2px; font-size:13px }
  .effort-panel { margin-inline:12px }
}
@media (prefers-reduced-motion:reduce) {
  .effort-fill,.effort-track::after { transition:none }
}
@media (forced-colors:active) {
  .effort-scale input { appearance:auto; opacity:1 }
  .effort-track { display:none }
}
</style>
