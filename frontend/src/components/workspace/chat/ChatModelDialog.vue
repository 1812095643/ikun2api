<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { Selection } from '@/utils/chat/thread'
import type { ChatOffer } from '@/api/chat'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import ChatModelPicker from './ChatModelPicker.vue'

const props = defineProps<{
  anchor?: HTMLElement; mobile: boolean; offers: ChatOffer[]; selection?: Selection; active?: string; recent: string[]; favorites: string[]
  disabled: boolean; retrying: boolean; refreshing: boolean
}>()
const emit = defineEmits<{ close: []; choose: [offer: ChatOffer]; favorite: [id: string]; refresh: [] }>()
const { tr } = useChatText()
const dialog = ref<HTMLDialogElement>()

// 桌面端贴近输入框展开，长对话向上展开。手机端由 CSS 定位到底部。
function position() {
  const panel = dialog.value
  if (!panel) return
  const viewport = window.visualViewport
  const height = viewport?.height ?? window.innerHeight
  const top = viewport?.offsetTop ?? 0
  panel.style.setProperty('--available', `${height}px`)
  panel.style.setProperty('--bottom', `${Math.max(0,window.innerHeight - top - height)}px`)
  const rect = props.anchor?.getBoundingClientRect()
  if (!rect) return
  const bottomEdge = Math.min(rect.bottom,top + height - 10)
  const topEdge = Math.max(rect.top,top + 10)
  const below = height + top - bottomEdge - 20
  const above = topEdge - top - 20
  const up = below < 260 && above > below
  const width = Math.min(368, window.innerWidth - 24)
  const left = Math.max(12, Math.min(window.innerWidth - width - 12, rect.right - width))
  panel.style.setProperty('--picker-left', `${left}px`)
  panel.style.setProperty('--picker-top', `${up ? Math.min(topEdge,top + height) - 8 : Math.max(bottomEdge,top) + 8}px`)
  panel.style.setProperty('--picker-height', `${Math.max(130,up ? above : below)}px`)
  panel.classList.toggle('above', up)
}
function outside(event: MouseEvent) {
  if (event.target !== dialog.value) return
  const rect = dialog.value.getBoundingClientRect()
  if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) emit('close')
}
onMounted(async () => {
  position()
  dialog.value?.showModal()
  window.addEventListener('resize', position)
  window.visualViewport?.addEventListener('resize', position)
  await nextTick()
  if (!props.mobile) dialog.value?.querySelector('input')?.focus({ preventScroll:true })
  dialog.value?.querySelector('.selected')?.scrollIntoView({ block: 'nearest' })
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', position)
  window.visualViewport?.removeEventListener('resize', position)
  dialog.value?.close()
})
</script>
<template>
  <dialog ref="dialog" class="work-picker-dialog" :aria-label="tr('选择模型与分组','Models and groups')" @cancel.prevent="emit('close')" @click="outside">
    <ChatModelPicker :mobile="mobile" :offers="offers" :selection="selection" :active="active" :recent="recent" :favorites="favorites"
      :disabled="disabled" :retrying="retrying" :refreshing="refreshing" @refresh="emit('refresh')" @favorite="emit('favorite',$event)"
      @choose="emit('choose',$event)" @close="emit('close')" />
  </dialog>
</template>
