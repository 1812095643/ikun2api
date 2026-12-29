<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import TutorialBody from './TutorialBody.vue'
import { useClipboard } from '@/composables/useClipboard'
import { tutorialFaqs, tutorialFeedback, tutorialHref } from '@/utils/tutorial'

const route = useRoute()
const router = useRouter()
const all = '全部问题'
const category = shallowRef(all)
const { copyToClipboard } = useClipboard()
const categories = [all, ...new Set(tutorialFaqs.map(item => item.category))]
const questions = computed(() => tutorialFaqs.filter(item => category.value === all || item.category === category.value))

watch(() => route.hash, hash => {
  if (hash.startsWith('#faq-')) category.value = all
}, { immediate: true })

function selectCategory(item: string) {
  category.value = item
  if (route.hash.startsWith('#faq-') && !questions.value.some(question => route.hash === `#faq-${question.id}`)) {
    void router.replace({ hash: '' })
  }
}
</script>

<template>
  <div class="tutorial-help">
    <div class="tutorial-help-shortcuts">
      <RouterLink to="/pricing-guide">费用与公益额度 <Icon name="arrowRight" size="sm" /></RouterLink>
      <RouterLink :to="tutorialHref('start')">第一次使用？从快速开始读起 <Icon name="arrowRight" size="sm" /></RouterLink>
      <RouterLink :to="tutorialHref('errors')">接入遇到问题？按错误码排查 <Icon name="arrowRight" size="sm" /></RouterLink>
    </div>
    <div class="tutorial-faq-categories" aria-label="问题分类">
      <button
        v-for="item in categories"
        :key="item"
        type="button"
        :aria-pressed="category === item"
        @click="selectCategory(item)"
      >{{ item }}</button>
    </div>
    <div aria-live="polite">
      <p class="tutorial-result-count">共 {{ questions.length }} 个问题</p>
      <details v-for="item in questions" :id="`faq-${item.id}`" :key="item.id" class="tutorial-faq-item">
        <summary>{{ item.question }}<Icon name="plus" size="sm" /></summary>
        <TutorialBody :html="item.answer" />
      </details>
    </div>
    <section class="tutorial-support">
      <h2>还没有找到答案？</h2>
      <p>在工单中写清发生时间、客户端版本和脱敏报错。提交后可在同一张工单里查看回复、补充信息。</p>
      <div class="ws-actions">
        <a href="/tickets" target="_blank" rel="noopener noreferrer" class="ws-button ws-button-primary">提交工单<Icon name="arrowRight" size="sm" /></a>
        <button type="button" class="ws-button" @click="copyToClipboard(tutorialFeedback)"><Icon name="copy" size="sm" />复制排查信息模板</button>
      </div>
    </section>
  </div>
</template>
