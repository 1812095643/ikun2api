<script setup lang="ts">
import { InfoCircleOutlined } from '@ant-design/icons-vue'
import AntTooltip from 'ant-design-vue/es/tooltip'

defineProps<{ label: string; tip?: string | false }>()
</script>

<template>
  <span class="ops-metric-label">
    {{ label }}
    <AntTooltip v-if="tip" :title="tip" :trigger="['hover', 'focus', 'click']">
      <InfoCircleOutlined tabindex="0" :aria-label="tip" />
    </AntTooltip>
  </span>
</template>
