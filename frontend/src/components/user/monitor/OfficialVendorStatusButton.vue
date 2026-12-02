<script setup lang="ts">
import { defineAsyncComponent, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const dialog = defineAsyncComponent(() => import('./OfficialVendorStatusDialog.vue'))
const open = shallowRef(false)
</script>

<template>
  <button type="button" class="btn btn-secondary btn-sm min-h-9 shrink-0 gap-1.5 whitespace-nowrap"
    aria-haspopup="dialog" data-tour="official-status" @click="open = true">
    <Icon name="globe" size="sm" aria-hidden="true" />
    {{ t('vendorStatus.buttonLabel') }}
  </button>
  <component :is="dialog" v-if="open" @close="open = false" />
</template>
