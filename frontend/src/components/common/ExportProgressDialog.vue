<template>
  <AntModal :open="show" :title="t('usage.exporting')" :width="420" :mask-closable="false" centered @cancel="handleCancel">
    <div class="space-y-2">
      <div class="text-sm text-gray-700 dark:text-gray-300" aria-live="polite">
        <span>{{ t('usage.exportedCount', { current, total }) }}</span>
      </div>
      <AntProgress :percent="normalizedProgress" :aria-label="t('usage.exportingProgress')" />
      <div v-if="estimatedTime" class="text-xs text-gray-500 dark:text-gray-400" aria-live="polite" aria-atomic="true">
        {{ t('usage.estimatedTime', { time: estimatedTime }) }}
      </div>
    </div>

    <template #footer>
      <AntButton @click="handleCancel">{{ t('usage.cancelExport') }}</AntButton>
    </template>
  </AntModal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntModal from 'ant-design-vue/es/modal'
import AntProgress from 'ant-design-vue/es/progress'

interface Props {
  show: boolean
  progress: number
  current: number
  total: number
  estimatedTime: string
}

interface Emits {
  (e: 'cancel'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()
const { t } = useI18n()

const normalizedProgress = computed(() => {
  const value = Number.isFinite(props.progress) ? props.progress : 0
  return Math.min(100, Math.max(0, Math.round(value)))
})

const handleCancel = () => {
  emit('cancel')
}
</script>
