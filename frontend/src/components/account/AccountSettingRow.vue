<script setup lang="ts">
import { InfoCircleOutlined } from '@ant-design/icons-vue'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTooltip from 'ant-design-vue/es/tooltip'

defineProps<{ label: string; hint?: string }>()
const enabled = defineModel<boolean>()
</script>

<template>
  <div class="account-setting-row">
    <div class="account-setting-line">
      <div class="account-setting-label">
        <span>{{ label }}</span>
        <AntTooltip v-if="hint" :title="hint" :trigger="['hover', 'focus', 'click']">
          <button type="button" class="account-setting-help" :aria-label="hint">
            <InfoCircleOutlined aria-hidden="true" />
          </button>
        </AntTooltip>
      </div>
      <slot name="action">
        <AntSwitch v-if="enabled !== undefined" v-model:checked="enabled" size="small" :aria-label="label" />
      </slot>
    </div>
    <div v-if="$slots.default" class="account-setting-fields"><slot /></div>
  </div>
</template>

<style scoped>
.account-setting-row { padding: 5px 10px; }
.account-setting-row + .account-setting-row { border-block-start: 1px solid var(--ikun-line); }
.account-setting-line, .account-setting-label { display: flex; align-items: center; gap: 6px 10px; min-width: 0; }
.account-setting-line { min-height: 25px; justify-content: space-between; flex-wrap: wrap; }
.account-setting-label { color: var(--ikun-text); font-size: 13px; }
.account-setting-help { display: inline-grid; flex: none; place-items: center; width: 20px; height: 22px; color: var(--ikun-muted); }
.account-setting-help:hover, .account-setting-help:focus-visible { color: var(--ikun-accent); }
.account-setting-fields { padding-block: 4px 6px; min-width: 0; }
.account-setting-fields:not(:has(> *)) { display: none; }
</style>
