<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInputNumber from 'ant-design-vue/es/input-number'

const props = defineProps<{ inputId: string; selectedCount: number; disabled?: boolean }>()
const emit = defineEmits<{ apply: [target: 'all' | 'selected', percent: number] }>()
const { t } = useI18n()
const percent = ref<number | null>(90)
const valid = computed(() => !props.disabled && percent.value != null && percent.value > 0 && percent.value <= 100)
function apply(target: 'all' | 'selected') {
  if (valid.value && percent.value != null) emit('apply', target, percent.value)
}
function formatField(value: number | string, info: { userTyping: boolean; input: string }) {
  return info.userTyping ? info.input : String(value ?? '')
}
</script>

<template>
  <div class="discount-toolbar">
    <div class="discount-input">
      <label :for="inputId">{{ t('business.quickDiscount') }}</label>
      <AntInputNumber :id="inputId" :value="percent ?? undefined" :min="0.01" :max="100" :formatter="formatField"
        :precision="2" :controls="false" :disabled="disabled" :aria-label="t('business.quickDiscount')"
        @update:value="percent = $event == null ? null : Number($event)" />
      <span>%</span>
    </div>
    <AntButton :disabled="!valid || !selectedCount" @click="apply('selected')">
      {{ t('business.applyToSelectedGroups', { count: selectedCount }) }}
    </AntButton>
    <AntButton type="primary" :disabled="!valid" @click="apply('all')">{{ t('business.applyToAllGroups') }}</AntButton>
  </div>
</template>

<style scoped>
.discount-toolbar, .discount-input { display: flex; align-items: center; gap: 8px; }
.discount-toolbar { flex-wrap: wrap; margin-bottom: 16px; }
.discount-input { margin-right: 6px; }
.discount-input .ant-input-number { width: 84px; }
@media (max-width: 640px) {
  .discount-input { width: 100%; }
  .discount-toolbar .ant-btn { height: auto; white-space: normal; padding-inline: 8px; }
}
</style>
