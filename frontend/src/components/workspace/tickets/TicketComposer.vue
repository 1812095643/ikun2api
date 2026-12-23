<script setup lang="ts">
import { onBeforeUnmount, ref, useId } from 'vue'
import { PaperClipOutlined, SendOutlined, CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntUpload from 'ant-design-vue/es/upload'
import type { TicketDraft } from '@/api/workspace'
import { useAppStore } from '@/stores/app'

const props = defineProps<{
  busy?: boolean
  compact?: boolean
  disabled?: boolean
  locked?: boolean
  placeholder?: string
  messageId?: string
  submitLabel?: string
  submit: (draft: TicketDraft) => Promise<boolean>
}>()
const editorId = useId()
const app = useAppStore()
const content = ref('')
const images = ref<{ name: string; data: string; preview: string }[]>([])
const processing = ref(false)
let disposed = false

function remove(index: number) {
  URL.revokeObjectURL(images.value[index].preview)
  images.value.splice(index, 1)
}

async function addFiles(files: File[]) {
  if (props.busy || props.locked || processing.value) return
  let warning = ''
  processing.value = true
  try {
    for (const file of files) {
      if (images.value.length >= 4) {
        warning = '每次最多添加 4 张图片。'
        break
      }
      if (!['image/jpeg', 'image/png', 'image/webp', 'image/gif'].includes(file.type)) {
        warning = '请选择 JPG、PNG、WebP 或 GIF 图片。'
        continue
      }
      let bitmap: ImageBitmap
      try {
        bitmap = await createImageBitmap(file)
      } catch {
        warning = '图片无法读取，请重新选择。'
        continue
      }
      try {
        if (disposed) return
        if (bitmap.width * bitmap.height > 20000000) {
          warning = '图片分辨率太大，请缩小后再上传。'
          continue
        }
        const scale = Math.min(1, 1920 / Math.max(bitmap.width, bitmap.height))
        const canvas = document.createElement('canvas')
        canvas.width = Math.max(1, Math.round(bitmap.width * scale))
        canvas.height = Math.max(1, Math.round(bitmap.height * scale))
        const context = canvas.getContext('2d')
        if (!context) throw new Error('图片暂时无法处理，请重新选择。')
        context.fillStyle = '#fff'
        context.fillRect(0, 0, canvas.width, canvas.height)
        context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
        let data = ''
        for (const quality of [0.82, 0.7, 0.58, 0.46]) {
          data = canvas.toDataURL('image/jpeg', quality).split(',')[1]
          if (data.length * 0.75 <= 512 * 1024) break
        }
        if (data.length * 0.75 > 512 * 1024) {
          warning = '图片压缩后仍超过 512 KB，请缩小后重试。'
          continue
        }
        images.value.push({ name: file.name, data, preview: URL.createObjectURL(file) })
      } catch {
        warning = '图片无法处理，请重新选择。'
      } finally {
        bitmap.close()
      }
    }
  } finally {
    processing.value = false
    if (warning && !disposed) app.showError(warning)
  }
}

function beforeUpload(file: File, files: File[]) {
  // Ant 对同一批文件逐个调用，只处理一次才能统一控制图片数量。
  if (file === files[0]) void addFiles(files)
  return AntUpload.LIST_IGNORE
}

function onPaste(event: ClipboardEvent) {
  const files = Array.from(event.clipboardData?.files || [])
  if (files.length) {
    event.preventDefault()
    void addFiles(files)
  }
}

async function send() {
  if (props.disabled || props.busy || processing.value || (!content.value.trim() && !images.value.length)) return
  if (await props.submit({ content: content.value, images: images.value.map(({ name, data }) => ({ name, data })) })) {
    content.value = ''
    while (images.value.length) remove(0)
  }
}

onBeforeUnmount(() => {
  disposed = true
  images.value.forEach(image => URL.revokeObjectURL(image.preview))
})
</script>

<template>
  <form class="ikun-ticket-composer" :class="{ 'is-compact': compact }" @submit.prevent="send">
    <label class="sr-only" :for="messageId || editorId">工单内容</label>
    <AntInput.TextArea
      :id="messageId || editorId"
      v-model:value="content"
      :rows="compact ? 3 : 5"
      :maxlength="50000"
      :disabled="busy || locked"
      :placeholder="placeholder || '描述遇到的问题，可直接粘贴截图…'"
      :auto-size="{ minRows: compact ? 2 : 4, maxRows: 10 }"
      :show-count="content.length >= 45000"
      @paste="onPaste"
      @keydown.ctrl.enter.prevent="send"
    />
    <div v-if="images.length" class="ikun-ticket-composer-images">
      <figure v-for="(image, index) in images" :key="image.preview">
        <img :src="image.preview" :alt="image.name" />
        <AntButton type="text" size="small" danger :disabled="busy || locked" :aria-label="'移除' + image.name" @click="remove(index)">
          <template #icon><CloseOutlined /></template>
        </AntButton>
        <figcaption :title="image.name">{{ image.name }}</figcaption>
      </figure>
    </div>
    <footer class="ikun-ticket-composer-footer">
      <AntUpload accept="image/png,image/jpeg,image/webp,image/gif" :multiple="true" :show-upload-list="false"
        :before-upload="beforeUpload" :disabled="busy || locked || processing">
        <AntButton :disabled="busy || locked || processing">
          <template #icon><PaperClipOutlined /></template>{{ processing ? '正在处理图片' : '添加图片' }}
        </AntButton>
      </AntUpload>
      <span class="ikun-ticket-compose-hint" :class="{ 'has-images': images.length }">{{ images.length ? '截图可能由 AI 坐席读取，请遮挡密钥和个人信息' : '支持粘贴截图 · Ctrl + Enter 发送' }}</span>
      <AntButton type="primary" html-type="submit" :disabled="disabled || busy || processing || (!content.trim() && !images.length)" :loading="busy">
        <template #icon><SendOutlined /></template>{{ busy ? '正在发送' : submitLabel || '发送回复' }}
      </AntButton>
    </footer>
  </form>
</template>

<style scoped>
.ikun-ticket-composer { display: grid; gap: 10px; min-width: 0; }
.ikun-ticket-composer :deep(.ant-input-textarea textarea) { resize: vertical; line-height: 1.65; }
.ikun-ticket-composer-footer { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ikun-ticket-composer :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.ikun-ticket-composer :deep(.ant-btn :is(.ant-btn-icon, .anticon)) { display: inline-flex; align-items: center; margin-inline: 0; line-height: 1; }
.ikun-ticket-composer :deep(.ant-btn .anticon > svg) { display: block; }
.ikun-ticket-composer :deep(.ant-btn > :is(.ant-btn-icon, .anticon) + span) { margin-inline-start: 0; }
.ikun-ticket-compose-hint { margin-inline-end: auto; color: var(--ikun-muted); font-size: 11px; }
.ikun-ticket-composer-images { display: flex; flex-wrap: wrap; gap: 10px; }
.ikun-ticket-composer-images figure { position: relative; display: grid; width: min(132px, 28vw); gap: 4px; margin: 0; }
.ikun-ticket-composer-images img { width: 100%; height: 82px; border: 1px solid var(--ikun-line); border-radius: 6px; background: var(--ikun-panel); object-fit: cover; }
.ikun-ticket-composer-images figure > .ant-btn { position: absolute; inset-block-start: -7px; inset-inline-end: -7px; z-index: 1; width: 26px; height: 26px; border-radius: 50%; background: var(--ikun-panel); }
.ikun-ticket-composer-images figcaption { overflow: hidden; color: var(--ikun-muted); font-size: 10px; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 600px) {
  .ikun-ticket-compose-hint:not(.has-images) { display: none; }
  .ikun-ticket-compose-hint.has-images { order: -1; flex-basis: 100%; }
  .ikun-ticket-composer-footer { gap: 6px; }
  .ikun-ticket-composer-footer :deep(.ant-btn) { padding-inline: 9px; }
}
</style>
