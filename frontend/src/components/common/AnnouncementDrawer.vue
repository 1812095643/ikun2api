<script setup lang="ts">
import { computed, nextTick, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { CheckOutlined, CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSegmented from 'ant-design-vue/es/segmented'
import { useI18n } from 'vue-i18n'
import type { UserAnnouncement } from '@/types'
import AnnouncementTimeline from './AnnouncementTimeline.vue'

const props = defineProps<{
  open: boolean
  items: UserAnnouncement[]
  unreadCount: number
  loading: boolean
  marking: boolean
  targetId?: number
  readingDetail: boolean
}>()
const emit = defineEmits<{ close: []; closed: []; select: [item: UserAnnouncement]; markAll: [] }>()
const { t } = useI18n()
const headingId = useId()
const panel = useTemplateRef<HTMLElement>('panel')
const scrollArea = useTemplateRef<HTMLElement>('scrollArea')
const filter = shallowRef<'all' | 'unread'>('all')
const entered = shallowRef(false)
const highlightedId = shallowRef<number>()
const options = computed(() => [
  { value: 'all', label: t('common.all') },
  { value: 'unread', label: `${t('announcements.unread')} ${props.unreadCount}` },
])
const items = computed(() => filter.value === 'unread' ? props.items.filter(item => !item.read_at) : props.items)

watch(() => props.open, open => {
  if (open) filter.value = 'all'
  else entered.value = false
})

watch([entered, () => props.targetId], async ([open, id], _, onCleanup) => {
  if (!open || id === undefined) return
  let cancelled = false
  let timeout: ReturnType<typeof setTimeout> | undefined
  onCleanup(() => {
    cancelled = true
    clearTimeout(timeout)
    highlightedId.value = undefined
  })
  filter.value = 'all'
  await nextTick()
  if (cancelled) return
  const target = scrollArea.value?.querySelector<HTMLButtonElement>(`[data-announcement-id="${id}"]`)
  if (!target) return
  target.scrollIntoView({ block: 'nearest' })
  target.focus({ preventScroll: true })
  highlightedId.value = id
  timeout = setTimeout(() => { highlightedId.value = undefined }, 1850)
})

function focus() {
  panel.value?.focus({ preventScroll: true })
}

function afterOpenChange(open: boolean) {
  if (open && props.open) {
    entered.value = true
    focus()
  } else if (!open && !props.open) {
    emit('closed')
  }
}

function containTab(event: KeyboardEvent) {
  const focusable = [...(panel.value?.querySelectorAll<HTMLElement>(
    'button:not(:disabled), input:not(:disabled)',
  ) ?? [])].filter(element => element.tabIndex >= 0 && element.getClientRects().length)
  const first = focusable[0]
  const last = focusable.at(-1)
  const active = document.activeElement
  if (event.shiftKey ? active === first || active === panel.value : active === last) {
    event.preventDefault()
    const target = event.shiftKey ? last : first
    target?.focus()
  }
}
defineExpose({ focus })
</script>

<template>
  <AntDrawer :open="open" placement="right" width="min(560px, 100vw)" :root-style="{ zIndex: 1200 }"
    :closable="false" :autofocus="false" destroy-on-close :body-style="{ padding: 0, overflow: 'hidden' }"
    root-class-name="ikun-announcement-drawer" @close="emit('close')" @after-open-change="afterOpenChange">
    <div ref="panel" class="announcement-panel" role="dialog" aria-modal="true" :aria-labelledby="headingId"
      :inert="readingDetail" tabindex="-1" @keydown.tab="containTab">
      <header class="announcement-panel-header">
        <h2 :id="headingId">{{ t('announcements.title') }}</h2>
        <AntButton type="text" class="announcement-close" :aria-label="t('common.close')" @click="emit('close')">
          <template #icon><CloseOutlined /></template>
        </AntButton>
      </header>
      <div class="announcement-panel-tools">
        <AntSegmented v-model:value="filter" :options="options" :aria-label="t('announcements.timeline.filter')" />
        <AntButton type="text" class="announcement-mark-all" :loading="marking"
          :disabled="!unreadCount || (loading && !marking)" @click="emit('markAll')">
          <template #icon><CheckOutlined /></template>{{ t('announcements.markAllRead') }}
        </AntButton>
      </div>
      <div ref="scrollArea" class="announcement-panel-scroll" :data-tour="open ? 'announcements-panel' : undefined"
        :aria-busy="loading">
        <AnnouncementTimeline :items="items" :loading="loading && !marking" :highlighted-id="highlightedId"
          :empty-label="t(filter === 'unread' ? 'announcements.emptyUnread' : 'announcements.empty')"
          @open="emit('select', $event)" />
      </div>
    </div>
  </AntDrawer>
</template>

<style scoped>
.announcement-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--ikun-panel);
  color: var(--ikun-text);
  outline: none;
}
.announcement-panel-header, .announcement-panel-tools {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-inline: 20px;
}
.announcement-panel-header { min-height: 58px; }
.announcement-panel-header h2 { margin: 0; font-size: 17px; font-weight: 600; }
.announcement-close.ant-btn { display: grid; width: 36px; height: 36px; padding: 0; place-items: center; }
.announcement-close :deep(.anticon), .announcement-mark-all :deep(.anticon) { display: flex; }
.announcement-panel-tools { min-height: 44px; }
.announcement-mark-all.ant-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding-inline: 8px;
  font-size: 13px;
}
.announcement-mark-all > :deep(span + span) { margin-inline-start: 0; }
.announcement-panel-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  padding: 14px 20px 20px;
  scrollbar-gutter: stable;
}
@media (max-width: 480px) {
  .announcement-panel-header, .announcement-panel-tools, .announcement-panel-scroll { padding-inline: 14px; }
  .announcement-close.ant-btn { width: 44px; height: 44px; }
}
</style>
