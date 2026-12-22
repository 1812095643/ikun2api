<script setup lang="ts">
import AntSwitch from 'ant-design-vue/es/switch'
import type { RouteLocationRaw } from 'vue-router'

defineProps<{
  id: string
  title: string
  description: string
  detail?: string
  disabled?: boolean
  switchLabel?: string
  to?: RouteLocationRaw
  linkText?: string
}>()
const enabled = defineModel<boolean>({ required: true })
</script>

<template>
  <div class="settings-feature-row">
    <div>
      <label class="settings-feature-label" :for="id">{{ title }}</label>
      <p :id="`${id}-description`">{{ description }}<template v-if="detail"> {{ detail }}</template></p>
      <RouterLink v-if="to && linkText" :to="to">{{ linkText }} <span aria-hidden="true">→</span></RouterLink>
    </div>
    <AntSwitch :id="id" :disabled="disabled" v-model:checked="enabled" :aria-label="switchLabel || title" :aria-describedby="`${id}-description`" />
  </div>
</template>

<style scoped>
.settings-feature-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 16px;
  padding-block: 14px;
}
.settings-feature-row + .settings-feature-row { border-top: 1px solid var(--ikun-card-border); }
.settings-feature-label { color: var(--ikun-text); font-size: 14px; cursor: pointer; }
.settings-feature-row p { margin: 4px 0 0; color: var(--ikun-muted); font-size: 13px; line-height: 1.65; }
.settings-feature-row a { display: inline-block; margin-top: 5px; font-size: 13px; }
.settings-feature-row :deep(.ant-switch) { margin-top: 1px; }
</style>
