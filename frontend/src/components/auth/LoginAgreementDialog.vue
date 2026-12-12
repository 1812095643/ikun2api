<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useResizeObserver } from '@vueuse/core'
import { CheckOutlined } from '@ant-design/icons-vue'
import AntModal from 'ant-design-vue/es/modal'
import AntTabs from 'ant-design-vue/es/tabs'
import AntButton from 'ant-design-vue/es/button'
import { renderAnnouncement } from '@/utils/announcementContent'
import type { LoginAgreementDocument } from '@/types'
import { useResendCountdown } from './useResendCountdown'

const props = defineProps<{
  documents: LoginAgreementDocument[]
  updatedAt?: string
  disabled?: boolean
  prompt: boolean
}>()
const emit = defineEmits<{ finish: [agree: boolean] }>()
const { t } = useI18n()
const selected = ref(props.documents[0]?.id)
const current = computed(() => props.documents.find(doc => doc.id === selected.value))
const content = computed(() => renderAnnouncement(current.value?.content_md?.trim() || ''))
const article = useTemplateRef<HTMLElement>('article')
const completed = ref(new Set<string>())
const { countdown, startCountdown } = useResendCountdown()
const unlocked = computed(() => countdown.value === 0 || props.documents.every(doc => completed.value.has(doc.id)))

// 每次打开只计时一次；切换条款不重置倒计时，也不沿用上一份的滚动位置。
startCountdown(5)
function checkReading() {
  const el = article.value
  if (!el?.clientHeight || !current.value || !content.value) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 1) completed.value.add(current.value.id)
}
watch(article, checkReading, { flush: 'post' })
useResizeObserver(article, checkReading)

function finish(agree: boolean) {
  if (!unlocked.value || (agree && props.disabled)) return
  emit('finish', agree)
}
</script>

<template>
  <AntModal open centered :width="640" :closable="unlocked" :keyboard="unlocked" :mask-closable="unlocked" @cancel="finish(false)">
    <template #title>
      {{ t('legal.loginAgreementPrompt.agreementTitle') }}
      <small v-if="updatedAt" class="agreement-date">{{ updatedAt }}</small>
    </template>
    <AntTabs v-model:active-key="selected" size="small" :tab-bar-gutter="20">
      <AntTabs.TabPane v-for="doc in documents" :key="doc.id">
        <template #tab>
          <span class="agreement-tab">{{ doc.title }}<CheckOutlined v-if="completed.has(doc.id)" aria-hidden="true" /></span>
        </template>
      </AntTabs.TabPane>
    </AntTabs>
    <article v-if="content" :key="selected" ref="article" class="agreement-body" tabindex="0"
      :aria-label="current?.title" @scroll.passive="checkReading" v-html="content" />
    <p v-else class="agreement-empty">{{ t('legal.loginAgreementPrompt.unpublished') }}</p>
    <template #footer>
      <div class="agreement-footer">
        <span v-if="!unlocked" class="agreement-wait" role="timer">{{ t('legal.loginAgreementPrompt.readOrWait', { seconds: countdown }) }}</span>
        <div class="agreement-actions">
          <AntButton v-if="prompt" :disabled="!unlocked" @click="finish(false)">{{ t('legal.loginAgreementPrompt.reject') }}</AntButton>
          <AntButton type="primary" :disabled="!unlocked || disabled" @click="finish(true)">{{ t('legal.loginAgreementPrompt.accept') }}</AntButton>
        </div>
      </div>
    </template>
  </AntModal>
</template>

<style scoped>
.agreement-date { margin-inline-start: 8px; color: var(--ikun-muted); font-size: 12px; font-weight: 400; }
.agreement-tab { display: inline-flex; align-items: center; gap: 4px; }
.agreement-tab .anticon { margin: 0; font-size: 12px; color: var(--ikun-success, #16a34a); }
.agreement-empty { padding: 28px 0; text-align: center; color: var(--ikun-muted); }
.agreement-body { max-height: min(52dvh, 520px); overflow: auto; overscroll-behavior: contain; line-height: 1.8; overflow-wrap: anywhere; }
.agreement-body :deep(:is(h1,h2,h3)) { font-weight: 650; margin: 12px 0 6px; font-size: 1.1em; }
.agreement-body :deep(:is(ul,ol)) { list-style: revert; padding-inline-start: 22px; }
.agreement-body :deep(p) { margin-block-end: 10px; }
.agreement-body :deep(img) { max-width: 100%; }
.agreement-body :deep(a) { color: var(--ikun-accent); text-decoration: underline; }
.agreement-footer { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.agreement-wait { color: var(--ikun-muted); font-size: 13px; font-variant-numeric: tabular-nums; }
.agreement-actions { margin-inline-start: auto; }
</style>
