<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import type { NewsItem } from '@/api/workspace'
import newsIcons from '@/assets/workspace/news-icons.svg'
const props = defineProps<{ item: NewsItem; saved: boolean; busy: boolean }>()
const emit = defineEmits<{ favorite: [] }>()
const surface = ref<HTMLElement | null>(null), rows = ref(260)
let observer: ResizeObserver | undefined
const articleURL = computed(() => 'https://news.macos.do/api/v1/news/' + props.item.id + '/open')
function sprite(icon?: string) { return newsIcons + '#tabler-' + (/^[a-z0-9-]+$/.test(icon || '') ? icon : 'tag') }
function relativeTime(value: number) {
  const delta = (value - Date.now()) / 1000
  const format = new Intl.RelativeTimeFormat('zh-CN', { numeric: 'auto' })
  for (const [unit, seconds] of [['year', 31536000], ['month', 2592000], ['day', 86400], ['hour', 3600], ['minute', 60]] as const)
    if (Math.abs(delta) >= seconds || unit === 'minute') return format.format(Math.round(delta / seconds), unit)
  return '刚刚'
}
onMounted(() => {
  if (!surface.value) return
  observer = new ResizeObserver(() => { if (surface.value) rows.value = Math.ceil(surface.value.getBoundingClientRect().height + 16) })
  observer.observe(surface.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <article class="news-story" :aria-label="item.title" :style="{ gridRowEnd: 'span ' + rows }">
    <div ref="surface" class="story-surface">
      <header class="story-meta">
        <div class="story-origin">
          <span v-if="item.category" class="story-category"><svg aria-hidden="true" fill="none" stroke="currentColor" viewBox="0 0 24 24"><use :href="sprite(item.category.iconId)" /></svg>{{ item.category.name }}</span>
          <span class="story-source" :title="item.source.name">{{ item.source.name }}</span>
        </div>
        <time :datetime="new Date(item.publishedAt).toISOString()" :title="new Date(item.publishedAt).toLocaleString('zh-CN')">{{ relativeTime(item.publishedAt) }}</time>
        <AntButton type="text" size="small" class="bookmark-button" :class="{ saved }" :loading="busy"
          :aria-label="saved ? '取消收藏' : '收藏新闻'" :title="saved ? '取消收藏' : '收藏新闻'" :aria-pressed="saved" @click="emit('favorite')">
          <template #icon><Icon name="bookmark" size="sm" aria-hidden="true" /></template>
        </AntButton>
      </header>
      <h2 class="story-title"><a :href="articleURL" target="_blank" rel="noopener noreferrer">{{ item.title }}<Icon name="externalLink" size="xs" aria-hidden="true" /></a></h2>
      <p v-if="item.summary" class="story-summary">{{ item.summary }}</p>
      <footer v-if="item.tags.length" class="story-tags">
        <AntTag v-for="tag in item.tags" :key="tag.id"><svg aria-hidden="true" fill="none" stroke="currentColor" viewBox="0 0 24 24"><use :href="sprite(tag.iconId)" /></svg>{{ tag.name }}</AntTag>
      </footer>
    </div>
  </article>
</template>

<style scoped>
.news-story { grid-column-start: auto; min-width: 0; padding-bottom: 16px; }
.story-surface { padding: 14px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); background: var(--ikun-panel); color: var(--ikun-text); transition: border-color var(--ikun-color-duration); }
.story-surface:focus-within, .story-surface:hover { border-color: color-mix(in srgb, var(--ikun-accent) 30%, var(--ikun-line)); }
.story-meta { display: flex; align-items: center; gap: 6px; color: var(--ikun-muted); font-size: 12px; min-width: 0; }
.story-origin { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; flex: 1; min-width: 0; }
.story-category { display: inline-flex; align-items: center; gap: 4px; color: var(--ikun-accent); }
.story-category svg, .story-tags svg { width: 13px; height: 13px; flex-shrink: 0; }
.story-source { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.story-meta time { white-space: nowrap; font-variant-numeric: tabular-nums; }
.bookmark-button.ant-btn { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 30px; height: 30px; padding: 0; color: var(--ikun-muted); }
.bookmark-button.saved { background: var(--ikun-nav-hover); color: var(--ikun-accent); }
.story-title { font-size: 16px; line-height: 1.45; font-weight: 500; margin: 6px 0; overflow-wrap: anywhere; }
.story-title a { color: var(--ikun-text); }
.story-title a:hover, .story-title a:focus-visible { color: var(--ikun-accent); }
.story-title a:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
.story-title svg { display: inline; margin-inline-start: 5px; vertical-align: -.05em; color: var(--ikun-muted); }
.story-summary { color: var(--ikun-muted); font-size: 13px; line-height: 1.65; overflow-wrap: anywhere; margin: 0; }
.story-tags { display: flex; flex-wrap: wrap; gap: 5px; margin-top: 10px; }
.story-tags .ant-tag { display: inline-flex; align-items: center; gap: 4px; margin-inline-end: 0; color: var(--ikun-muted); }
</style>
