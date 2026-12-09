<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { DeleteOutlined, EyeOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntImage from 'ant-design-vue/es/image'
import AntSpin from 'ant-design-vue/es/spin'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { ticketAPI, type TicketImage } from '@/api/workspace'

const props = defineProps<{ ticketId: number; image: TicketImage; admin: boolean }>()
const emit = defineEmits<{ remove: [image: TicketImage] }>()
const url = ref('')
const failed = ref(false)
const preview = ref(false)
let request: AbortController | null = null
const previewOptions = computed(() => ({
  visible: preview.value,
  focusTriggerAfterClose: true,
  onVisibleChange: (visible: boolean) => { preview.value = visible },
}))

async function loadImage() {
  request?.abort()
  failed.value = false
  if (props.image.deleted) return
  const current = new AbortController()
  request = current
  try {
    const blob = await ticketAPI(props.admin).image(props.ticketId, props.image.id, current.signal)
    if (!current.signal.aborted) url.value = URL.createObjectURL(blob)
  } catch {
    if (!current.signal.aborted) failed.value = true
  }
}

function onImageError() {
  preview.value = false
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
  failed.value = true
}

watch(
  [() => props.image.id, () => props.image.deleted, () => props.ticketId, () => props.admin],
  () => {
    request?.abort()
    preview.value = false
    if (url.value) URL.revokeObjectURL(url.value)
    url.value = ''
    void loadImage()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  request?.abort()
  if (url.value) URL.revokeObjectURL(url.value)
})
</script>

<template>
  <div class="ikun-ticket-attachment">
    <span v-if="image.deleted" class="ikun-ticket-attachment-removed">图片已由管理员删除</span>
    <AntButton v-else-if="failed" size="small" @click="loadImage">
      <template #icon><ReloadOutlined /></template>重新读取图片
    </AntButton>
    <template v-else>
      <figure v-if="url" class="ikun-ticket-attachment-preview">
        <AntImage :src="url" :alt="image.name" :preview="previewOptions" @error="onImageError" />
        <button class="ikun-ticket-attachment-open" type="button" :aria-label="'查看图片：' + image.name"
          aria-haspopup="dialog" @click="preview = true">
          <EyeOutlined aria-hidden="true" />
        </button>
        <AntTooltip v-if="admin" title="删除已阅图片">
          <AntButton class="ikun-ticket-attachment-delete" size="small" type="text" aria-label="删除已阅图片"
            @click="emit('remove', image)">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>
          </AntButton>
        </AntTooltip>
      </figure>
      <div v-else class="ikun-ticket-attachment-loading" role="status" aria-label="正在读取图片"><AntSpin size="small" /></div>
    </template>
  </div>
</template>

<style scoped>
.ikun-ticket-attachment { min-width: 0; }
.ikun-ticket-attachment-preview, .ikun-ticket-attachment-loading { position: relative; display: grid; width: 146px; max-width: 100%; aspect-ratio: 3 / 2; margin: 0; overflow: hidden; place-items: center; border: 1px solid var(--ikun-line); border-radius: 7px; background: var(--ikun-canvas); }
.ikun-ticket-attachment-preview :deep(.ant-image) { position: absolute; inset: 0; }
.ikun-ticket-attachment-preview :deep(.ant-image-img) { display: block; width: 100%; height: 100%; object-fit: cover; }
.ikun-ticket-attachment-open { position: absolute; inset: 0; display: grid; place-items: center; padding: 0; color: #fff; font-size: 19px; opacity: 0; }
.ikun-ticket-attachment-open:is(:hover, :focus-visible) { background: rgb(0 0 0 / 28%); opacity: 1; }
.ikun-ticket-attachment-open:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: -2px; }
.ikun-ticket-attachment-delete.ant-btn { position: absolute; inset-block-start: 5px; inset-inline-end: 5px; width: 28px; height: 28px; border-radius: 6px; background: rgb(17 24 39 / 76%); color: #fff; }
.ikun-ticket-attachment-delete.ant-btn:is(:hover, :focus-visible) { background: #b4232a; color: #fff; }
.ikun-ticket-attachment-removed { color: var(--ikun-muted); font-size: 12px; }
</style>
