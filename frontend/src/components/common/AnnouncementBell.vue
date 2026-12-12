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
  <AntButton
    type="text"
    class="ikun-topbar-control"
    data-tour="header-announcements"
    aria-haspopup="dialog"
    :aria-label="store.unreadCount ? t('announcements.newCount', store.unreadCount) : t('announcements.title')"
    @click="openAnnouncements"
  >
    <template #icon><BellOutlined /></template>
    <span>{{ t('announcements.title') }}</span>
    <AntBadge
      v-if="store.unreadCount > 0"
      :count="store.unreadCount"
      :overflow-count="99"
      size="small"
      aria-hidden="true"
      class="announcement-count"
    />
  </AntButton>
</template>

<style scoped>
.announcement-count {
  display: inline-flex;
  flex: none;
  align-items: center;
}

.announcement-count :deep(.ant-badge-count) {
  background: #c52d44;
  box-shadow: none;
  color: #fff;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
</style>
