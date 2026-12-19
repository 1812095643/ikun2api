<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef } from 'vue'
import { useEventListener, useSessionStorage } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { ANNOUNCEMENT_TICKER_LIMIT, useAnnouncementStore } from '@/stores/announcements'
import { onLayoutPageChange } from '@/components/layout/layoutShell'
import type { UserAnnouncement } from '@/types'
import AnnouncementDrawer from './AnnouncementDrawer.vue'
import AnnouncementPopup from './AnnouncementPopup.vue'
import AnnouncementTicker from './AnnouncementTicker.vue'

const props = defineProps<{ userId: number; mobile: boolean }>()
const { t } = useI18n()
const appStore = useAppStore()
const store = useAnnouncementStore()
const latest = computed(() => store.timeline.slice(0, ANNOUNCEMENT_TICKER_LIMIT))
const dismissed = useSessionStorage(`ikun:announcement-banner:${props.userId}`, '')
const latestIds = computed(() => latest.value.map(item => item.id).join(','))
const tickerVisible = computed(() => !!latestIds.value && dismissed.value !== latestIds.value)
const drawerOpen = shallowRef(false)
const targetId = shallowRef<number>()
const reading = shallowRef<UserAnnouncement | null>(null)
const detailActive = shallowRef(false)
const marking = shallowRef(false)
const drawer = useTemplateRef('drawer')
let drawerTrigger: HTMLElement | null = null
let readingTrigger: HTMLElement | null = null

function visibleBell() {
  if (!props.mobile) return document.querySelector<HTMLElement>('.ikun-topbar [data-tour="header-announcements"]')
  const selector = appStore.mobileOpen ? '.ikun-mobile-nav [data-tour="header-announcements"]' : '.ikun-mobile-menu-trigger'
  return document.querySelector<HTMLElement>(selector)
}

function activeTrigger() {
  const active = document.activeElement
  return active instanceof HTMLElement && active !== document.body ? active : null
}

function restoreFocus(trigger: HTMLElement | null) {
  const target = trigger?.isConnected && trigger.getClientRects().length ? trigger : visibleBell()
  target?.focus({ preventScroll: true })
}

function openDrawer(id?: number) {
  if (!drawerOpen.value) drawerTrigger = activeTrigger()
  targetId.value = id
  drawerOpen.value = true
  if (id === undefined) void store.fetchAnnouncements(true)
}

function closeDrawer() {
  drawerOpen.value = false
  targetId.value = undefined
}

function afterDrawerClose() {
  restoreFocus(drawerTrigger)
  drawerTrigger = null
}

function readAnnouncement(item: UserAnnouncement) {
  readingTrigger = activeTrigger()
  reading.value = item
  detailActive.value = true
  if (!item.read_at) void store.markAsRead(item.id)
}

async function afterReading() {
  if (reading.value) return
  detailActive.value = false
  await nextTick()
  if (reading.value) return
  if (drawerOpen.value && !readingTrigger?.isConnected) {
    drawer.value?.focus()
  } else {
    restoreFocus(readingTrigger)
  }
  readingTrigger = null
}

function handleOpenRequest(event: Event) {
  const id = (event as CustomEvent<unknown>).detail
  const item = typeof id === 'number' ? store.announcements.find(notice => notice.id === id) : undefined
  if (item) readAnnouncement(item)
  else openDrawer()
}

async function dismissTicker() {
  dismissed.value = latestIds.value
  await nextTick()
  restoreFocus(null)
}

async function markAll() {
  if (marking.value) return
  marking.value = true
  try {
    await store.markAllAsRead()
    appStore.showSuccess(t('announcements.allMarkedAsRead'))
  } catch {
    appStore.showError(t('announcements.markAllRetry'))
  } finally {
    marking.value = false
  }
}

onLayoutPageChange(() => {
  reading.value = null
  closeDrawer()
})
useEventListener(window, 'ikun-open-announcements', handleOpenRequest)
useEventListener(window, 'ikun-tour-close-announcements', closeDrawer)
</script>

<template>
  <AnnouncementTicker v-if="tickerVisible && !mobile" :items="latest"
    :paused="drawerOpen || detailActive || !!store.currentPopup || (mobile && appStore.mobileOpen)"
    @open="openDrawer" @dismiss="dismissTicker" />
  <AnnouncementDrawer ref="drawer" :open="drawerOpen" :items="store.timeline" :unread-count="store.unreadCount"
    :loading="store.loading" :marking="marking" :target-id="targetId" :reading-detail="detailActive || !!store.currentPopup"
    @select="readAnnouncement" @close="closeDrawer" @closed="afterDrawerClose" @mark-all="markAll" />
  <AnnouncementPopup :suspended="detailActive" />
  <AnnouncementPopup mode="detail" :announcement="reading" @close="reading = null" @closed="afterReading" />
</template>
