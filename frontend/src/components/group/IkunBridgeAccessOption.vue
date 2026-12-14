<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntSwitch from 'ant-design-vue/es/switch'

const enabled = defineModel<boolean>({ required: true })
const { t } = useI18n()
</script>

<template>
  <div class="flex items-center justify-between gap-3">
    <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
      {{ t('admin.groups.claudeCode.bridgeRequired') }}
    </span>
    <AntSwitch size="small" v-model:checked="enabled" :aria-label="t('admin.groups.claudeCode.bridgeRequired')" />
  </div>
</template>
