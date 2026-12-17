<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntCheckbox from 'ant-design-vue/es/checkbox'
const enabled = defineModel<boolean>('enabled', { default: false })
const { t } = useI18n()
</script>
<template>
  <AntCheckbox v-model:checked="enabled" data-test="downstream-toggle">{{ t('business.isDownstream') }}</AntCheckbox>
</template>
