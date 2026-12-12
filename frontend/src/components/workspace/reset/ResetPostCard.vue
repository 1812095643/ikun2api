<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { CommentOutlined, ExportOutlined, TranslationOutlined } from '@ant-design/icons-vue'
import AntAvatar from 'ant-design-vue/es/avatar'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import { formatTime, safeExternalURL, type ResetPost } from '@/api/workspace'
import tiboAvatar from '@/assets/workspace/thsottiaux.jpg'

const props = defineProps<{ post: ResetPost; allowContext?: boolean }>()
const emit = defineEmits<{ context: [post: ResetPost] }>()
const original = shallowRef(false)
const category = computed(() => {
  if (props.post.category === 10) return { label: '额度重置', color: 'success' }
  if (props.post.category === 20) return { label: '重置预告', color: 'processing' }
  return { label: '相关动态', color: undefined }
})
const source = computed(() => safeExternalURL(props.post.sourceUrl))
const text = computed(() => original.value ? props.post.originalText : props.post.translatedText || props.post.originalText)
const hasTranslation = computed(() => Boolean(props.post.translatedText && props.post.translatedText !== props.post.originalText))
</script>

<template>
  <article class="reset-post">
    <AntAvatar :src="tiboAvatar" :size="34" class="reset-post-avatar">T</AntAvatar>
    <div class="reset-post-main">
      <header class="reset-post-header">
        <div class="reset-post-identity">
          <strong>Tibo</strong>
          <span>@thsottiaux</span>
          <time :datetime="post.publishedAt">{{ formatTime(post.publishedAt) }}</time>
        </div>
        <AntTag :color="category.color" class="reset-post-tag">{{ category.label }}</AntTag>
      </header>
      <p v-if="post.replyingTo?.username" class="reset-post-reply">回复 @{{ post.replyingTo.username }}</p>
      <p class="reset-post-text" dir="auto">{{ text }}</p>
      <footer v-if="hasTranslation || source || (allowContext && post.isReply)" class="reset-post-actions">
        <AntButton v-if="hasTranslation" type="text" size="small" :aria-pressed="original" @click="original = !original">
          <template #icon><TranslationOutlined /></template>{{ original ? '显示译文' : '显示原文' }}
        </AntButton>
        <AntButton v-if="allowContext && post.isReply" type="text" size="small" aria-haspopup="dialog"
          @click="emit('context', post)">
          <template #icon><CommentOutlined /></template>对话上下文
        </AntButton>
        <AntButton v-if="source" type="text" size="small" class="reset-post-source"
          :href="source" target="_blank" rel="noopener noreferrer">
          <template #icon><ExportOutlined /></template>原帖
        </AntButton>
      </footer>
    </div>
  </article>
</template>
