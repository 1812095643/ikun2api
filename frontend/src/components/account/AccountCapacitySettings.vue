<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AccountSettingRow from './AccountSettingRow.vue'
import type { CapacitySettings } from './accountCapacitySettings'

defineProps<{ openAI: boolean }>()
const settings = defineModel<CapacitySettings>({ required: true })
const { t } = useI18n()
</script>

<template>
  <div class="capacity-settings">
    <AccountSettingRow v-if="openAI" v-model="settings.sessionLimit"
      :label="t('admin.accounts.quotaControl.sessionLimit.label')" :hint="t('admin.accounts.quotaControl.sessionLimit.hint')">
      <div v-if="settings.sessionLimit" class="capacity-fields">
        <label>
          {{ t('admin.accounts.quotaControl.sessionLimit.maxSessions') }}
          <AntInputNumber v-model:value="settings.sessions" :min="1" :max="2147483647" :precision="0" placeholder="5" />
        </label>
        <label>
          {{ t('admin.accounts.quotaControl.sessionLimit.idleTimeout') }}
          <AntInputNumber v-model:value="settings.idle" :min="1" :max="1440" :precision="0" placeholder="10" :addon-after="t('common.minutes')" />
        </label>
      </div>
    </AccountSettingRow>
    <AccountSettingRow :label="t('admin.accounts.streamIdle.label')" :hint="t('admin.accounts.streamIdle.hint')">
      <template #action>
        <div class="idle-options">
          <AntSegmented v-model:value="settings.timeout" size="small" :options="[
            { label: t('admin.accounts.streamIdle.inherit'), value: 'inherit' },
            { label: t('admin.accounts.streamIdle.off'), value: 'off' },
            { label: t('admin.accounts.streamIdle.custom'), value: 'custom' },
          ]" />
          <AntInputNumber v-if="settings.timeout === 'custom'" v-model:value="settings.seconds" size="small"
            :aria-label="t('admin.accounts.streamIdle.label')" :min="30" :max="300" :precision="0" placeholder="180"
            :addon-after="t('admin.accounts.streamIdle.seconds')" />
        </div>
      </template>
    </AccountSettingRow>
  </div>
</template>

<style scoped>
.capacity-settings { padding-block: 4px; background: var(--ikun-canvas); border-radius: var(--ikun-radius); }
.capacity-fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 160px), 1fr)); gap: 8px 14px; }
.capacity-fields label { display: grid; gap: 5px; font-size: 12px; color: var(--ikun-muted); }
.capacity-fields :deep(.ant-input-number) { width: 100%; }
.idle-options { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.idle-options :deep(.ant-input-number-group-wrapper) { width: 110px; }
</style>
