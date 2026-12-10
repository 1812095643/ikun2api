<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import AppLayout from '@/components/layout/AppLayout.vue'
import FeedStatus from '@/components/workspace/FeedStatus.vue'
import ResetOverview from '@/components/workspace/reset/ResetOverview.vue'
import ResetCalendar from '@/components/workspace/reset/ResetCalendar.vue'
import ResetContextDrawer from '@/components/workspace/reset/ResetContextDrawer.vue'
import ResetPostCard from '@/components/workspace/reset/ResetPostCard.vue'
import ServiceStatus from '@/components/workspace/reset/ServiceStatus.vue'
import '@/styles/reset-monitor.css'
import { useResetMonitor } from '@/composables/workspace/useResetMonitor'
import type { ResetPost } from '@/api/workspace'

const { summary, items, category, counts, loading, error, cursor, now, feedState, load } = useResetMonitor()
const contextPost = shallowRef<ResetPost | null>(null)
const categories = [
  { value: 0, label: '全部动态' }, { value: 10, label: '额度重置' },
  { value: 20, label: '重置预告' }, { value: 30, label: '相关动态' }
]
const categoryOptions = computed(() => categories.map(({ value, label }) => {
  const count = counts.value.find(item => item.category === value)?.count
  return { value, label: count == null ? label : `${label} ${count}` }
}))
function selectCategory(value: string | number) {
  category.value = Number(value)
}
</script>

<template>
  <AppLayout>
    <div class="reset-monitor">
      <ResetOverview :summary="summary" :now="now" :loading="loading" />
      <div class="reset-monitor-grid">
        <section class="reset-surface reset-feed" aria-label="重置动态">
          <header class="reset-panel-heading reset-feed-toolbar">
            <AntSegmented class="ikun-page-switcher" :value="category" :options="categoryOptions"
              aria-label="重置动态分类" @change="selectCategory" />
            <div class="reset-toolbar-actions">
              <FeedStatus v-if="feedState?.fetchedAt" class="reset-feed-status" :state="feedState" :loading="loading" />
              <AntButton :loading="loading" @click="load()">
                <template #icon><ReloadOutlined /></template>刷新
              </AntButton>
            </div>
          </header>
          <AntAlert v-if="error && items.length" class="reset-feed-notice" type="warning" show-icon :message="error" />
          <div v-if="loading && !items.length" class="reset-feed-state" role="status" aria-label="正在读取动态">
            <AntSkeleton active avatar :paragraph="{ rows: 2 }" />
          </div>
          <div v-else-if="!items.length" class="reset-feed-state">
            <AntEmpty :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
              :description="error ? '动态暂时无法同步' : '暂无匹配的动态'" />
          </div>
          <div v-else>
            <ResetPostCard v-for="post in items" :key="post.id" :post="post" allow-context
              @context="contextPost = $event" />
          </div>
          <footer v-if="cursor" class="reset-feed-more">
            <AntButton :loading="loading" @click="load(true)">加载更多</AntButton>
          </footer>
        </section>

        <aside class="reset-monitor-rail">
          <ResetCalendar :events="summary?.recentResets ?? []" :updated-at="summary?.updatedAt ?? null" :now="now" />
          <ServiceStatus />
        </aside>
      </div>

      <ResetContextDrawer :post="contextPost" @close="contextPost = null" />
    </div>
  </AppLayout>
</template>
