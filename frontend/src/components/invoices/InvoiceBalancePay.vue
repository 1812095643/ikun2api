<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ usd: string; busy: boolean }>()
const emit = defineEmits<{ pay: [usd: string] }>()
const { t } = useI18n()
const confirming = shallowRef(false)
watch(() => props.usd, () => { confirming.value = false })
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-gray-200 px-4 py-3 dark:border-dark-600">
    <div>
      <div class="text-sm font-medium">{{ t('invoices.payFromBalance') }}</div>
      <div class="mt-1 font-mono text-sm tabular-nums">USD {{ usd }}</div>
    </div>
    <div v-if="confirming" class="flex flex-wrap gap-2">
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="confirming = false">{{ t('common.cancel') }}</button>
      <button type="button" class="btn btn-primary btn-sm" :disabled="busy" @click="emit('pay', usd)">{{ t('invoices.confirmBalancePay') }}</button>
    </div>
    <button v-else type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="confirming = true">{{ t('invoices.chooseBalancePay') }}</button>
  </div>
</template>
