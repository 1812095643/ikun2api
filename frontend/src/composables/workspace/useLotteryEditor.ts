import { onBeforeUnmount, ref, watch } from 'vue'
import { lotteryAPI, type LotteryActivity, type LotteryPreview, type LotterySpec } from '@/api/lottery'
import { workspaceError } from '@/api/workspace'

type LotteryForm = Omit<LotterySpec, 'capacity'> & { capacity: number | null }

function inputTime(value: string) {
  return new Date(new Date(value).getTime() + 8 * 3600000).toISOString().slice(0, 16)
}

function initialSpec(activity: LotteryActivity | null): LotteryForm {
  if (activity) {
    const spec = JSON.parse(JSON.stringify(activity.spec)) as LotterySpec
    return { ...spec, start_at: inputTime(spec.start_at), draw_at: spec.draw_at ? inputTime(spec.draw_at) : null }
  }
  const start = new Date()
  return {
    title: '', description: '', business_date: inputTime(start.toISOString()).slice(0, 10),
    match: 'all', conditions: [],
    prizes: [{ key: 'first', amount: '10', count: 1 }, { key: 'consolation', amount: '1', count: 5 }],
    draw_mode: 'time', capacity: 0, start_at: inputTime(start.toISOString()),
    draw_at: inputTime(new Date(start.getTime() + 24 * 3600000).toISOString()),
  }
}

export function useLotteryEditor(activity: LotteryActivity | null, isBusy: () => boolean) {
  const form = ref(initialSpec(activity))
  const formElement = ref<HTMLFormElement | null>(null)
  const preview = ref<LotteryPreview | null>(null)
  const previewBusy = ref(false)
  const validationError = ref('')
  let formRevision = 0
  let alive = true

  watch(form, () => {
    formRevision++
    preview.value = null
    validationError.value = ''
  }, { deep: true, flush: 'sync' })

  function submission(publish = false): LotterySpec | null {
    if (isBusy() || previewBusy.value || (publish && !preview.value)) return null
    validationError.value = ''
    if (!formElement.value?.reportValidity()) return null
    const { title, draw_mode, capacity, start_at, draw_at, prizes } = form.value
    if (!title.trim()) validationError.value = '请填写活动名称。'
    else if (!prizes.length) validationError.value = '请至少启用一个奖项。'
    else if (capacity && prizes.reduce((sum, prize) => sum + prize.count, 0) > capacity) {
      validationError.value = '中奖名额不能多于报名人数上限。'
    }
    if (validationError.value) return null
    // 未修改的时间保留原始秒数，避免在调整已报名活动时改变报名开始时间。
    const start = activity && start_at === inputTime(activity.spec.start_at) ? Date.parse(activity.spec.start_at) : Date.parse(`${start_at}+08:00`)
    const draw = draw_mode === 'full' || !draw_at ? null
      : activity?.spec.draw_at && draw_at === inputTime(activity.spec.draw_at) ? Date.parse(activity.spec.draw_at) : Date.parse(`${draw_at}+08:00`)
    if (!Number.isFinite(start) || (draw_mode !== 'full' && (draw === null || !Number.isFinite(draw) || draw <= start))) {
      validationError.value = '请检查报名时间，定时开奖须晚于报名开始。'
      return null
    }
    return { ...form.value, title: title.trim(), capacity: Number(capacity),
      start_at: activity && start_at === inputTime(activity.spec.start_at) ? activity.spec.start_at : new Date(start).toISOString(),
      draw_at: draw === null ? null : activity?.spec.draw_at && draw_at === inputTime(activity.spec.draw_at) ? activity.spec.draw_at : new Date(draw).toISOString(),
    }
  }

  async function check() {
    const spec = submission()
    if (!spec) return false
    previewBusy.value = true
    preview.value = null
    const requestRevision = formRevision
    try {
      const result = await lotteryAPI.preview(spec)
      // 只展示当前规则的预览，不能用已改动规则的核验结果发布活动。
      if (!alive || requestRevision !== formRevision) return false
      preview.value = result
      return true
    } catch (e) {
      if (alive && requestRevision === formRevision) validationError.value = workspaceError(e)
      return false
    } finally {
      if (alive) previewBusy.value = false
    }
  }

  onBeforeUnmount(() => { alive = false })
  return { form, formElement, preview, previewBusy, validationError, check, submission }
}
