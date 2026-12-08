<script setup lang="ts">
import { computed } from 'vue'
import { BellOutlined, RightOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatDate } from '@/utils/format'

const { t, locale } = useI18n()
const store = useAnnouncementStore()
const latestAnnouncements = computed(() => store.announcements
  .map(item => ({ item, date: item.starts_at || item.created_at }))
  .sort((a, b) => (Date.parse(b.date) || 0) - (Date.parse(a.date) || 0) || b.item.id - a.item.id)
  .slice(0, 6))

function openAnnouncements(id?: number) {
  window.dispatchEvent(new CustomEvent('ikun-open-announcements', { detail: id }))
}
</script>

<template>
  <section class="dash-panel dash-announcements" aria-labelledby="dashboard-announcements-heading" :aria-busy="store.loading">
    <div class="dash-panel-head">
      <h3 id="dashboard-announcements-heading" class="dash-community-title">
        <BellOutlined aria-hidden="true" />{{ t('dashboard.latestAnnouncements') }}
      </h3>
      <button type="button" class="dash-inline-action" aria-haspopup="dialog" @click="openAnnouncements()">
        {{ t('announcements.timeline.all') }}<RightOutlined aria-hidden="true" />
      </button>
    </div>
    <ol v-if="latestAnnouncements.length" class="dash-announcement-list">
      <li v-for="{ item, date } in latestAnnouncements" :key="item.id">
        <button type="button" class="dash-announcement-entry" aria-haspopup="dialog" :title="item.title" @click="openAnnouncements(item.id)">
          <span class="dash-announcement-title" :class="{ 'is-unread': !item.read_at }">
            <span v-if="!item.read_at" class="sr-only">{{ t('announcements.unread') }} </span>
            {{ item.title }}
          </span>
          <time :datetime="date">{{ formatDate(date, { month: '2-digit', day: '2-digit' }, locale) }}</time>
          <RightOutlined aria-hidden="true" />
        </button>
      </li>
    </ol>
    <div v-else-if="store.loading" class="dash-empty"><LoadingSpinner /></div>
    <p v-else class="dash-announcement-empty" role="status">{{ t('announcements.empty') }}</p>
  </section>
</template>
