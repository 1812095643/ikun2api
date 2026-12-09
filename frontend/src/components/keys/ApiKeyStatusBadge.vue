<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntTag from 'ant-design-vue/es/tag'
import type { ApiKey } from '@/types'

const props = defineProps<{ value: ApiKey['status'] | 'disabled' }>()
const { t } = useI18n()
// 较早版本保存过 disabled，展示沿用停用状态。
const status = computed(() => props.value === 'disabled' ? 'inactive' : props.value)
const color = computed(() => ({ active: 'success', inactive: 'default', expired: 'error', quota_exhausted: 'warning' }[status.value]))
</script>

<template>
  <AntTag :color="color" class="keys-status">{{ t('keys.status.' + status) }}</AntTag>
</template>

<style scoped>
.keys-status { margin-inline-end: 0; font-family: var(--ikun-font-ui, inherit); font-size: 11px; font-weight: 400; }
</style>
