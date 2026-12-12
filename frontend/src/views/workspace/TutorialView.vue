<script setup lang="ts">
import { useTemplateRef } from 'vue'
import TutorialHeader from '@/components/workspace/tutorial/TutorialHeader.vue'
import TutorialNavigation from '@/components/workspace/tutorial/TutorialNavigation.vue'
import TutorialArticle from '@/components/workspace/tutorial/TutorialArticle.vue'
import TutorialOutline from '@/components/workspace/tutorial/TutorialOutline.vue'
import { useTutorial } from '@/composables/workspace/useTutorial'
import { tutorialDocuments } from '@/utils/tutorial'
import '@/styles/workspace.css'
import '@/styles/tutorial.css'

const content = useTemplateRef<HTMLElement>('content')
const { active, toc, activeSection, previous, next } = useTutorial(content)
</script>

<template>
  <div class="workspace tutorial-site">
    <a class="tutorial-skip-link" href="#tutorial-content">跳转到正文</a>
    <TutorialHeader />
    <main ref="content" class="tutorial-layout" :class="{ 'has-outline': toc.length > 0 }">
      <TutorialNavigation :documents="tutorialDocuments" :active-id="active.id" />
      <TutorialOutline v-if="toc.length" :article-id="active.id" :items="toc" :active-id="activeSection" />
      <TutorialArticle :document="active" :previous="previous" :next="next" />
    </main>
  </div>
</template>
