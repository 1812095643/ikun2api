<script setup lang="ts">
import { computed } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSpin from 'ant-design-vue/es/spin'
import AppLayout from '@/components/layout/AppLayout.vue'
import FeedStatus from '@/components/workspace/FeedStatus.vue'
import NewsFilters from '@/components/workspace/news/NewsFilters.vue'
import NewsStory from '@/components/workspace/news/NewsStory.vue'
import { useNews } from '@/composables/workspace/useNews'

const { view, search, filters, sourceChoice, visible, categories, tags, sources, favorites,
  favoriteIds, loading, error, hasMore, feedState, saving, load, toggleFavorite } = useNews()
const tabs = computed(() => [
  { value: 'latest', label: '最新' }, { value: 'hot', label: '热门' },
  { value: 'recommended', label: '推荐' },
  { value: 'favorites', label: favorites.value.length ? `收藏 ${favorites.value.length}` : '收藏' },
])

function selectView(value: string | number) {
  view.value = String(value)
}
</script>

<template>
  <AppLayout class="ikun-news-page">
    <div class="news-content">
      <section class="news-toolbar" aria-label="筛选新闻">
        <AntSegmented class="ikun-page-switcher" :value="view" :options="tabs" aria-label="新闻视图" @change="selectView" />
        <NewsFilters v-model:search="search" v-model:category-id="filters.categoryId"
          v-model:tag-id="filters.tagId" v-model:source-choice="sourceChoice"
          :categories="categories" :tags="tags" :sources="sources">
          <template v-if="view !== 'favorites'" #default>
            <AntButton :loading="loading" aria-label="刷新新闻" @click="load()">
              <template #icon><ReloadOutlined /></template>刷新
            </AntButton>
          </template>
        </NewsFilters>
      </section>
      <AntAlert v-if="error" type="error" show-icon :message="error">
        <template v-if="view !== 'favorites'" #action><AntButton size="small" @click="load()">重试</AntButton></template>
      </AntAlert>
      <div v-if="loading && !visible.length" class="news-state" role="status" aria-label="正在读取新闻"><AntSpin /></div>
      <div v-else-if="!visible.length && !error" class="news-state">
        <AntEmpty :description="view === 'favorites' ? '暂无匹配的收藏' : '没有匹配的新闻'" />
      </div>
      <section v-if="visible.length" class="news-grid" aria-label="新闻列表">
        <NewsStory v-for="item in visible" :key="item.id" :item="item"
          :saved="favoriteIds.has(item.id)" :busy="saving.has(item.id)" @favorite="toggleFavorite(item)" />
      </section>
      <footer v-if="visible.length || feedState" class="news-footer">
        <span v-if="visible.length">{{ visible.length }} 篇</span>
        <AntButton v-if="hasMore && view !== 'favorites'" class="news-more" :loading="loading" @click="load(true)">加载更多</AntButton>
        <FeedStatus v-if="view !== 'favorites'" class="news-updated" :state="feedState" :loading="loading" />
      </footer>
    </div>
  </AppLayout>
</template>

<style scoped>
.news-content { display: grid; gap: 14px; min-width: 0; max-width: 1440px; margin-inline: auto; container-type: inline-size; color: var(--ikun-text); font-family: var(--ikun-font-ui); }
.news-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding: 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); }
.news-toolbar .ant-segmented { flex: none; }
.news-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); grid-auto-rows: 1px; grid-auto-flow: dense; column-gap: 16px; row-gap: 0; align-items: start; }
.news-state { display: grid; justify-items: center; padding: 22px 16px; }
.news-footer { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 8px; color: var(--ikun-muted); font-size: 12px; }
.news-more { grid-column: 2; justify-self: center; }
.news-footer .news-updated { grid-column: 3; justify-self: end; color: var(--ikun-muted); }
@container (max-width: 570px) {
  .news-toolbar .ant-segmented { width: 100%; }
  .news-toolbar :deep(.ant-segmented-item) { flex: 1; }
  .news-footer { grid-template-columns: 1fr 1fr; }
  .news-more { grid-column: 1 / -1; grid-row: 2; }
  .news-footer .news-updated { grid-column: 2; }
}
</style>
