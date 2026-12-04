<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { invoicesAPI } from '@/api/invoices'
import type { InvoiceOrderOption, InvoicePolicy } from '@/types/invoices'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ currency: string; source?: {id: number; currency: string} }>()
const emit = defineEmits<{ selection: [ids: number[], total: string]; rules: [rules: InvoicePolicy, currencies: string[]] }>()
const { t, locale } = useI18n()
const options = shallowRef<InvoiceOrderOption[]>([])
const selected = ref<number[]>([])
const busy = ref(false)
const more = ref(false)
const error = ref('')
let generation = 0
let cursor: number | undefined
function select(ids: number[]) {
  selected.value = ids
  const values = options.value.filter(row => ids.includes(row.id)).map(row => row.available)
  const digits = values[0]?.split('.')[1]?.length ?? 0
  const minor = values.reduce((n, value) => n + BigInt(value.replace('.', '')), 0n).toString().padStart(digits + 1, '0')
  emit('selection', ids, values.length ? (digits ? minor.slice(0, -digits) + '.' + minor.slice(-digits) : minor) : '')
}
async function load(reset: boolean) {
  const sequence = ++generation
  busy.value = true
  error.value = ''
  if (reset) { cursor = undefined; options.value = []; select([]); more.value = false }
  try {
    const data = await invoicesAPI.eligible(props.currency, cursor)
    if (sequence !== generation) return
    const page = [...data.orders]
    const initial = reset && props.source?.currency === props.currency ? props.source.id : undefined
    if (initial && !page.some(o => o.id === initial)) {
      const match = await invoicesAPI.eligible(props.currency, undefined, initial)
      if (sequence !== generation) return
      page.unshift(...match.orders)
    }
    options.value = [...new Map([...options.value, ...page].map(o => [o.id, o])).values()]
    cursor = data.orders.at(-1)?.id
    more.value = data.more
    if (initial && options.value.some(o => o.id === initial)) select([initial])
    emit('rules', data.policy, data.currencies)
  } catch (err) { if (sequence === generation) error.value = extractApiErrorMessage(err, t('invoices.loadFailed')) }
  finally { if (sequence === generation) busy.value = false }
}
watch(() => props.currency, () => { void load(true) }, { immediate: true })
</script>
<template>
  <fieldset class="space-y-2"><legend class="input-label">{{ t('invoices.pickOrders') }}</legend>
    <div v-if="options.length" class="max-h-44 divide-y divide-gray-100 overflow-auto rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-600">
      <label v-for="o in options" :key="o.id" class="flex cursor-pointer items-center gap-3 px-3 py-2 text-sm hover:bg-gray-50 dark:hover:bg-dark-700">
        <input type="checkbox" :checked="selected.includes(o.id)" @change="select(selected.includes(o.id) ? selected.filter(id => id !== o.id) : [...selected, o.id])" />
        <span class="font-mono">#{{ o.id }}</span><time class="text-xs text-gray-500">{{ new Date(o.created_at).toLocaleDateString(locale) }}</time><span class="ml-auto font-mono">{{ currency }} {{ o.available }}</span>
      </label>
    </div>
    <p v-if="!options.length && !busy && !error" class="text-sm text-gray-500">{{ t('invoices.emptyOrders') }}</p>
    <p v-if="busy" role="status" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-xs text-red-600">{{ error }}</p>
    <button v-if="(more || error) && !busy" type="button" class="btn btn-secondary btn-sm" @click="load(!options.length)">{{ t(error ? 'common.retry' : 'invoices.moreOrders') }}</button>
  </fieldset>
</template>
