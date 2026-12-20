import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { lotteryAPI, type LotteryActivity, type LotterySpec } from '@/api/lottery'
import { workspaceError } from '@/api/workspace'
import { useNavigationStore } from '@/stores/navigation'

export function useLotteryAdmin() {
  const items = ref<LotteryActivity[]>([])
  const total = shallowRef(0), page = shallowRef(1), filter = shallowRef('')
  const loading = shallowRef(false), detailLoading = shallowRef(false), busy = shallowRef(false)
  const listError = shallowRef(''), error = shallowRef(''), message = shallowRef('')
  const editorOpen = shallowRef(false)
  const editing = shallowRef<LotteryActivity | null>(null), selected = shallowRef<LotteryActivity | null>(null)
  const detailId = shallowRef<number | null>(null)
  const now = shallowRef(Date.now())
  let alive = true, listRevision = 0, detailRevision = 0
  let lastSavedDraft: { id: number; revision: string } | undefined
  let clockOffset = 0
  let timer: ReturnType<typeof setInterval> | undefined

  function updateClock() {
    now.value = Date.now() + clockOffset
  }

  async function load() {
    const revision = ++listRevision
    loading.value = true
    listError.value = ''
    try {
      const data = await lotteryAPI.list(true, page.value, filter.value)
      if (!alive || revision !== listRevision) return
      const lastPage = Math.max(1, Math.ceil(data.total / 12))
      if (page.value > lastPage) {
        page.value = lastPage
        await load()
        return
      }
      items.value = data.items
      total.value = data.total
      const serverTime = Date.parse(data.server_time)
      if (Number.isFinite(serverTime)) clockOffset = serverTime - Date.now()
      updateClock()
      void useNavigationStore().viewed('/admin/lottery', data.items.map(item => `${item.status}:${item.id}`))
    } catch (e) {
      if (alive && revision === listRevision) listError.value = workspaceError(e)
    } finally {
      if (alive && revision === listRevision) loading.value = false
    }
  }

  function closeDetail() {
    if (busy.value) return
    detailRevision++
    detailId.value = null
    selected.value = null
    detailLoading.value = false
    error.value = ''
  }

  function create() {
    if (busy.value || detailLoading.value) return
    closeDetail()
    editing.value = null
    lastSavedDraft = undefined
    editorOpen.value = true
    message.value = ''
  }

  async function edit(item: LotteryActivity) {
    if (busy.value || detailLoading.value) return
    const revision = ++detailRevision
    detailLoading.value = true
    error.value = ''
    try {
      const latest = await lotteryAPI.detail(item.id, true)
      if (!alive || revision !== detailRevision) return
      if (latest.status !== 'draft' && latest.status !== 'open') {
        selected.value = latest
        detailId.value = latest.id
        error.value = '活动已开奖或取消，不能修改规则。'
        void load()
        return
      }
      // 从详情进入时保留当前活动编号，关闭编辑后回到该活动，而不是退回列表。
      selected.value = null
      editing.value = latest
      lastSavedDraft = undefined
      editorOpen.value = true
      message.value = ''
    } catch (e) {
      if (alive && revision === detailRevision) error.value = workspaceError(e)
    } finally {
      if (alive && revision === detailRevision) detailLoading.value = false
    }
  }

  async function readDetail(id: number) {
    const revision = ++detailRevision
    if (detailId.value !== id) selected.value = null
    detailId.value = id
    detailLoading.value = true
    error.value = ''
    try {
      const item = await lotteryAPI.detail(id, true)
      if (alive && revision === detailRevision) selected.value = item
    } catch (e) {
      if (alive && revision === detailRevision) error.value = workspaceError(e)
    } finally {
      if (alive && revision === detailRevision) detailLoading.value = false
    }
  }

  async function detail(id: number) {
    if (!busy.value && !editorOpen.value) await readDetail(id)
  }

  async function closeEditor() {
    if (busy.value) return
    editorOpen.value = false
    error.value = ''
    if (detailId.value) await readDetail(detailId.value)
  }

  async function save(spec: LotterySpec, publish: boolean) {
    if (busy.value) return
    busy.value = true
    error.value = ''
    const updating = editing.value?.status === 'open'
    let saved = false
    try {
      const data = await lotteryAPI.save(spec, lastSavedDraft?.id ?? editing.value?.id, lastSavedDraft?.revision ?? editing.value?.revision)
      saved = true
      // 保存成功而发布请求未确认时，保留草稿编号和版本；再次提交不能创建第二场。
      if (publish && !updating) {
        lastSavedDraft = data
        await lotteryAPI.publish(data.id)
      }
      if (!alive) return
      editorOpen.value = false
      message.value = updating ? '活动已更新' : publish ? '活动已发布' : '草稿已保存'
      await Promise.all([load(), detailId.value ? readDetail(data.id) : Promise.resolve()])
    } catch (e) {
      if (!alive) return
      error.value = saved && publish ? `草稿已保存，发布尚未确认。${workspaceError(e)}` : workspaceError(e)
      if (saved && publish) void load()
    } finally {
      if (alive) busy.value = false
    }
  }

  async function transition(action: 'publish' | 'cancel') {
    if (!selected.value || busy.value || detailLoading.value) return
    const { id } = selected.value
    busy.value = true
    error.value = ''
    try {
      await lotteryAPI[action](id)
      if (!alive) return
      message.value = action === 'publish' ? '活动已发布' : '活动已取消'
      await Promise.all([readDetail(id), load()])
    } catch (e) {
      if (alive) error.value = workspaceError(e)
    } finally {
      if (alive) busy.value = false
    }
  }

  onMounted(() => { void load(); timer = setInterval(updateClock, 15000) })
  onBeforeUnmount(() => { alive = false; listRevision++; detailRevision++; clearInterval(timer) })
  return {
    items, total, page, filter, loading, listError, detailLoading, detailId, busy, error,
    editorOpen, editing, selected, message, now, load, create, edit, detail, closeDetail, closeEditor, save, transition,
  }
}
