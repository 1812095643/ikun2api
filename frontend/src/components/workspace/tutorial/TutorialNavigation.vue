<script setup lang="ts">
import { computed, shallowRef, useId, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { BookOutlined, DownOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import { tutorialHref, type TutorialDocument } from '@/utils/tutorial'

const props = defineProps<{ documents: readonly TutorialDocument[]; activeId: string }>()
const directoryId = useId()
const wide = useMediaQuery('(min-width: 901px)')
const mobileOpen = shallowRef(false)
const openGroups = shallowRef<string[]>([])
const groups = computed(() => {
  const byCategory = new Map<string, TutorialDocument[]>()
  for (const item of props.documents) {
    const list = byCategory.get(item.category)
    if (list) list.push(item)
    else byCategory.set(item.category, [item])
  }
  return Array.from(byCategory, ([category, items]) => ({ category, items }))
})

watch(() => props.activeId, activeId => {
  const current = props.documents.find(item => item.id === activeId)
  if (current && !openGroups.value.includes(current.category)) {
    openGroups.value = [...openGroups.value, current.category]
  }
}, { immediate: true })

function updateGroups(keys: string | number | (string | number)[]) {
  openGroups.value = (Array.isArray(keys) ? keys : [keys]).map(String)
}
</script>

<template>
  <aside class="tutorial-navigation">
    <h2 v-if="wide" class="tutorial-rail-title">教程目录</h2>
    <AntButton v-else block class="tutorial-rail-toggle" :aria-controls="directoryId"
      :aria-expanded="mobileOpen" @click="mobileOpen = !mobileOpen">
      <template #icon><BookOutlined aria-hidden="true" /></template>
      <span>教程目录</span>
      <DownOutlined class="tutorial-rail-caret" aria-hidden="true" />
    </AntButton>
    <nav v-show="wide || mobileOpen" :id="directoryId" class="tutorial-directory" aria-label="教程目录">
      <AntCollapse :active-key="openGroups" ghost expand-icon-position="end" @change="updateGroups">
        <AntCollapsePanel v-for="group in groups" :key="group.category" :header="group.category">
          <ul class="tutorial-nav-group">
            <li v-for="item in group.items" :key="item.id">
              <RouterLink :to="tutorialHref(item.id)" class="tutorial-nav-link"
                :aria-current="item.id === activeId ? 'page' : undefined" @click="mobileOpen = false">
                {{ item.title }}
              </RouterLink>
            </li>
          </ul>
        </AntCollapsePanel>
      </AntCollapse>
    </nav>
  </aside>
</template>
