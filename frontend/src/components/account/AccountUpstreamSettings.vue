<script setup lang="ts">
import AntSwitch from 'ant-design-vue/es/switch'
import { useI18n } from 'vue-i18n'
import AccountSettingRow from './AccountSettingRow.vue'

defineProps<{ platform: string; editing?: boolean }>()
const probe = defineModel<boolean>('probe', { required: true })
const rateSync = defineModel<boolean>('rateSync', { required: true })
const groupSync = defineModel<boolean>('groupSync', { required: true })
const { t } = useI18n()

function setProbe(enabled: boolean) {
  probe.value = enabled
  if (!enabled) {
    rateSync.value = false
    groupSync.value = false
  }
}

function setRateSync(enabled: boolean) {
  if (enabled) probe.value = true
  rateSync.value = enabled
}
</script>

<template>
  <div class="upstream-settings">
    <div class="upstream-switches">
      <AccountSettingRow :label="t('admin.accounts.upstreamBilling.autoProbe')" :hint="t('admin.accounts.upstreamBilling.autoProbeHint')">
        <template #action>
          <AntSwitch :checked="probe" size="small" @update:checked="setProbe(Boolean($event))"
            :data-testid="!editing && platform === 'antigravity' ? 'upstream-billing-auto-probe-antigravity' : 'upstream-billing-auto-probe'"
            :aria-label="t('admin.accounts.upstreamBilling.autoProbe')" />
        </template>
      </AccountSettingRow>
      <AccountSettingRow :label="t('admin.accounts.upstreamBilling.syncRate')" :hint="t('admin.accounts.upstreamBilling.syncRateHint')">
        <template #action>
          <AntSwitch :checked="rateSync" size="small" @update:checked="setRateSync(Boolean($event))"
            data-testid="upstream-billing-rate-sync" :aria-label="t('admin.accounts.upstreamBilling.syncRate')" />
        </template>
      </AccountSettingRow>
    </div>
    <p v-if="platform === 'qwen' && rateSync" class="input-hint">{{ t('admin.accounts.upstreamBilling.qwenRateHint') }}</p>
  </div>
</template>

<style scoped>
.upstream-settings { grid-column: 1 / -1; padding-top: 8px; border-top: 1px solid var(--ikun-line); }
.upstream-switches {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 226px), 1fr));
  gap: 4px 12px;
}
.upstream-switches > .account-setting-row { border: 0; padding: 2px 0; }
</style>
