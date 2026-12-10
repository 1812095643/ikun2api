<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef } from 'vue'
import { ExportOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import DOMPurify from 'dompurify'
import { workspaceAPI, type FeedState } from '@/api/workspace'
import FeedStatus from '@/components/workspace/FeedStatus.vue'
import { buildOfficialStack, getOfficialWindow, type OfficialStatusData } from '@/utils/originalServiceStatus'

const data = shallowRef<OfficialStatusData | null>(null)
const feedState = shallowRef<FeedState | null>(null)
const refreshing = shallowRef(false)
const error = shallowRef(false)
const markup = computed(() => data.value ? DOMPurify.sanitize(buildOfficialStack(data.value), { USE_PROFILES: { html: true, svg: true } }) : '')
let request: AbortController | null = null
let timer: ReturnType<typeof setInterval> | undefined

async function refresh() {
  if (refreshing.value) return
  const current = new AbortController()
  request = current
  refreshing.value = true
  try {
    const window = getOfficialWindow()
    const [status, history] = await Promise.allSettled([
      workspaceAPI.serviceStatus(current.signal),
      workspaceAPI.serviceHistory(window.start, window.end, current.signal)
    ])
    if (current.signal.aborted) return
    if (status.status !== 'fulfilled' || !status.value.summary) {
      error.value = true
      if (feedState.value) feedState.value = { ...feedState.value, stale: true }
      return
    }
    data.value = {
      summary: status.value.summary,
      history: history.status === 'fulfilled' ? history.value : null,
      window,
      fetchedAt: status.value.feedState.fetchedAt,
    }
    feedState.value = status.value.feedState
    error.value = false
  } finally {
    if (!current.signal.aborted) refreshing.value = false
  }
}
function toggleGroup(event: MouseEvent) {
  if (!(event.target instanceof Element)) return
  const button = event.target.closest('.ikun-openai-group-header')
  const group = button?.closest('[data-openai-group]')
  if (!button || !group) return
  button.setAttribute('aria-expanded', String(group.classList.toggle('is-expanded')))
}
onMounted(() => {
  void refresh()
  timer = setInterval(() => { if (document.visibilityState === 'visible') void refresh() }, 300000)
})
onBeforeUnmount(() => { request?.abort(); clearInterval(timer) })
</script>

<template>
  <section class="reset-surface reset-service-status" aria-labelledby="reset-service-title">
    <header class="reset-panel-heading">
      <h2 id="reset-service-title">OpenAI 官方状态</h2>
      <AntButton type="default" size="small" class="reset-official-link" href="https://status.openai.com/"
        target="_blank" rel="noopener noreferrer">
        <template #icon><ExportOutlined /></template>官方页面
      </AntButton>
    </header>
    <div v-if="!data && !error" class="reset-service-state" role="status" aria-label="正在读取官方状态">
      <AntSkeleton active :title="false" :paragraph="{ rows: 2 }" />
    </div>
    <div v-else-if="!data" class="reset-service-state reset-service-retry" role="status">
      <span class="reset-muted">暂时无法读取官方状态</span>
      <AntButton size="small" :loading="refreshing" @click="refresh">
        <template #icon><ReloadOutlined /></template>重试
      </AntButton>
    </div>
    <!-- 保留已有状态历史和展开交互，来源文本经过清洗后再渲染。 -->
    <div v-else @click="toggleGroup" v-html="markup" />
    <FeedStatus v-if="feedState?.stale" class="reset-service-state reset-muted" :state="feedState" />
  </section>
</template>
