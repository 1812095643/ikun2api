<script setup lang="ts">
import { BellOutlined } from '@ant-design/icons-vue'
import AntBadge from 'ant-design-vue/es/badge'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import { useAnnouncementStore } from '@/stores/announcements'

const { t } = useI18n()
const store = useAnnouncementStore()

function openAnnouncements() {
  window.dispatchEvent(new Event('ikun-open-announcements'))
}
</script>

<template>
  <AntButton type="text" class="ikun-topbar-control" data-tour="header-announcements" aria-haspopup="dialog"
    :aria-label="store.unreadCount ? t('announcements.title') + ' · ' + t('announcements.newCount', { count: store.unreadCount }) : t('announcements.title')"
    @click="openAnnouncements">
    <template #icon>
      <AntBadge :count="store.unreadCount" :overflow-count="99" size="small" aria-hidden="true" class="announcement-badge">
        <BellOutlined />
      </AntBadge>
    </template>
    <span>{{ t('announcements.title') }}</span>
  </AntButton>
</template>

<style scoped>
.announcement-badge { display: inline-flex; }
.announcement-badge :deep(.ant-badge-count) { inset-inline-end: 1px; inset-block-start: 1px; }
</style>
