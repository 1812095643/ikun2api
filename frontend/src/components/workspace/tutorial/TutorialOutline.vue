<script setup lang="ts">
import { shallowRef, useId, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { AlignLeftOutlined, DownOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import { tutorialHref, type TutorialHeading } from '@/utils/tutorial'

const props = defineProps<{ articleId: string; items: readonly TutorialHeading[]; activeId: string }>()
const outlineId = useId()
const wide = useMediaQuery('(min-width: 1100px)')
const open = shallowRef(false)
watch(() => props.articleId, () => { open.value = false })
</script>

<template>
  <aside class="tutorial-toc">
    <h2 v-if="wide" class="tutorial-rail-title">本页目录</h2>
    <AntButton v-else block class="tutorial-rail-toggle" :aria-controls="outlineId"
      :aria-expanded="open" @click="open = !open">
      <template #icon><AlignLeftOutlined aria-hidden="true" /></template>
      <span>本页目录</span>
      <DownOutlined class="tutorial-rail-caret" aria-hidden="true" />
    </AntButton>
    <nav v-show="wide || open" :id="outlineId" class="tutorial-outline-links" aria-label="本页目录">
      <RouterLink v-for="item in items" :key="item.id" :to="tutorialHref(articleId, item.id)"
        :class="{ 'is-subsection': item.level === 3 }" :aria-current="item.id === activeId ? 'location' : undefined"
        @click="open = false">{{ item.title }}</RouterLink>
    </nav>
  </aside>
</template>
