<script setup lang="ts">
import { computed } from 'vue'
import ChatIcon from './ChatIcon.vue'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu from 'ant-design-vue/es/menu'
import { useClipboard } from '@/composables/useClipboard'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import type { Message } from '@/utils/chat/thread'
const props = defineProps<{ message: Message; siblings: Message[]; disabled: boolean }>()
const emit = defineEmits<{ action: [action: string, message: Message]; version: [id: string] }>()
const { tr, rateLabel } = useChatText(), { copied, copyToClipboard } = useClipboard()
const index = computed(() => props.siblings.findIndex(row => row.id === props.message.id))
const user = computed(() => props.message.role === 'user')
const items = computed(() => [
  ...(!user.value ? [{ icon:'Cube', key:'model', label:tr('换模型回答','Retry with another model') }] : []),
  {icon:'Quote',key:'quote',label:tr('引用追问','Quote')}, {icon:'ClipboardCopy',key:'copy-plain',label:tr('复制纯文本','Copy plain text')}, {icon:'Branch',key:'fork',label:tr('从此处新建对话','Branch into new chat')},
  ...(props.siblings.length > 1 ? [{ icon:'Trash',key:'remove', label:tr('删除此分支','Delete branch'), danger:true }] : [])
])
const usageLink = computed(() => {
  const when = new Date(props.message.receipt?.created_at ?? props.message.createdAt)
  const day = new Date(when.getTime() - when.getTimezoneOffset() * 60000).toISOString().slice(0,10)
  return {path:'/usage',query:{request_id:props.message.requestId,api_key_id:-1,start:day,end:day}}
})
</script>
<template>
  <div class="chat-actions">
    <template v-if="siblings.length > 1">
      <button :disabled="disabled || index===0" :aria-label="tr('上一版','Previous version')" @click="emit('version',siblings[index-1].id)"><ChatIcon name="ChevronLeft" :size="16"/></button>
      <span>{{ index+1 }}/{{ siblings.length }}</span>
      <button :disabled="disabled || index===siblings.length-1" :aria-label="tr('下一版','Next version')" @click="emit('version',siblings[index+1].id)"><ChatIcon name="ChevronRight" :size="16"/></button>
    </template>
    <button v-if="message.text" :title="tr('复制 Markdown','Copy Markdown')" @click="copyToClipboard(message.text)"><ChatIcon name="CheckMd" :size="16" v-if="copied"/><ChatIcon name="Copy" :size="16" v-else/></button>
    <button v-if="user" :title="tr('编辑问题','Edit')" :disabled="disabled" @click="emit('action','edit',message)"><ChatIcon name="EditPencil" :size="16"/></button>
    <button v-else :title="tr('重新回答','Regenerate')" :disabled="disabled" @click="emit('action','retry',message)"><ChatIcon name="Regenerate" :size="16"/></button>
    <AntDropdown overlay-class-name="work-menu" :trigger="['click']" :disabled="disabled">
      <button :title="tr('更多','More')"><ChatIcon name="DotsHorizontalMoreMenu" :size="16" /></button>
      <template #overlay><AntMenu :selectable="false" @click="({ key }) => emit('action',String(key),message)">
        <AntMenu.Item v-for="item in items" :key="item.key" :danger="item.key==='remove'"><ChatIcon :name="item.icon"/>{{ item.label }}</AntMenu.Item>
      </AntMenu></template>
    </AntDropdown>
    <button v-if="!user && message.status !== 'complete' && message.text" class="chat-link" :disabled="disabled" @click="emit('action','continue',message)"><ChatIcon name="ChevronDownMd" :size="16"/>{{ tr('继续生成','Continue') }}</button>
    <details v-if="message.requestId" class="chat-receipt" @toggle="($event.target as HTMLDetailsElement).open && emit('action','receipt',message)">
      <summary><ChatIcon name="Usage" :size="16"/>{{ message.receipt?.actual_cost != null ? '$' + Number(message.receipt.actual_cost.toFixed(8)) : tr('结算中','Pending') }}</summary>
      <div>
        <span>{{ message.selection.group }}<template v-if="message.selection.rate != null"> {{ rateLabel(message.selection.rate) }}</template> · {{ message.selection.funding==='balance' ? tr('余额','Balance') : tr('通用订阅','Subscription') }}</span>
        <template v-if="message.receipt?.status==='settled'">
          <span>{{ tr('输入 / 输出','In / Out') }} {{ message.receipt.input_tokens }} / {{ message.receipt.output_tokens }} Token</span>
          <span>{{ tr('缓存读取 / 写入','Cache read / write') }} {{ message.receipt.cache_read_tokens }} / {{ message.receipt.cache_creation_tokens }}</span>
          <span>{{ tr('首字 / 总耗时','First / Total') }} {{ message.receipt.first_token_ms ?? '—' }} / {{ message.receipt.duration_ms ?? '—' }} ms</span>
        </template>
        <RouterLink class="chat-link" :to="usageLink" target="_blank" rel="noopener noreferrer">{{ tr('查看使用记录','View usage') }} <ChatIcon name="ArrowUpRight" :size="15"/></RouterLink>
      </div>
    </details>
  </div>
</template>
