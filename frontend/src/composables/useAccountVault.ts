import { onMounted, shallowRef, ref, watch } from 'vue'
import { accountVaultAPI, type VaultRecord, type VaultEntry } from '@/api/accountVault'
import { useAppStore } from '@/stores/app'
import { useStepUp, isStepUpCancelled } from './useStepUp'

export function useAccountVault() {
 const app = useAppStore(), stepUp = useStepUp()
 const items = ref<VaultRecord[]>([]), selected = ref<Array<string | number>>([])
 const status = shallowRef('')
 const query = shallowRef(''), platform = shallowRef(''), platforms = ref<string[]>([]), page = shallowRef(1), pageSize = shallowRef(20)
 const total = shallowRef(0), loading = shallowRef(false), busy = shallowRef(false), error = shallowRef('')
 let generation = 0
 async function load() {
  const request = ++generation; loading.value = true; error.value = ''
  try {
   const data = await accountVaultAPI.list({ page: page.value, page_size: pageSize.value, query: query.value, platform: platform.value, status: status.value })
   if (request !== generation) return
   items.value = data.items || []; total.value = data.total || 0; selected.value = []
   platforms.value = data.platforms || []
   if (page.value > 1 && (page.value - 1) * pageSize.value >= total.value) page.value = Math.max(1, Math.ceil(total.value / pageSize.value))
  } catch { if (request === generation) error.value = '无法读取资料库，请检查资料库密钥及访问权限。' }
  finally { if (request === generation) loading.value = false }
 }
 async function protect<T>(fn: () => Promise<T>): Promise<T> {
  stepUp.blockedReason.value = ''
  try { return await stepUp.run(fn) }
  catch (e) {
   const { status, message } = e as { status?: number; message?: string }
   if (!isStepUpCancelled(e)) {
    if (stepUp.blockedReason.value) app.showError('请先在个人资料中开启两步验证。')
    else if ((status === 400 || status === 409) && message) app.showError(message)
    else app.showError('操作未完成，请检查权限或刷新后重试。')
   }
   throw e
  }
 }
 async function read(id: string, field: string) { return (await protect(() => accountVaultAPI.reveal(id, field))).value ?? '' }
 async function save(id: string | null, entry: VaultEntry) {
  busy.value = true
  try { if (id) await protect(() => accountVaultAPI.update(id, entry)); else {
    const result = await protect(() => accountVaultAPI.import(crypto.randomUUID(), [entry]))
    if (result.skipped) { app.showWarning('同平台已有这条资料，请从列表编辑或使用导入补全。'); return false }
   }
   app.showSuccess('资料已保存'); await load(); return true
  } catch { return false } finally { busy.value = false }
 }
 async function remove(ids: string[]) { busy.value = true; try { const result = await protect(() => accountVaultAPI.delete(ids)); app.showSuccess('已删除 ' + result.deleted + ' 条资料'); await load(); return true } catch { return false } finally { busy.value = false } }
 watch([page, pageSize], load)
 onMounted(load)
 return { items, selected, query, platform, platforms, status, page, pageSize, total, loading, busy, error, stepUp, protect, read, save, remove, load }
}
