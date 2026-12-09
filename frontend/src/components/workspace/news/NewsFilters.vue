<script setup lang="ts">
import { computed, useId } from 'vue'
import { SearchOutlined } from '@ant-design/icons-vue'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import type { Taxonomy } from '@/api/workspace'
const props = defineProps<{ categories: Taxonomy[]; tags: Taxonomy[]; sources: Taxonomy[] }>()
const search = defineModel<string>('search', { required: true })
const categoryId = defineModel<string>('categoryId', { required: true })
const tagId = defineModel<string>('tagId', { required: true })
const sourceChoice = defineModel<string>('sourceChoice', { required: true })
const filterId = useId()

function options(items: Taxonomy[], all: string, valueFor = (item: Taxonomy) => String(item.id)) {
  return [{ value: '', label: all }, ...items.map(item => ({ value: valueFor(item), label: item.name }))]
}

const categoryOptions = computed(() => options(props.categories, '全部分类'))
const tagOptions = computed(() => options(props.tags, '全部标签'))
const sourceOptions = computed(() => options(props.sources, '全部来源', item => `${item.type ?? ''}:${item.id}`))
</script>

<template>
  <div class="news-filters" :class="{ 'with-action': $slots.default }">
    <AntInput v-model:value="search" class="news-search" allow-clear placeholder="搜索标题或摘要" aria-label="搜索已加载新闻">
      <template #prefix><SearchOutlined aria-hidden="true" /></template>
    </AntInput>
    <label class="sr-only" :for="`${filterId}-category`">新闻分类</label>
    <AntSelect :id="`${filterId}-category`" v-model:value="categoryId" :options="categoryOptions" show-search option-filter-prop="label" />
    <label class="sr-only" :for="`${filterId}-tag`">新闻标签</label>
    <AntSelect :id="`${filterId}-tag`" v-model:value="tagId" :options="tagOptions" show-search option-filter-prop="label" />
    <label class="sr-only" :for="`${filterId}-source`">新闻来源</label>
    <AntSelect :id="`${filterId}-source`" v-model:value="sourceChoice" :options="sourceOptions" show-search option-filter-prop="label" />
    <slot />
  </div>
</template>

<style scoped>
.news-filters { display: grid; flex: 1 1 510px; grid-template-columns: minmax(136px, 1.65fr) repeat(3, minmax(92px, 1fr)); align-items: center; gap: 8px; min-width: 0; }
.news-filters.with-action { grid-template-columns: minmax(136px, 1.65fr) repeat(3, minmax(92px, 1fr)) auto; }
.news-filters > * { min-width: 0; }
.news-search .anticon { color: var(--ikun-muted); }
@container (max-width: 570px) {
  .news-filters, .news-filters.with-action { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .news-search, .news-filters:not(.with-action) > :last-child { grid-column: 1 / -1; }
}
</style>
