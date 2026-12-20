<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import type { UserRequestAuditConversation, UserRequestAuditMessage } from '@/api/admin/userRequestAudit'

const props = defineProps<{
  conversation: UserRequestAuditConversation | null
  loading: boolean
  error: string
  loadingMore?: boolean
  windowSize?: number
}>()

const emit = defineEmits<{ retry: []; 'load-more': []; 'load-previous': [] }>()

const { t } = useI18n()
// Bound both block count and text layout work, even when one captured request
// contains thousands of messages or a multi-megabyte tool/assistant response.
const messagesPerPage = 20
const charactersPerPage = 16384
const messagePage = ref(0)
const messagePane = ref<HTMLElement>()
const contentOffsets = ref<Record<number, number>>({})
const openBodies = ref(new Set<number>())
const messagePageCount = computed(() => Math.ceil((props.conversation?.messages.length || 0) / messagesPerPage))
const visibleMessages = computed(() => props.conversation?.messages.slice(messagePage.value * messagesPerPage, (messagePage.value + 1) * messagesPerPage) || [])
function resetBodies(): void {
  contentOffsets.value = {}
  openBodies.value = new Set()
  if (messagePane.value) messagePane.value.scrollTop = 0
}
watch(() => props.conversation, () => { messagePage.value = 0; resetBodies() })
function changeMessagePage(delta: number): void {
  messagePage.value += delta
  resetBodies()
}
function toggleBody(index: number, event: Event): void {
  if ((event.target as HTMLDetailsElement).open) openBodies.value.add(index)
  else openBodies.value.delete(index)
}
function content(message: UserRequestAuditMessage): string {
  return (isThink(message) ? message.reasoning || message.content : message.content) || t('admin.userRequestAudit.noPlaintextCaptured')
}
function contentPages(message: UserRequestAuditMessage): number {
  return Math.ceil(content(message).length / charactersPerPage)
}
function visibleContent(message: UserRequestAuditMessage, index: number): string {
  const text = content(message)
  const page = contentOffsets.value[index] || 0
  // Do not split a UTF-16 surrogate pair across text pages.
  const boundary = (offset: number) => offset > 0 && /[\uDC00-\uDFFF]/.test(text.charAt(offset)) ? offset - 1 : offset
  return text.slice(boundary(page * charactersPerPage), boundary((page + 1) * charactersPerPage))
}
const hasThink = computed(() => Boolean(props.conversation?.messages.some(message => isThink(message))))
const hasIncomplete = computed(() => Boolean(props.conversation?.messages.some(message => message.incomplete)))

// The reader pages by captured requests: window metadata is authoritative even
// when a window's requests were fully replayed and contributed no new text.
const hasMore = computed(() => Boolean(props.conversation && props.conversation.request_end < props.conversation.request_count))
// The final window returns fewer records, so the button states what it will
// actually add instead of the configured page size.
const nextRequests = computed(() => {
  if (!props.conversation) return props.windowSize ?? 0
  return Math.min(props.windowSize ?? 0, props.conversation.request_count - props.conversation.request_end)
})

function loadMore(): void {
  emit('load-more')
}

function retry(): void {
  emit('retry')
}

function isThink(message: UserRequestAuditMessage): boolean {
  return message.kind === 'think' || Boolean(message.reasoning)
}

function isTool(message: UserRequestAuditMessage): boolean {
  return message.kind === 'tool_call' || message.kind === 'tool_result' || message.role === 'tool'
}

function isAssistant(message: UserRequestAuditMessage): boolean {
  return message.role.toLowerCase() === 'assistant' && !isTool(message)
}

function isCollapsed(message: UserRequestAuditMessage): boolean {
  const role = message.role.toLowerCase()
  return role === 'system' || role === 'developer' || role === 'tools-schema' || message.kind === 'metadata'
}

function blockLabel(message: UserRequestAuditMessage): string {
  if (isThink(message)) return t('admin.userRequestAudit.think')
  if (message.kind === 'tool_call') return t('admin.userRequestAudit.toolCall')
  if (message.kind === 'tool_result') return t('admin.userRequestAudit.toolResult')
  const role = message.role.toLowerCase()
  if (role === 'user') return t('admin.userRequestAudit.user')
  if (role === 'system') return t('admin.userRequestAudit.system')
  if (role === 'assistant') return t('admin.userRequestAudit.assistant')
  return message.role || t('admin.userRequestAudit.message')
}

function blockClass(message: UserRequestAuditMessage): string {
  if (isThink(message)) return 'border-violet-200 bg-violet-50/70 dark:border-violet-500/30 dark:bg-violet-500/10'
  if (isTool(message)) return 'border-sky-200 bg-sky-50/70 dark:border-sky-500/30 dark:bg-sky-500/10'
  if (message.role.toLowerCase() === 'user') return 'border-blue-200 bg-blue-50/70 dark:border-blue-500/30 dark:bg-blue-500/10'
  if (message.role.toLowerCase() === 'system') return 'border-gray-300 bg-gray-50 dark:border-dark-600 dark:bg-dark-800'
  return 'border-emerald-200 bg-emerald-50/70 dark:border-emerald-500/30 dark:bg-emerald-500/10'
}

function renderAssistant(content: string): string {
  const html = marked.parse(content, { breaks: true, gfm: true }) as string
  return DOMPurify.sanitize(html, {
    FORBID_TAGS: ['audio', 'embed', 'iframe', 'img', 'object', 'source', 'svg', 'track', 'video'],
    FORBID_ATTR: ['style']
  })
}
</script>

<template>
  <section class="space-y-3" :aria-label="t('admin.userRequestAudit.conversationReader')">
    <div v-if="loading" class="audit-loading"><AntSpin :tip="t('common.loading')" /></div>
    <AntAlert v-else-if="error" type="error" show-icon :message="error">
      <template #action><AntButton size="small" @click="retry">{{ t('admin.userRequestAudit.retryConversation') }}</AntButton></template>
    </AntAlert>
    <AntEmpty v-else-if="!conversation" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.userRequestAudit.noConversation')" />
    <div v-else class="space-y-3">
      <AntAlert v-if="!conversation.messages.length" type="warning" show-icon :message="t('admin.userRequestAudit.noPlaintextCaptured')" />
      <p v-else-if="!hasThink" class="audit-form-note">{{ t('admin.userRequestAudit.noThinkCaptured') }}</p>
      <AntAlert v-if="hasIncomplete" type="warning" show-icon :message="t('admin.userRequestAudit.incompleteWarning')" />

      <p class="text-xs text-gray-500 dark:text-dark-400" role="status">
        {{ t('admin.userRequestAudit.windowProgress', { total: conversation.request_count, start: conversation.request_start, end: conversation.request_end }) }}
      </p>
      <div v-if="messagePageCount > 1" class="audit-actions justify-between">
        <AntButton size="small" :disabled="messagePage === 0" @click="changeMessagePage(-1)">{{ t('admin.userRequestAudit.previousMessages') }}</AntButton>
        <span class="text-xs">{{ t('admin.userRequestAudit.messageProgress', { page: messagePage + 1, total: messagePageCount }) }}</span>
        <AntButton size="small" :disabled="messagePage + 1 >= messagePageCount" @click="changeMessagePage(1)">{{ t('admin.userRequestAudit.nextMessages') }}</AntButton>
      </div>
      <div ref="messagePane" class="max-h-[min(70vh,900px)] space-y-3 overflow-y-auto pr-1" tabindex="0">
        <article
          v-for="(message, index) in visibleMessages"
          :key="`${conversation.request_start}-${messagePage}-${index}`"
          class="min-w-0 rounded-lg border p-3"
          :class="blockClass(message)"
        >
          <header class="mb-2 flex flex-wrap items-center gap-2 text-xs">
            <span class="font-semibold uppercase tracking-wide">{{ blockLabel(message) }}</span>
            <span v-if="message.request_id" class="text-gray-500 dark:text-dark-400">#{{ message.request_id }}</span>
            <span v-if="message.tool_name" class="rounded bg-gray-200 px-2 py-0.5 font-mono dark:bg-dark-700">{{ message.tool_name }}</span>
            <span v-if="message.call_id" class="break-all font-mono text-gray-500 dark:text-dark-400">{{ message.call_id }}</span>
            <AntTag v-if="message.incomplete" color="warning">{{ t('admin.userRequestAudit.incomplete') }}</AntTag>
          </header>

          <details v-if="isThink(message)" class="group" @toggle="toggleBody(index, $event)">
            <summary class="cursor-pointer select-none text-sm font-medium">
              {{ t('admin.userRequestAudit.think') }}
              <span class="ml-1 text-xs font-normal text-gray-500 group-open:hidden">{{ t('admin.userRequestAudit.expand') }}</span>
            </summary>
            <pre v-if="openBodies.has(index)" class="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words font-mono text-xs leading-5">{{ visibleContent(message, index) }}</pre>
          </details>
          <details v-else-if="isCollapsed(message)" class="group" @toggle="toggleBody(index, $event)">
            <summary class="cursor-pointer select-none text-sm font-medium">
              {{ blockLabel(message) }}
              <span class="ml-1 text-xs font-normal text-gray-500 group-open:hidden">{{ t('admin.userRequestAudit.expand') }}</span>
            </summary>
            <pre v-if="openBodies.has(index)" class="mt-3 max-h-96 overflow-auto whitespace-pre-wrap break-words font-mono text-xs leading-5">{{ visibleContent(message, index) }}</pre>
          </details>
          <template v-else-if="isTool(message)">
            <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-950/5 p-3 font-mono text-xs leading-5 dark:bg-black/20">{{ visibleContent(message, index) }}</pre>
          </template>
          <div v-else-if="isAssistant(message) && message.content && contentPages(message) === 1" class="conversation-markdown prose prose-sm max-w-none break-words dark:prose-invert" v-html="renderAssistant(message.content)"></div>
          <pre v-else class="whitespace-pre-wrap break-words font-mono text-xs leading-5">{{ visibleContent(message, index) }}</pre>
          <div v-if="contentPages(message) > 1 && (!(isThink(message) || isCollapsed(message)) || openBodies.has(index))" class="audit-actions mt-3 justify-between">
            <AntButton size="small" :disabled="!contentOffsets[index]" @click="contentOffsets[index] = (contentOffsets[index] || 0) - 1">{{ t('admin.userRequestAudit.previousText') }}</AntButton>
            <span class="text-xs">{{ t('admin.userRequestAudit.textProgress', { page: (contentOffsets[index] || 0) + 1, total: contentPages(message) }) }}</span>
            <AntButton size="small" :disabled="(contentOffsets[index] || 0) + 1 >= contentPages(message)" @click="contentOffsets[index] = (contentOffsets[index] || 0) + 1">{{ t('admin.userRequestAudit.nextText') }}</AntButton>
          </div>
        </article>
      </div>
      <div class="audit-actions justify-between">
        <AntButton v-if="conversation.request_start > 1" size="small" :disabled="loadingMore" @click="emit('load-previous')">{{ t('admin.userRequestAudit.previousRequests') }}</AntButton>
        <AntButton v-if="hasMore" size="small" :disabled="loadingMore" @click="loadMore">
          {{ loadingMore ? t('common.loading') : t('admin.userRequestAudit.loadNextRequests', { count: nextRequests }) }}
        </AntButton>
      </div>
    </div>
  </section>
</template>

<style scoped>
.conversation-markdown :deep(pre) {
  overflow-x: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  border-radius: 0.375rem;
  padding: 0.75rem;
  background: rgb(0 0 0 / 0.05);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace;
  font-size: var(--ikun-text-xs);
  line-height: 1.25rem;
}

.conversation-markdown :deep(code) {
  overflow-wrap: anywhere;
}
</style>
