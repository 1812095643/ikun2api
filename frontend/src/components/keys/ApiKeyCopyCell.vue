<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ preview?: string; copied?: boolean; disabled?: boolean; showCopy?: boolean }>()
const emit = defineEmits<{ copy: [] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="preview || showCopy" class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
    <code v-if="preview" class="code max-w-full whitespace-nowrap text-xs">{{ preview }}</code>
    <button v-if="showCopy" type="button"
      class="shrink-0 rounded-lg p-1 transition-colors hover:bg-gray-100 disabled:opacity-50 dark:hover:bg-dark-700"
      :class="copied ? 'text-green-500' : 'text-gray-400 hover:text-gray-600 dark:hover:text-gray-300'"
      :title="copied ? t('keys.copied') : t('keys.copyToClipboard')"
      :aria-label="copied ? t('keys.copied') : t('keys.copyToClipboard')"
      :disabled="disabled" @click="emit('copy')">
      <Icon :name="copied ? 'check' : 'clipboard'" size="sm" :stroke-width="2" />
    </button>
  </div>
  <span v-else class="text-gray-400 dark:text-dark-500">—</span>
</template>
