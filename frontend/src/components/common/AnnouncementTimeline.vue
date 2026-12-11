<script setup lang="ts">
import { computed } from 'vue'
import { RightOutlined } from '@ant-design/icons-vue'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSkeleton from 'ant-design-vue/es/skeleton'
import AntTimeline, { TimelineItem } from 'ant-design-vue/es/timeline'
import { useI18n } from 'vue-i18n'
import { announcementPreview } from '@/utils/announcementContent'
import type { UserAnnouncement } from '@/types'

const props = defineProps<{
  items: UserAnnouncement[]
  loading: boolean
  emptyLabel: string
  highlightedId?: number | null
}>()
const emit = defineEmits<{ open: [item: UserAnnouncement] }>()
const { t, locale } = useI18n()

interface TimelineEntry {
  item: UserAnnouncement
  date: string
  day: string
  time: string
  preview: string
}

const months = computed(() => {
  const monthFormat = new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: 'long' })
  const dayFormat = new Intl.DateTimeFormat(locale.value, { day: 'numeric' })
  const timeFormat = new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
  const groups = new Map<string, TimelineEntry[]>()
  for (const item of props.items) {
    const date = item.starts_at || item.created_at
    const timestamp = Date.parse(date)
    const valid = Number.isFinite(timestamp)
    const month = valid ? monthFormat.format(timestamp) : '—'
    const entries = groups.get(month) ?? []
    entries.push({
      item,
      date,
      day: valid ? dayFormat.format(timestamp) : '—',
      time: valid ? timeFormat.format(timestamp) : '',
      preview: announcementPreview(item.content),
    })
    groups.set(month, entries)
  }
  return [...groups.entries()]
})
</script>

<template>
  <div v-if="loading && !items.length" class="timeline-skeleton" role="status" :aria-label="t('common.loading')">
    <AntSkeleton v-for="index in 3" :key="index" active :paragraph="{ rows: 1 }" />
  </div>
  <div v-else-if="months.length">
    <section v-for="[month, entries] in months" :key="month" class="timeline-period">
      <h3 class="timeline-month">{{ month }}</h3>
      <AntTimeline class="announcement-timeline" role="list">
        <TimelineItem v-for="{ item, date, day, time, preview } in entries" :key="item.id"
          :class="{ 'is-unread': !item.read_at }">
          <template #label>
            <time class="timeline-date" :datetime="date"><strong>{{ day }}</strong><span>{{ time }}</span></time>
          </template>
          <template #dot><span class="timeline-dot" aria-hidden="true" /></template>
          <button type="button" class="timeline-entry" :class="{ 'is-highlighted': item.id === highlightedId }"
            :data-announcement-id="item.id" aria-haspopup="dialog" @click="emit('open', item)">
            <span class="timeline-copy">
              <span class="timeline-title">
                <strong>{{ item.title }}</strong>
                <span v-if="!item.read_at" class="timeline-unread">{{ t('announcements.unread') }}</span>
              </span>
              <span v-if="preview" class="timeline-preview">{{ preview }}</span>
            </span>
            <RightOutlined class="timeline-arrow" aria-hidden="true" />
          </button>
        </TimelineItem>
      </AntTimeline>
    </section>
  </div>
  <AntEmpty v-else class="timeline-empty" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE"
    :description="emptyLabel" />
</template>

<style scoped>
.timeline-period + .timeline-period { margin-top: 20px; }
.timeline-month {
  margin: 0 0 10px;
  color: var(--ikun-muted);
  font-size: 13px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.announcement-timeline {
  --timeline-label-width: 45px;
  --timeline-axis: 55px;
  --timeline-card-start: 67px;
}
.announcement-timeline :deep(.ant-timeline-item) { padding-block-end: 8px; }
.announcement-timeline :deep(.ant-timeline-item-last) { padding-block-end: 0; }
.announcement-timeline :deep(.ant-timeline-item .ant-timeline-item-label) {
  inset-block-start: 9px;
  inset-inline-start: 0;
  width: var(--timeline-label-width);
  text-align: start;
}
.announcement-timeline :deep(.ant-timeline-item .ant-timeline-item-content) {
  inset-block-start: 0;
  min-height: 0;
  margin-inline-start: var(--timeline-card-start);
}
.announcement-timeline :deep(.ant-timeline-item .ant-timeline-item-tail) {
  inset-block-start: 17px;
  inset-inline-start: var(--timeline-axis);
  height: 100%;
  border-inline-start: 1px solid var(--ikun-line);
}
.announcement-timeline :deep(.ant-timeline-item .ant-timeline-item-head-custom) {
  inset-block-start: 18px;
  inset-inline-start: calc(var(--timeline-axis) + .5px);
  margin: 0;
  padding: 3px 0;
  background: var(--ikun-panel);
}
.timeline-date {
  display: grid;
  gap: 1px;
  color: var(--ikun-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  line-height: 1.45;
}
.timeline-date strong { color: var(--ikun-text); font-size: 13px; font-weight: 600; }
.timeline-dot {
  display: block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: color-mix(in srgb, var(--ikun-muted) 48%, var(--ikun-panel));
}
.is-unread .timeline-dot { background: var(--ikun-accent); }
.timeline-entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 54px;
  padding: 9px 12px;
  border: 0;
  border-radius: var(--ikun-radius);
  background: transparent;
  color: var(--ikun-text);
  text-align: start;
  transition: background-color var(--ikun-color-duration);
}
.is-unread .timeline-entry { background: color-mix(in srgb, var(--ikun-accent) 4%, var(--ikun-panel)); }
.timeline-entry:hover { background: color-mix(in srgb, var(--ikun-accent) 7%, var(--ikun-panel)); }
.timeline-entry:focus-visible {
  outline: none;
  background: color-mix(in srgb, var(--ikun-accent) 12%, var(--ikun-panel));
}
.timeline-entry:focus-visible .timeline-title strong {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.timeline-copy { display: grid; min-width: 0; gap: 3px; }
.timeline-title { display: flex; flex-wrap: wrap; align-items: center; gap: 3px 8px; }
.timeline-title strong { font-size: 14px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.timeline-unread {
  border-radius: 4px;
  padding-inline: 5px;
  color: var(--ikun-accent);
  background: color-mix(in srgb, var(--ikun-accent) 10%, var(--ikun-panel));
  font-size: 11px;
  font-weight: 600;
  line-height: 17px;
}
.timeline-preview {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
  color: var(--ikun-muted);
  font-size: 13px;
  line-height: 1.5;
}
.timeline-arrow { display: flex; color: var(--ikun-muted); font-size: 10px; }
.timeline-entry:hover .timeline-arrow { color: var(--ikun-accent); }
.timeline-skeleton { display: grid; gap: 14px; padding-block: 6px; }
.timeline-empty { padding-block: 27px; color: var(--ikun-muted); }
.timeline-entry.is-highlighted {
  background: color-mix(in srgb, var(--ikun-accent) 10%, var(--ikun-panel));
}
@media (prefers-reduced-motion: no-preference) {
  .timeline-entry.is-highlighted { animation: announce-target 780ms ease-in-out 2; }
}
@keyframes announce-target {
  50% { background: color-mix(in srgb, var(--ikun-accent) 20%, var(--ikun-panel)); }
}
@media (max-width: 480px) {
  .announcement-timeline {
    --timeline-label-width: 37px;
    --timeline-axis: 40px;
    --timeline-card-start: 51px;
  }
}
</style>
