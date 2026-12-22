<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import AntAvatar from 'ant-design-vue/es/avatar'
import meijiaoyangAvatar from '@/assets/console/ai-assistant/meijiaoyang.png'
import zhengxiatouAvatar from '@/assets/console/ai-assistant/zhengxiatou.png'
import { ticketAPI, type TicketMessage } from '@/api/workspace'
import { CustomerServiceOutlined } from '@ant-design/icons-vue'

const props = defineProps<{ ticketId: number; message: TicketMessage; admin: boolean }>()
const localAvatar = ref('')
const agentAvatar = computed(() => props.message.author_agent_id === 'zhengxiatou' ? zhengxiatouAvatar : meijiaoyangAvatar)
const source = computed(() => localAvatar.value ||
  (props.message.author_role === 'ai_agent' ? agentAvatar.value : undefined))
const label = computed(() => props.message.author_role === 'ai_agent' ? (props.message.author_display_name || props.message.author_name || '助')
  : props.message.author_role === 'admin' ? (props.message.author_display_name || '支持团队')
    : (props.message.author_name || '用户'))

let objectUrl = ''
watch([() => props.ticketId, () => props.message.id, () => props.message.has_avatar_image], async ([ticketId, messageId, hasImage], _, onCleanup) => {
  if (objectUrl) URL.revokeObjectURL(objectUrl)
  objectUrl = ''
  localAvatar.value = ''
  if (!hasImage) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const blob = await ticketAPI(props.admin).avatar(ticketId, messageId, controller.signal)
    if (!controller.signal.aborted && blob.type === 'image/png') {
      objectUrl = URL.createObjectURL(blob)
      localAvatar.value = objectUrl
    }
  } catch {
    if (!controller.signal.aborted) localAvatar.value = ''
  }
}, { immediate: true })

onBeforeUnmount(() => {
  if (objectUrl) URL.revokeObjectURL(objectUrl)
})
</script>

<template>
  <AntAvatar :size="30" class="ikun-ticket-avatar" aria-hidden="true" :src="source">
    <CustomerServiceOutlined v-if="message.author_role === 'admin'" />
    <template v-else>{{ label.slice(0, 1) }}</template>
  </AntAvatar>
</template>
