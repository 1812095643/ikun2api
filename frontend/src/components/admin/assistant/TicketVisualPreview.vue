<script setup lang="ts">
import { ref, watch } from 'vue'
import { Image, Spin } from 'ant-design-vue'
import type { Approval } from '@/api/admin/assistant'
import { ticketAPI } from '@/api/workspace'

const props = defineProps<{ approval: Approval }>()
const emit = defineEmits<{ ready: [id: string, loaded: boolean] }>()
const url = ref('')
const unavailable = ref(false)

function fail() {
  unavailable.value = true
  emit('ready', props.approval.id, false)
}

// 预览只使用当前管理员有权访问的两条工单路由，不接受模型返回的地址。
watch(() => props.approval.id, async (id, _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => {
    controller.abort()
    if (url.value) URL.revokeObjectURL(url.value)
    url.value = ''
    emit('ready', id, false)
  })
  unavailable.value = false
  const { tool, preview } = props.approval
  const ticket = Number(preview['工单编号'])
  const message = Number(preview['消息编号'])
  const image = String(preview['图片编号'])
  if (!Number.isSafeInteger(ticket) || ticket <= 0) return fail()
  const api = ticketAPI(true)
  try {
    let blob: Blob
    if (tool === 'admin_workspace_ticket_image' && /^[0-9a-f]{32}$/.test(image)) {
      blob = await api.image(ticket, image, controller.signal)
      if (blob.type !== 'image/jpeg') throw new Error()
    } else if (tool === 'admin_workspace_ticket_avatar' && Number.isSafeInteger(message) && message > 0) {
      blob = await api.avatar(ticket, message, controller.signal)
      if (blob.type !== 'image/png') throw new Error()
    } else return fail()
    if (!controller.signal.aborted) url.value = URL.createObjectURL(blob)
  } catch {
    if (!controller.signal.aborted) fail()
  }
}, { immediate: true })
</script>

<template>
  <div class="ticket-visual" @load.capture="emit('ready', approval.id, true)">
    <span v-if="unavailable">图片已删除或暂时无法预览，请返回工单核对。</span>
    <Image v-else-if="url" :src="url" :alt="approval.title" @error="fail" />
    <Spin v-else size="small" />
  </div>
</template>

<style scoped>
.ticket-visual { display: flex; align-items: center; min-height: 44px; margin: 12px 0; font-size: 13px; }
.ticket-visual :deep(.ant-image) { max-width: 100%; overflow: hidden; border-radius: 6px; }
.ticket-visual :deep(img) { display: block; width: auto; max-width: 100%; max-height: 200px; object-fit: contain; }
</style>
