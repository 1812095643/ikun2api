import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { refreshNavigation } from '@/utils/navigationEvents'
import {
  ticketAPI,
  ticketError,
  type Ticket,
  type TicketDraft,
  type TicketPage,
  type TicketStatus
} from '@/api/workspace'

export function useTickets(admin: boolean) {
  const app = useAppStore()
  const route = useRoute(),
    router = useRouter(),
    api = ticketAPI(admin)
  const filters = reactive({ page: 1, search: '', status: '', unread_only: false })
  const result = ref<TicketPage | null>(null),
    detail = ref<Ticket | null>(null)
  const loading = ref(false),
    detailLoading = ref(false),
    busy = ref(false),
    detailUnavailable = ref(false),
    creating = ref(false)
  const selected = computed(() => Number(route.params.id) || 0)
  let listRequest: AbortController | null = null,
    detailRequest: AbortController | null = null,
    timer: ReturnType<typeof setInterval> | undefined,
    debounce: ReturnType<typeof setTimeout> | undefined

  async function loadList(quiet = false) {
    if (quiet && listRequest) return
    listRequest?.abort()
    const request = new AbortController()
    listRequest = request
    if (!quiet) loading.value = true
    try {
      const next = await api.list(filters, request.signal)
      if (request.signal.aborted) return
      const lastPage = Math.max(1, Math.ceil(next.total / Math.max(1, next.page_size)))
      if (filters.page > lastPage) {
        filters.page = lastPage
        return
      }
      result.value = next
    } catch (e) {
      if (!quiet && !request.signal.aborted) {
        app.showError(ticketError(e, '暂时无法读取工单列表，请点击「刷新」重试。'))
      }
    } finally {
      if (listRequest === request) {
        listRequest = null
        loading.value = false
      }
    }
  }

  async function loadDetail(quiet = false) {
    if (quiet && detailRequest) return
    detailRequest?.abort()
    const id = selected.value
    if (!id) {
      detailRequest = null
      detail.value = null
      detailLoading.value = false
      detailUnavailable.value = false
      return
    }
    const request = new AbortController()
    detailRequest = request
    if (!quiet && detail.value?.id !== id) {
      detail.value = null
      detailLoading.value = true
    }
    try {
      const next = await api.get(id, request.signal)
      if (request.signal.aborted || id !== selected.value) return
      detail.value = next
      detailUnavailable.value = false
      if (next.unread_count) {
        void api.read(id).then(() => {
          if (id !== selected.value) return
          refreshNavigation()
          void loadList(true)
        }).catch(() => {})
      }
    } catch (e) {
      if (!request.signal.aborted && id === selected.value) {
        detailUnavailable.value = !detail.value
        if (!quiet) app.showError(ticketError(e, '暂时无法读取对话，请点击「重新读取」或「刷新」。'))
      }
    } finally {
      if (detailRequest === request) {
        detailRequest = null
        detailLoading.value = false
      }
    }
  }
  function select(id: number) {
    creating.value = false
    return router.replace(`${admin ? '/admin' : ''}/tickets/${id}`)
  }
  function back() {
    creating.value = false
    return router.replace(`${admin ? '/admin' : ''}/tickets`)
  }
  async function create(draft: TicketDraft) {
    if (busy.value) return false
    busy.value = true
    try {
      const { id } = await api.create(draft)
      creating.value = false
      await select(id)
      await loadList()
      return true
    } catch (e) {
      app.showError(ticketError(e, '工单暂未提交，请稍后重试。'))
      await loadList(true)
      return false
    } finally {
      busy.value = false
    }
  }
  async function reply(draft: TicketDraft) {
    if (!selected.value || busy.value) return false
    busy.value = true
    try {
      await api.reply(selected.value, draft)
      await Promise.all([loadDetail(true), loadList(true)])
      return true
    } catch (e) {
      app.showError(ticketError(e, '暂未确认发送结果，请刷新查看对话。'))
      return false
    } finally {
      busy.value = false
    }
  }
  async function changeStatus(status: TicketStatus) {
    if (!selected.value || busy.value) return
    busy.value = true
    try {
      await api.status(selected.value, status)
      await Promise.all([loadDetail(true), loadList(true)])
    } catch (e) {
      app.showError(ticketError(e, '暂未确认工单状态，请刷新后查看。'))
    } finally {
      busy.value = false
    }
  }
  async function deleteTicket(id: number) {
    if (busy.value) return false
    busy.value = true
    try {
      await api.delete(id)
      if (selected.value === id) await back()
      await loadList()
      return true
    } catch (e) {
      app.showError(ticketError(e, '暂未确认是否已删除工单，请刷新后查看。'))
      return false
    } finally {
      busy.value = false
    }
  }
  async function cleanupEnded() {
    if (busy.value) return null
    busy.value = true
    try {
      const result = await api.cleanup()
      if (selected.value) await back()
      await loadList()
      return result.deleted
    } catch (e) {
      app.showError(ticketError(e, '暂未确认清理结果，请刷新后查看。'))
      return null
    } finally {
      busy.value = false
    }
  }
  watch(
    selected,
    () => {
      creating.value = false
      void loadDetail()
    },
    { immediate: true }
  )
  watch(
    () => [filters.status, filters.page, filters.unread_only],
    () => void loadList()
  )
  watch(
    () => filters.search,
    () => {
      clearTimeout(debounce)
      debounce = setTimeout(() => {
        if (filters.page !== 1) filters.page = 1
        else void loadList()
      }, 250)
    }
  )
  onMounted(() => {
    void loadList()
    timer = setInterval(() => {
      if (document.visibilityState === 'visible' && !busy.value) {
        void loadList(true)
        if (selected.value) void loadDetail(true)
      }
    }, 20000)
  })
  onBeforeUnmount(() => {
    listRequest?.abort()
    detailRequest?.abort()
    clearInterval(timer)
    clearTimeout(debounce)
  })
  return {
    api,
    filters,
    result,
    detail,
    selected,
    loading,
    detailLoading,
    busy,
    detailUnavailable,
    creating,
    loadList,
    loadDetail,
    select,
    back,
    create,
    reply,
    changeStatus,
    deleteTicket,
    cleanupEnded
  }
}
