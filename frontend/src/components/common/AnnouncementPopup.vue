<script setup lang="ts">
import { computed, shallowRef, useId, watch } from 'vue'
import { CalendarOutlined, CheckOutlined, CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import { useI18n } from 'vue-i18n'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatDateTimeToMinute } from '@/utils/format'
import type { Announcement } from '@/types'
import AnnouncementContent from './AnnouncementContent.vue'

type ReadableAnnouncement = Pick<Announcement, 'title' | 'content' | 'created_at' | 'starts_at'>
const props = withDefaults(defineProps<{
  announcement?: ReadableAnnouncement | null
  mode?: 'notification' | 'preview' | 'detail'
  suspended?: boolean
}>(), { announcement: null, mode: 'notification', suspended: false })
const emit = defineEmits<{ close: []; closed: [] }>()
const { t, locale } = useI18n()
const titleId = useId()
const store = useAnnouncementStore()
const notification = computed(() => props.mode === 'notification')
const visibleAnnouncement = computed(() => notification.value
  ? (props.suspended ? null : store.currentPopup)
  : props.announcement)
const content = shallowRef<ReadableAnnouncement | null>(null)
watch(visibleAnnouncement, (notice) => {
  if (notice) content.value = notice
}, { immediate: true })
const date = computed(() => content.value?.starts_at || content.value?.created_at)
const displayDate = computed(() => formatDateTimeToMinute(date.value, locale.value))

function handleDismiss() {
  if (notification.value) {
    void store.dismissPopup()
  } else {
    emit('close')
  }
}

function afterClose() {
  if (!visibleAnnouncement.value) content.value = null
  emit('closed')
}
</script>

<template>
  <AntModal :open="!!visibleAnnouncement" centered :width="600" wrap-class-name="ikun-announcement-modal"
    :z-index="notification ? 1400 : 1300" :wrap-props="{ 'aria-modal': true, 'aria-labelledby': titleId }"
    :closable="false" :footer="null" :keyboard="!notification" :mask-closable="!notification"
    :focus-trigger-after-close="mode !== 'detail'" destroy-on-close :after-close="afterClose" @cancel="handleDismiss">
    <div v-if="content" class="announcement-reader">
      <div v-if="displayDate || !notification" class="announcement-reader-top">
        <div v-if="displayDate" class="announcement-reader-date">
          <CalendarOutlined aria-hidden="true" />
          <time :datetime="date">{{ displayDate }}</time>
        </div>
        <AntButton v-if="!notification" type="text" class="announcement-reader-close"
          :aria-label="t('common.close')" :title="t('common.close')"
          data-testid="announcement-popup-dismiss" @click="handleDismiss">
          <template #icon><CloseOutlined aria-hidden="true" /></template>
        </AntButton>
      </div>
      <div class="announcement-reader-scroll" tabindex="0">
        <h2 :id="titleId" class="announcement-reader-title">{{ content.title || t('announcements.detail') }}</h2>
        <AnnouncementContent :content="content.content" />
      </div>
      <div v-if="notification" class="announcement-reader-actions">
        <AntButton type="primary" class="announcement-reader-confirm" data-testid="announcement-popup-dismiss"
          @click="handleDismiss">
          <template #icon><CheckOutlined aria-hidden="true" /></template>
          {{ t('announcements.markRead') }}
        </AntButton>
      </div>
    </div>
  </AntModal>
</template>

<style>
.ikun-announcement-modal {
  --announcement-reader-inset: clamp(20px, 5vw, 32px);
  overscroll-behavior: contain;
}
.ikun-announcement-modal .ant-modal { max-width: calc(100vw - 24px); }
.ikun-announcement-modal .ant-modal-content {
  overflow: hidden;
  padding: 0;
  border-radius: 14px;
  background: radial-gradient(ellipse 385px 155px at top left,
    color-mix(in srgb, var(--ikun-accent) 9%, transparent), transparent), var(--ikun-panel);
  color: var(--ikun-text);
  box-shadow: 0 0 0 1px var(--ikun-card-border), 0 4px 14px rgb(0 0 0 / .1), 0 22px 64px rgb(0 0 0 / .22);
}
.announcement-reader {
  display: flex;
  flex-direction: column;
  max-block-size: calc(100dvh - 32px);
}
.announcement-reader-top {
  display: flex;
  flex: none;
  align-items: center;
  gap: 12px;
  min-block-size: 52px;
  padding: 8px 12px 0 var(--announcement-reader-inset);
}
.announcement-reader-date {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--ikun-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}
.announcement-reader-date .anticon { color: var(--ikun-accent); }
.announcement-reader-close.ant-btn {
  display: inline-grid;
  flex: none;
  width: 36px;
  height: 36px;
  margin-inline-start: auto;
  padding: 0;
  place-items: center;
  border-color: transparent;
  border-radius: 50%;
  box-shadow: none;
  color: var(--ikun-muted);
}
.announcement-reader-close.ant-btn:hover {
  background: var(--ikun-nav-hover);
  color: var(--ikun-text);
}
.announcement-reader-date .anticon, .announcement-reader-close .anticon, .announcement-reader-confirm .anticon {
  display: flex;
  align-items: center;
  line-height: 1;
}
.announcement-reader-scroll {
  min-block-size: 0;
  overflow: auto;
  overscroll-behavior: contain;
  padding: 5px var(--announcement-reader-inset) 28px;
}
.announcement-reader-scroll:first-child { padding-block-start: var(--announcement-reader-inset); }
.announcement-reader-scroll:focus-visible {
  outline: 2px solid var(--ikun-accent);
  outline-offset: -3px;
}
.announcement-reader-title {
  margin: 0 0 15px;
  color: var(--ikun-text);
  font-size: clamp(20px, 3vw, 26px);
  font-weight: 600;
  line-height: 1.36;
  overflow-wrap: anywhere;
  text-wrap: balance;
}
.announcement-reader-actions {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: flex-end;
  padding: 0 var(--announcement-reader-inset) 20px;
}
.announcement-reader-confirm.ant-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 36px;
  gap: 6px;
}
.announcement-reader-confirm .anticon + span { margin-inline-start: 0; }
@media (max-width: 480px) {
  .announcement-reader { max-block-size: calc(100dvh - 24px); }
  .announcement-reader-top { padding-inline-end: 8px; }
  .announcement-reader-close.ant-btn { width: 44px; height: 44px; }
  .announcement-reader-confirm.ant-btn { min-height: 44px; }
}
</style>
