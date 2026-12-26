<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { Selection } from '@/utils/chat/thread'
import type { ChatOffer } from '@/api/chat'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import ChatModelPicker from './ChatModelPicker.vue'

const props = defineProps<{
  mobile: boolean; offers: ChatOffer[]; selection?: Selection; active?: string; recent: string[]; favorites: string[]
  disabled: boolean; retrying: boolean; refreshing: boolean; showRoutes?: boolean
}>()
const emit = defineEmits<{ close: []; choose: [offer: ChatOffer]; favorite: [id: string]; refresh: [] }>()
const { tr } = useChatText()
const dialog = ref<HTMLDialogElement>()
const picker = ref<InstanceType<typeof ChatModelPicker>>()

// 按可视区域居中，不再把菜单高度限制为输入框下方的剩余空间。软键盘弹起时避开键盘。
function position() {
  const viewport = window.visualViewport
  const height = viewport?.height ?? window.innerHeight
  const top = viewport?.offsetTop ?? 0
  dialog.value?.style.setProperty('--available', `${height}px`)
  dialog.value?.style.setProperty('--viewport-top', `${top}px`)
  dialog.value?.style.setProperty('--bottom', `${Math.max(0,window.innerHeight - top - height)}px`)
}
function outside(event: MouseEvent) {
  if (event.target !== dialog.value) return
  const rect = dialog.value.getBoundingClientRect()
  if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) emit('close')
}
onMounted(() => {
  position()
  dialog.value?.showModal()
  window.addEventListener('resize', position)
  window.visualViewport?.addEventListener('resize', position)
  window.visualViewport?.addEventListener('scroll', position)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', position)
  window.visualViewport?.removeEventListener('resize', position)
  window.visualViewport?.removeEventListener('scroll', position)
  dialog.value?.close()
})
</script>
<template>
  <dialog ref="dialog" class="work-picker-dialog" :aria-label="tr('选择模型与分组','Models and groups')" @cancel.prevent="picker?.back()" @click="outside">
    <ChatModelPicker ref="picker" v-bind="props" @refresh="emit('refresh')" @favorite="emit('favorite',$event)"
      @choose="emit('choose',$event)" @close="emit('close')" />
  </dialog>
</template>
