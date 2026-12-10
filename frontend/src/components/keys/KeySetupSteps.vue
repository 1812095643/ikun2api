<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSteps from 'ant-design-vue/es/steps'

const props = defineProps<{ mode: 'manual' | 'one-click'; app?: string; request?: boolean; magpie?: boolean }>()
const { t } = useI18n()
const items = computed(() => props.mode === 'manual' ? [
  { title: t('keys.access.cliStepInstall') },
  { title: t(props.request ? 'keys.access.requestStepConfigure' : 'keys.access.cliStepConfigure') },
  { title: t('keys.access.cliStepVerify') },
] : [
  { title: t('keys.access.importInstall', { app: props.app ?? 'CC Switch' }) },
  { title: t(props.magpie ? 'keys.access.magpieConfigure' : 'keys.access.importConfigure') },
  { title: t(props.magpie ? 'keys.access.magpieVerify' : 'keys.access.importVerify', { app: props.app ?? 'CC Switch' }) },
])
</script>

<template>
  <AntSteps class="keys-setup-steps" direction="vertical" size="small" :current="-1" :items="items" />
</template>

<style scoped>
.keys-setup-steps { margin-block: 12px 16px; }
.keys-setup-steps :deep(.ant-steps-item-container) { padding: 0; }
.keys-setup-steps :deep(.ant-steps-item-title) { padding-inline-end: 0; line-height: 1.75; font-size: 13px; font-weight: 400; white-space: normal; color: var(--ikun-text) !important; }
.keys-setup-steps :deep(.ant-steps-item-content) { min-height: 42px; }
.keys-setup-steps :deep(.ant-steps-item-icon) { background: var(--ikun-nav-hover); border-color: var(--ikun-line); }
.keys-setup-steps :deep(.ant-steps-item-tail::after) { background: var(--ikun-line) !important; }
</style>
