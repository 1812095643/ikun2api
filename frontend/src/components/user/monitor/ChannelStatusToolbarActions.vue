<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import OfficialVendorStatusButton from './OfficialVendorStatusButton.vue'

defineProps<{ loading?: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="ml-auto flex max-w-full shrink-0 flex-wrap items-center justify-end gap-1.5">
    <slot />
    <button type="button" class="refresh btn btn-secondary btn-sm min-h-9 shrink-0 gap-1.5 whitespace-nowrap"
      :disabled="loading" @click="emit('refresh')">
      <Icon name="refresh" size="sm" :class="{ 'animate-spin motion-reduce:animate-none': loading }" aria-hidden="true" />
      {{ t('common.refresh') }}
    </button>
    <OfficialVendorStatusButton />
  </div>
</template>
