<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { InfoCircleOutlined } from '@ant-design/icons-vue'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTooltip from 'ant-design-vue/es/tooltip'

defineProps<{ id: string; showVisibility: boolean }>()
const exclusive = defineModel<boolean>('exclusive', { required: true })
const rpm = defineModel<number>('rpm', { required: true })
const { t } = useI18n()
const visibility = computed({
  get: () => exclusive.value ? 'exclusive' : 'public',
  set: (value: string) => { exclusive.value = value === 'exclusive' },
})
const visibilityOptions = computed(() => [
  { label: t('admin.groups.public'), value: 'public' },
  { label: t('admin.groups.exclusive'), value: 'exclusive' },
])
</script>

<template>
  <div class="group-access-fields">
    <div v-if="showVisibility" class="group-access-item" data-tour="group-form-exclusive">
      <div class="group-access-label">
        <span :id="`${id}-visibility`">{{ t('admin.groups.form.visibility') }}</span>
        <AntTooltip :title="t('admin.groups.form.visibilityHint')" :trigger="['hover', 'focus', 'click']">
          <button type="button" class="group-access-help" :aria-label="t('admin.groups.form.visibilityHint')"><InfoCircleOutlined /></button>
        </AntTooltip>
      </div>
      <AntSegmented v-model:value="visibility" :options="visibilityOptions" size="small" :aria-labelledby="`${id}-visibility`" />
    </div>
    <div class="group-access-item">
      <div class="group-access-label">
        <label :for="id">{{ t('admin.groups.form.rpmLimit') }}</label>
        <AntTooltip :title="t('admin.groups.form.rpmLimitHint')" :trigger="['hover', 'focus', 'click']">
          <button type="button" class="group-access-help" :aria-label="t('admin.groups.form.rpmLimitHint')"><InfoCircleOutlined /></button>
        </AntTooltip>
      </div>
      <AntInputNumber :id="id" :value="rpm || undefined" :min="0" :precision="0" :controls="false"
        :placeholder="t('admin.groups.form.rpmLimitPlaceholder')" class="group-access-rpm"
        @update:value="rpm = Number($event) || 0" />
    </div>
  </div>
</template>

<style scoped>
.group-access-fields { border-block: 1px solid var(--group-editor-border); }
.group-access-item { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 6px 12px; min-height: 44px; padding: 5px 2px; }
.group-access-item + .group-access-item { border-block-start: 1px solid var(--group-editor-border); }
.group-access-label { display: flex; align-items: center; gap: 4px; color: var(--group-editor-ink); font-size: 13px; }
.group-access-help { display: inline-grid; width: 22px; height: 24px; place-items: center; color: var(--group-editor-muted); }
.group-access-help:is(:hover, :focus-visible) { color: var(--group-editor-accent); }
.group-access-rpm { width: 128px; }
</style>
