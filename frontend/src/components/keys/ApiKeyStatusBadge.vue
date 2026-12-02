<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'

defineProps<{ value: ApiKey['status'] }>()
const { t } = useI18n()
</script>

<template>
  <span class="badge"
    :class="value === 'active' ? 'badge-success' : value === 'quota_exhausted' ? 'badge-warning' : value === 'expired' ? 'badge-danger' : 'badge-gray'"
  >{{ t('keys.status.' + value) }}</span>
</template>
