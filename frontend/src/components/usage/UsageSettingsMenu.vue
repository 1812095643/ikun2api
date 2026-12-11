<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FilterOutlined, TableOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntPopover from 'ant-design-vue/es/popover'

const props = defineProps<{
  kind: 'filter' | 'column'
  label: string
  options: { key: string; label: string; checked: boolean }[]
  canReset?: boolean
}>()
const emit = defineEmits<{ toggle: [key: string]; reset: [] }>()
const { t } = useI18n()
const open = ref(false)
const trigger = ref<HTMLSpanElement>()

function dismiss() {
  open.value = false
  trigger.value?.querySelector('button')?.focus()
}
</script>

<template>
  <AntPopover v-model:open="open" trigger="click" placement="bottomRight" :title="label" destroy-tooltip-on-hide>
    <template #content>
      <div class="usage-settings-options" role="group" :aria-label="label" @keydown.esc.stop="dismiss">
        <AntCheckbox v-for="option in options" :key="option.key" :checked="option.checked"
          :data-testid="`usage-${props.kind}-toggle-${option.key}`" @change="emit('toggle', option.key)">
          {{ option.label }}
        </AntCheckbox>
        <AntButton v-if="canReset" type="link" size="small" data-testid="usage-filter-reset" class="usage-settings-reset"
          @click="emit('reset')">{{ t('usage.restoreFilters') }}</AntButton>
      </div>
    </template>
    <span ref="trigger" class="usage-settings-trigger">
      <AntButton :data-testid="`usage-${kind}-settings`" :aria-expanded="open" :aria-label="label" @keydown.esc.stop="dismiss">
        <template #icon><FilterOutlined v-if="kind === 'filter'" /><TableOutlined v-else /></template>
        {{ label }}
      </AntButton>
    </span>
  </AntPopover>
</template>

<style scoped>
.usage-settings-trigger { display: inline-flex; }
.usage-settings-options { display: grid; gap: 7px; min-width: 144px; max-height: min(56vh, 320px); overflow: auto; }
.usage-settings-options :deep(.ant-checkbox-wrapper) { margin-inline-start: 0; }
.usage-settings-reset.ant-btn { justify-self: start; padding: 0; }
</style>
