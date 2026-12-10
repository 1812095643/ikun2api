<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { ExportOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import { safeExternalURL, workspaceAPI, workspaceError, type ResetPost } from '@/api/workspace'
import ResetPostCard from './ResetPostCard.vue'

const props = defineProps<{ post: ResetPost | null }>()
const emit = defineEmits<{ close: [] }>()
const items = shallowRef<ResetPost[]>([])
const loading = shallowRef(false)
const error = shallowRef('')
const source = computed(() => safeExternalURL(props.post?.sourceUrl))

function collectPosts(value: unknown, found = new Map<number, ResetPost>()) {
  if (!value || typeof value !== 'object' || found.size >= 20) return found
  if ('id' in value && typeof value.id === 'number' && 'originalText' in value && typeof value.originalText === 'string') {
    if (!found.has(value.id)) found.set(value.id, value as ResetPost)
  }
  for (const child of Object.values(value)) collectPosts(child, found)
  return found
}

watch(() => props.post, async (post, _previous, onCleanup) => {
  if (!post) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  items.value = []
  error.value = ''
  loading.value = true
  try {
    const data = await workspaceAPI.resetContext(post.id, 'reply-context', request.signal)
    if (!request.signal.aborted) items.value = [...collectPosts(data).values()]
  } catch (e) {
    if (!request.signal.aborted) error.value = workspaceError(e)
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
})
</script>

<template>
  <AntDrawer :open="Boolean(post)" title="对话上下文" width="min(100%, 620px)"
    root-class-name="reset-context-drawer" @close="emit('close')">
    <div v-if="loading" class="reset-context-state" role="status" aria-label="正在读取对话">
      <AntSkeleton active avatar :paragraph="{ rows: 2 }" />
    </div>
    <AntAlert v-else-if="error" type="error" show-icon :message="error" class="reset-context-state" />
    <template v-else-if="items.length">
      <ResetPostCard v-for="item in items" :key="item.id" :post="item" />
    </template>
    <AntEmpty v-else :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="暂无对话上下文" />
    <template v-if="source" #footer>
      <AntButton :href="source" target="_blank" rel="noopener noreferrer">
        <template #icon><ExportOutlined /></template>查看原帖
      </AntButton>
    </template>
  </AntDrawer>
</template>
