import { computed, onBeforeUnmount, shallowRef, watch, type InjectionKey, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { apiClient } from '@/api/client'
import {
  isVendorIncidentActive, VENDOR_STATUS_CATALOG, type VendorStatusSnapshot,
} from '@/api/vendorStatusCatalog'

const REFRESH_INTERVAL_MS = 120_000
const FOLLOW_UP_INTERVAL_MS = 2_000
const MAX_FOLLOW_UPS = 4

export const OFFICIAL_VENDOR_STATUS: InjectionKey<ReturnType<typeof useOfficialVendorStatus>> =
  Symbol('official-vendor-status')

export function useOfficialVendorStatus(enabled: Readonly<Ref<boolean>>) {
  const snapshot = shallowRef<VendorStatusSnapshot | null>(null)
  const refreshing = shallowRef(false)
  const requestFailed = shallowRef(false)
  let request: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let nextCheckAt = 0
  let followUps = 0

  const vendors = computed(() => snapshot.value?.vendors ?? VENDOR_STATUS_CATALOG)
  const unconfirmed = computed(() => Boolean(snapshot.value?.stale || requestFailed.value))
  // 上次缓存、状态待确认和计划维护都不计入顶栏的当前故障。
  const incidents = computed(() => unconfirmed.value ? [] : vendors.value.filter(vendor =>
    !vendor.stale && vendor.probe_mode !== 'link_only' && isVendorIncidentActive(vendor.status),
  ))

  function scheduleCheck() {
    clearTimeout(timer)
    if (!enabled.value || document.hidden) return
    timer = setTimeout(() => void refresh(), Math.max(0, nextCheckAt - Date.now()))
  }

  async function refresh(force = false) {
    if (!enabled.value || request) return
    clearTimeout(timer)
    const controller = new AbortController()
    request = controller
    refreshing.value = true
    try {
      const { data } = await apiClient.get<VendorStatusSnapshot>('/vendor-status', {
        params: force ? { refresh: 1 } : undefined,
        signal: controller.signal,
        timeout: 10000,
      })
      if (controller.signal.aborted) return
      snapshot.value = data
      requestFailed.value = false
      followUps = data.refreshing && followUps < MAX_FOLLOW_UPS ? followUps + 1 : 0
    } catch {
      if (controller.signal.aborted) return
      requestFailed.value = true
      followUps = 0
    } finally {
      if (request === controller) {
        request = undefined
        refreshing.value = followUps > 0
        nextCheckAt = Date.now() + (followUps ? FOLLOW_UP_INTERVAL_MS : REFRESH_INTERVAL_MS)
        scheduleCheck()
      }
    }
  }

  function ensureCurrent() {
    if ((!snapshot.value || unconfirmed.value || Date.now() >= nextCheckAt) && !refreshing.value) {
      void refresh()
    }
  }

  function stop() {
    clearTimeout(timer)
    request?.abort()
    request = undefined
  }

  watch(enabled, active => {
    if (active) {
      scheduleCheck()
      return
    }
    stop()
    nextCheckAt = 0
    followUps = 0
    snapshot.value = null
    requestFailed.value = false
    refreshing.value = false
  }, { immediate: true })
  useEventListener(document, 'visibilitychange', scheduleCheck)
  onBeforeUnmount(stop)

  return { snapshot, vendors, unconfirmed, incidents, refreshing, refresh, ensureCurrent }
}
