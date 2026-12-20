<template>
  <section class="reference-prices">
    <div class="reference-action">
      <span>{{ t(models.length ? 'admin.channels.form.referenceHint' : 'admin.channels.form.referenceEmpty') }}</span>
      <AntButton id="agy-reference-sync" :loading="busy" :disabled="!models.length" @click="sync">
        <template #icon><DollarOutlined /></template>{{ t('admin.channels.form.referenceSync') }}
      </AntButton>
    </div>
    <AntAlert v-if="error" type="warning" show-icon :message="error" />
    <div v-if="report" aria-live="polite" class="space-y-1">
      <p>{{ t('admin.channels.form.referenceSummary', { found: report.matches.length, filled: report.filled }) }}</p>
      <p v-if="report.missing.length" class="break-words text-amber-700 dark:text-amber-400">
        {{ t('admin.channels.form.referenceMissing', { models: report.missing.join(', ') }) }}
      </p>
      <details v-if="report.matches.length">
        <summary class="cursor-pointer">{{ t('admin.channels.form.referenceDetails') }}</summary>
        <ul class="mt-1 max-h-48 space-y-1 overflow-auto">
          <li v-for="match in report.matches" :key="match.model" class="break-words">
            <strong>{{ match.model }}</strong> → {{ match.matched }} ({{ t(`admin.channels.form.referenceSource_${match.source}`) }})
            <span v-if="match.unknown.length" class="text-gray-500"> · {{ t('admin.channels.form.referenceUnknown', {
              fields: match.unknown.map(key => t(`admin.channels.form.${priceLabels[key]}`)).join(', '),
            }) }}</span>
          </li>
        </ul>
      </details>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DollarOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import channelsAPI, { type ReferencePrice, type ReferencePriceField } from '@/api/admin/channels'
import { extractApiErrorMessage } from '@/utils/apiError'
import { exactTokenModels, fillReferencePrices, lookupReferences, priceLabels, unknownReferenceFields } from './referencePrices'
import type { PricingFormEntry } from './types'

const props = defineProps<{ entries: PricingFormEntry[] }>()
const emit = defineEmits<{ 'update:entries': [entries: PricingFormEntry[]] }>()
const { t } = useI18n()
const models = computed(() => exactTokenModels(props.entries))
const busy = ref(false)
const error = ref('')
const report = shallowRef<{
  filled: number; missing: string[]
  matches: { model: string; matched: string; source: ReferencePrice['source']; unknown: ReferencePriceField[] }[]
} | null>(null)
let pending: AbortController | undefined

onBeforeUnmount(() => pending?.abort())

async function sync() {
  if (busy.value || !models.value.length) return
  const request = new AbortController()
  pending = request
  busy.value = true
  error.value = ''
  report.value = null
  const stopWatching = watch(() => props.entries, () => {
    request.abort()
    pending = undefined
    busy.value = false
    error.value = t('admin.channels.form.referenceChanged')
  }, { deep: true, flush: 'sync' })
  request.signal.addEventListener('abort', stopWatching, { once: true })
  try {
    const { found, missing } = await lookupReferences(models.value, request.signal, channelsAPI.getAntigravityReferencePrices)
    if (request.signal.aborted) return
    const { updated, filled } = fillReferencePrices(props.entries, found)
    stopWatching()
    if (filled) emit('update:entries', updated)
    report.value = { filled, missing, matches: [...found].map(([model, price]) => ({
      model, source: price.source, matched: price.matched_model, unknown: unknownReferenceFields(price),
    })) }
  } catch (err) {
    if (!request.signal.aborted) error.value = extractApiErrorMessage(err, t('admin.channels.form.referenceError'))
  } finally {
    stopWatching()
    if (!request.signal.aborted) { pending = undefined; busy.value = false }
  }
}
</script>

<style scoped>
.reference-prices { display: grid; gap: 8px; font-size: var(--ikun-text-sm, 13px); }
.reference-action { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 8px; color: var(--ikun-muted); }
</style>
