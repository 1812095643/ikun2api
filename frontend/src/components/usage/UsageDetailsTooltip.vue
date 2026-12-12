<script setup lang="ts">
import { useId } from 'vue'
import { InfoCircleOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntTooltip from 'ant-design-vue/es/tooltip'

defineProps<{ label: string; open: boolean }>()
const emit = defineEmits<{ openChange: [open: boolean] }>()
const descriptionId = useId()
</script>

<template>
  <AntTooltip :open="open" :trigger="['hover', 'focus']" placement="right" color="var(--ikun-panel)"
    overlay-class-name="usage-details-popup" destroy-tooltip-on-hide @open-change="emit('openChange', $event)">
    <template #title>
      <div v-if="open" :id="descriptionId"><slot /></div>
    </template>
    <AntButton type="text" size="small" class="usage-detail-trigger" :aria-label="label"
      :aria-describedby="open ? descriptionId : undefined"
      @click="emit('openChange', true)" @keydown.esc.stop="emit('openChange', false)">
      <InfoCircleOutlined aria-hidden="true" />
    </AntButton>
  </AntTooltip>
</template>

<style scoped>
.usage-detail-trigger.ant-btn {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 16px;
  min-width: 16px;
  height: 16px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: var(--ikun-nav-hover);
  color: var(--ikun-muted);
  font-size: 11px;
  line-height: 1;
}
.usage-detail-trigger.ant-btn :deep(.anticon) { display: flex; line-height: 1; }
.usage-detail-trigger.ant-btn :deep(.anticon > svg) { display: block; }
.usage-detail-trigger.ant-btn:is(:hover, :focus-visible, .ant-tooltip-open) { color: var(--ikun-accent); }
</style>
