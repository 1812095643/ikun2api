import { onScopeDispose, reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { invoicesAPI } from '@/api/invoices'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { BillingOrdersPage, BillingSource } from '@/types/invoices'

export function useBillingOrders() {
  const { t } = useI18n()
  const query = reactive({ page: 1, page_size: 20, source: '' as BillingSource | '', status: '', search: '' })
  const data = shallowRef<BillingOrdersPage>()
  const loading = shallowRef(false)
  const error = shallowRef('')
  let request: AbortController | undefined

  async function refresh() {
    request?.abort()
    const current = new AbortController()
    request = current
    loading.value = true
    error.value = ''
    try {
      const result = await invoicesAPI.billingOrders({
        ...query, status: query.status || undefined, source: query.source || undefined, search: query.search || undefined,
      }, current.signal)
      if (!current.signal.aborted) data.value = result
    } catch (err) {
      if (!current.signal.aborted) error.value = extractApiErrorMessage(err, t('invoices.ordersLoadFailed'))
    } finally {
      if (!current.signal.aborted) loading.value = false
    }
  }

  function filter(values: Partial<Pick<typeof query, 'source' | 'status' | 'search'>>) {
    Object.assign(query, values, { page: 1 })
  }

  function paginate(page: number, size: number) {
    if (size !== query.page_size) Object.assign(query, { page: 1, page_size: size })
    else query.page = page
  }

  watch(query, refresh, { immediate: true })
  onScopeDispose(() => request?.abort())
  return { query, data, loading, error, refresh, filter, paginate }
}
