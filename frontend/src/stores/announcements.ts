import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { announcementsAPI } from '@/api'
import type { UserAnnouncement } from '@/types'
import { refreshNavigation } from '@/utils/navigationEvents'

const THROTTLE_MS = 20 * 60 * 1000 // 20 minutes
const HISTORY_LIMIT = 20
const MARK_READ_BATCH_SIZE = 20
export const ANNOUNCEMENT_TICKER_LIMIT = 3

function byPublicationDate(items: UserAnnouncement[]) {
  return [...items].sort((a, b) =>
    (Date.parse(b.starts_at || b.created_at) || 0) - (Date.parse(a.starts_at || a.created_at) || 0) || b.id - a.id,
  )
}

export const useAnnouncementStore = defineStore('announcements', () => {
  // State
  const announcements = ref<UserAnnouncement[]>([])
  const loading = ref(false)
  const lastFetchTime = ref(0)
  const popupQueue = ref<UserAnnouncement[]>([])
  const currentPopup = ref<UserAnnouncement | null>(null)

  // Session-scoped dedup set — not reactive, used as plain lookup only
  let shownPopupIds = new Set<number>()
  let fetchGeneration = 0
  let sessionGeneration = 0

  // Getters
  const unreadCount = computed(() =>
    announcements.value.filter((a) => !a.read_at).length
  )
  const timeline = computed(() => {
    const historyIds = new Set(announcements.value.slice(0, HISTORY_LIMIT).map(item => item.id))
    // 时间线保留所有未读公告、常用历史和跑马灯需要的最新公告。
    return byPublicationDate(announcements.value).filter((item, index) =>
      !item.read_at || historyIds.has(item.id) || index < ANNOUNCEMENT_TICKER_LIMIT
    )
  })

  // Actions
  async function fetchAnnouncements(force = false) {
    const now = Date.now()
    if (!force && lastFetchTime.value > 0 && now - lastFetchTime.value < THROTTLE_MS) {
      return
    }

    // Set immediately to prevent concurrent duplicate requests
    lastFetchTime.value = now
    const generation = ++fetchGeneration

    try {
      loading.value = true
      const all = await announcementsAPI.list(false)
      if (generation !== fetchGeneration) return
      // 刷新的响应可能早于已读写入生成，保留当前会话中已确认的已读状态。
      const readTimes = new Map(announcements.value.map(item => [item.id, item.read_at]))
      announcements.value = all.map(item => {
        const readAt = readTimes.get(item.id)
        return readAt && !item.read_at ? { ...item, read_at: readAt } : item
      })
      enqueueNewPopups()
    } catch (err: any) {
      if (generation !== fetchGeneration) return
      // Revert throttle timestamp on failure so retry is allowed
      lastFetchTime.value = 0
      console.error('Failed to fetch announcements:', err)
    } finally {
      if (generation === fetchGeneration) loading.value = false
    }
  }

  function enqueueNewPopups() {
    const newPopups = announcements.value.slice(0, HISTORY_LIMIT).filter(
      (a) => a.notify_mode === 'popup' && !a.read_at && !shownPopupIds.has(a.id)
    )
    if (newPopups.length === 0) return

    for (const p of newPopups) {
      if (!popupQueue.value.some((q) => q.id === p.id)) {
        popupQueue.value.push(p)
      }
    }

    if (!currentPopup.value) {
      showNextPopup()
    }
  }

  function showNextPopup() {
    if (popupQueue.value.length === 0) {
      currentPopup.value = null
      return
    }
    currentPopup.value = popupQueue.value.shift()!
    shownPopupIds.add(currentPopup.value.id)
  }

  async function dismissPopup() {
    if (!currentPopup.value) return
    const id = currentPopup.value.id
    currentPopup.value = null

    // Mark as read (fire-and-forget, UI already updated)
    markAsRead(id)

    // Show next popup after a short delay
    if (popupQueue.value.length > 0) {
      setTimeout(() => showNextPopup(), 300)
    }
  }

  async function writeRead(id: number, session: number) {
    await announcementsAPI.markRead(id)
    if (session !== sessionGeneration) return
    // 刷新公告可能替换列表，按 ID 更新当前那条记录。
    const notice = announcements.value.find(item => item.id === id)
    if (notice) notice.read_at ??= new Date().toISOString()
  }

  async function markAsRead(id: number) {
    const session = sessionGeneration
    try {
      await writeRead(id, session)
      if (session === sessionGeneration) refreshNavigation()
    } catch (err: any) {
      console.error('Failed to mark announcement as read:', err)
    }
  }

  async function markAllAsRead() {
    const unread = announcements.value.filter(item => !item.read_at)
    if (unread.length === 0) return
    const session = sessionGeneration

    try {
      loading.value = true
      let failure: PromiseRejectedResult | undefined
      for (let offset = 0; offset < unread.length; offset += MARK_READ_BATCH_SIZE) {
        const batch = unread.slice(offset, offset + MARK_READ_BATCH_SIZE)
        const results = await Promise.allSettled(batch.map(item => writeRead(item.id, session)))
        if (session !== sessionGeneration) return
        failure ??= results.find((result) => result.status === 'rejected')
      }
      refreshNavigation()
      if (failure) throw failure.reason
    } catch (err: any) {
      console.error('Failed to mark all as read:', err)
      throw err
    } finally {
      if (session === sessionGeneration) loading.value = false
    }
  }

  function reset() {
    fetchGeneration++
    sessionGeneration++
    announcements.value = []
    lastFetchTime.value = 0
    shownPopupIds = new Set()
    popupQueue.value = []
    currentPopup.value = null
    loading.value = false
  }

  return {
    // State
    announcements,
    loading,
    currentPopup,
    // Getters
    unreadCount,
    timeline,
    // Actions
    fetchAnnouncements,
    dismissPopup,
    markAsRead,
    markAllAsRead,
    reset,
  }
})
