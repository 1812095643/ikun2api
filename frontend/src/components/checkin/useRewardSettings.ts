import { computed, onMounted, reactive, shallowRef } from 'vue'
import { workspaceError } from '@/api/workspace'

export function useRewardSettings<T extends object>(
  initial: T,
  loadSettings: () => Promise<T>,
  saveSettings: (value: T) => Promise<T>,
  successText: string,
  validate: (value: T) => string,
) {
  const form = reactive({ ...initial })
  const saved = shallowRef<T>()
  const loading = shallowRef(true)
  const saving = shallowRef(false)
  const error = shallowRef('')
  const message = shallowRef('')
  const dirty = computed(() => !!saved.value && JSON.stringify(form) !== JSON.stringify(saved.value))
  const notice = computed(() => dirty.value ? '' : message.value)

  function receive(value: T) {
    // 按表单字段写入，快照与编辑值分离，也不把接口新增的只读字段提交回去。
    const next = { ...initial }
    for (const key of Object.keys(initial) as (keyof T)[]) next[key] = value[key]
    saved.value = next
    Object.assign(form, next)
  }

  async function load() {
    loading.value = true
    error.value = ''
    try {
      receive(await loadSettings())
    } catch (e) {
      error.value = workspaceError(e)
    } finally {
      loading.value = false
    }
  }

  async function save() {
    if (loading.value || saving.value || !dirty.value) return
    const input = { ...form } as T
    message.value = ''
    error.value = validate(input)
    if (error.value) return
    saving.value = true
    try {
      receive(await saveSettings(input))
      message.value = successText
    } catch (e) {
      error.value = workspaceError(e)
    } finally {
      saving.value = false
    }
  }

  function reset() {
    if (!saved.value || saving.value) return
    Object.assign(form, saved.value)
    error.value = ''
    message.value = ''
  }

  onMounted(load)
  return { form, saved, loading, saving, dirty, error, notice, load, save, reset }
}

export function validRewardAmount(value: string, places: 2 | 8, min: number, max: number) {
  const pattern = places === 2 ? /^\d{1,7}(\.\d{1,2})?$/ : /^\d{1,7}(\.\d{1,8})?$/
  return pattern.test(value) && Number(value) >= min && Number(value) <= max
}
