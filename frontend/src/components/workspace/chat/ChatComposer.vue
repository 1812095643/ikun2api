<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useResizeObserver } from '@vueuse/core'
import ChatIcon from './ChatIcon.vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { acceptFiles, loadAttachment } from '@/utils/chat/files'
import type { Attachment, Draft } from '@/utils/chat/thread'
import { useChatText } from '@/composables/workspace/chat/useChatText'

const draft = defineModel<Draft>({ required: true })
const props = defineProps<{ first: boolean; busy: boolean; disabled: boolean; vision: boolean; editing: boolean; model?: string; platform?: string; effort?: string; pickerOpen: boolean; locked: boolean }>()
const emit = defineEmits<{ send: []; stop: []; settings: []; picker: []; cancel: []; notice: [code:string]; preview: [file: Attachment] }>()
const { tr } = useChatText()
const modelButton = ref<HTMLButtonElement>()
const input = ref<HTMLTextAreaElement>(), picker = ref<HTMLInputElement>()
const processing = ref(false), dragging = ref(false)
const ready = computed(() => !processing.value && !props.disabled && !!(draft.value.text.trim() || draft.value.files.length || draft.value.quote))
function focus(select = false) {
  input.value?.focus({ preventScroll: true })
  if (select) input.value?.select()
}
function resize() {
  const el = input.value
  if (el) { el.style.height = '0px'; el.style.height = `${el.scrollHeight}px` }
}
watch([() => draft.value.text, () => props.first], () => nextTick(resize), { immediate: true })
let inputWidth = 0
useResizeObserver(input, ([entry]) => {
  const width = entry.contentRect.width
  if (width === inputWidth) return
  inputWidth = width
  resize()
})
async function add(files?: FileList | null) {
  dragging.value = false
  if (!files?.length || processing.value) return
  const target = draft.value, items = Array.from(files)
  if (items.length + target.files.length > 5) { emit('notice','COUNT'); return }
  processing.value = true
  try {
    for (const file of items) {
      const attachment = await loadAttachment(file)
      if (draft.value !== target) break
      target.files.push(attachment)
      if (attachment.kind === 'image' && !props.vision) emit('notice','IMAGES')
    }
  } catch (e) { emit('notice',e instanceof Error ? e.message : 'FILE') }
  finally { processing.value = false; focus() }
}
function leaveDropZone(event: DragEvent) {
  if (event.relatedTarget instanceof Node && (event.currentTarget as HTMLElement).contains(event.relatedTarget)) return
  dragging.value = false
}
function change(event: Event) {
  const el = event.target as HTMLInputElement
  void add(el.files); el.value = ''
}
function paste(event: ClipboardEvent) {
  if (event.clipboardData?.files.length) { event.preventDefault(); void add(event.clipboardData.files) }
}
function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229 || event.key !== 'Enter' || event.shiftKey || matchMedia('(pointer: coarse)').matches) return
  event.preventDefault()
  if (!props.busy && ready.value) emit('send')
}
defineExpose({ focus, modelButton })
</script>

<template>
  <div class="composer" :class="{ dragging }" @click.self="focus()" @dragover.prevent="dragging = true"
    @dragleave="leaveDropZone" @drop.prevent="add($event.dataTransfer?.files)">
    <div v-if="editing || draft.quote" class="chat-quote">
      <ChatIcon :name="editing ? 'EditPencil' : 'Quote'" :size="17" />
      <span>{{ editing ? tr('编辑问题 · 将保留原版本','Editing · original kept') : draft.quote }}</span>
      <button class="chat-icon" :aria-label="tr('取消','Cancel')" @click="editing ? emit('cancel') : draft.quote = ''"><ChatIcon name="X" /></button>
    </div>
    <div v-if="draft.files.length" class="chat-files">
      <div v-for="(file, i) in draft.files" :key="file.id" class="file-pill">
        <button :title="file.name" @click="emit('preview',file)">
          <img v-if="file.kind === 'image'" :src="file.value" alt="">
          <ChatIcon v-else name="FileDocument" :size="25" />
          <span>{{ file.name }}</span>
        </button>
        <button class="file-remove" :aria-label="tr('移除','Remove') + file.name" @click="draft.files.splice(i,1)"><ChatIcon name="XCircleFilled" :size="19" /></button>
      </div>
    </div>
    <textarea ref="input" v-model="draft.text" rows="1" :aria-label="tr('消息','Message')"
      :placeholder="tr('有什么可以帮你？','Ask anything')" @paste="paste" @keydown="keydown" />
    <div class="chat-tools" @click.self="focus()">
      <input ref="picker" type="file" multiple :accept="acceptFiles" hidden @change="change">
      <button class="chat-icon chat-add" :disabled="processing" :title="tr('添加图片、文本或 PDF','Attach an image, text file or PDF')"
        :aria-label="tr('添加附件','Add attachment')" @click="picker?.click()">
        <span v-if="processing" class="chat-spinner"/><ChatIcon v-else name="PlusComposer" :size="23" />
      </button>
      <button v-show="!locked" ref="modelButton" class="model-trigger" :disabled="busy || locked" aria-haspopup="dialog" :aria-expanded="pickerOpen"
        :title="tr('选择模型与分组','Choose model and group')" @click="emit('picker')">
        <PlatformBrandIcon v-if="platform" :platform="platform" :size="17" />
        <span>{{ model || tr('选择模型','Choose model') }}</span>
        <small v-if="effort">{{ effort }}</small>
        <ChatIcon name="ChevronDownMd" :size="16" />
      </button>
      <button class="chat-icon chat-options" :disabled="busy || locked" :aria-label="tr('对话设置','Chat settings')"
        :title="tr('对话设置','Chat settings')" @click="emit('settings')"><ChatIcon name="SettingsSlider" :size="21" /></button>
      <button v-if="busy" class="chat-send" :title="tr('停止生成','Stop')" :aria-label="tr('停止生成','Stop')" @click="emit('stop')"><ChatIcon name="Stop" :size="24" /></button>
      <button v-else class="chat-send" :disabled="!ready" :title="tr('发送','Send')" :aria-label="tr('发送','Send')" @click="emit('send')"><ChatIcon name="ArrowUp" :size="24" /></button>
    </div>
  </div>
</template>
