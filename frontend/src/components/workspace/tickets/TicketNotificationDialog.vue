<script setup lang="ts">
import { onMounted } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import TicketComposer from './TicketComposer.vue'
import { useTicketNotification } from '@/composables/workspace/useTicketNotification'
import type { TicketDraft } from '@/api/workspace'

const emit = defineEmits<{ close: []; sent: [id: number] }>()
const props = defineProps<{ initialUserId?: number }>()
const { recipient, options, searching, busy, subject, uncertain, search, select, submit } = useTicketNotification()

function changeRecipient(value: unknown) {
  if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') select(value)
  else select(null)
}

onMounted(async () => {
  if (!props.initialUserId) return
  await search(String(props.initialUserId))
  select(props.initialUserId)
})

async function send(message: TicketDraft) {
  const id = await submit(message)
  if (!id) return false
  emit('sent', id)
  return true
}
</script>

<template>
  <AntModal :open="true" title="通知用户" :width="620" :footer="null"
    :closable="!busy && !uncertain" :keyboard="!busy && !uncertain" :mask-closable="!busy && !uncertain"
    class="ikun-ticket-notification-modal" @cancel="emit('close')">
    <div class="ikun-ticket-notification">
      <label class="ikun-ticket-notification-field">
        <span>收件用户</span>
        <AntSelect :value="recipient?.id" :options="options" show-search allow-clear
          :filter-option="false" :loading="searching" :disabled="busy || uncertain"
          placeholder="输入用户 ID、邮箱或用户名查找" :maxlength="200" @search="search"
          @change="changeRecipient" />
      </label>
      <label class="ikun-ticket-notification-field">
        <span>通知标题</span>
        <AntInput v-model:value="subject" :maxlength="300" :disabled="busy || uncertain"
          placeholder="例如：请检查 API 请求地址" />
      </label>
      <TicketComposer :submit="send" :busy="busy" :disabled="!recipient || !subject.trim()"
        :locked="uncertain" message-id="ticket-notification-message"
        placeholder="写下需要用户检查的问题和处理方法…" :submit-label="uncertain ? '重试发送' : '发送通知'" />
      <div class="ikun-ticket-notification-footer">
        <AntButton :disabled="busy || uncertain" @click="emit('close')">取消</AntButton>
      </div>
    </div>
  </AntModal>
</template>

<style scoped>
.ikun-ticket-notification { display: grid; gap: 16px; }
.ikun-ticket-notification-field { display: grid; gap: 7px; }
.ikun-ticket-notification-field > span { color: var(--ikun-text); font-size: 12px; }
.ikun-ticket-notification-footer { display: flex; justify-content: flex-end; padding-block-start: 4px; }
.ikun-ticket-notification :deep(.ikun-ticket-compose-hint) { display: none; }
</style>
