<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSwitch from 'ant-design-vue/es/switch'
import { formatDateTimeLocalInput, getBrowserTimeZone, parseDateTimeLocalInput } from '@/utils/format'
import { getAccountExpiryTimestamp } from './accountExpiry'

const expiry = defineModel<number | null>({ required: true })
const autoPause = defineModel<boolean>('autoPause', { required: true })
const { t } = useI18n()
const inputId = useId()
const timezone = getBrowserTimeZone()
const inputValue = computed({
  get: () => formatDateTimeLocalInput(expiry.value),
  set: (value: string) => { expiry.value = parseDateTimeLocalInput(value) },
})
</script>

<template>
  <div class="account-expiry">
    <div class="account-expiry-date">
      <div class="account-expiry-label">
        <label :for="inputId" class="input-label">{{ t('admin.accounts.expiresAt') }}</label>
        <span :id="`${inputId}-hint`" :title="t('admin.accounts.expiresAtTimezoneHint', { timezone })">
          {{ t('admin.accounts.expiresAtHint') }} · {{ timezone }}
        </span>
      </div>
      <div class="account-expiry-controls">
        <AntInput :id="inputId" v-model:value="inputValue" type="datetime-local" :aria-describedby="`${inputId}-hint`" />
        <div class="account-expiry-presets">
          <AntButton size="small" @click="expiry = getAccountExpiryTimestamp(1)">{{ t('payment.oneMonth') }}</AntButton>
          <AntButton size="small" @click="expiry = getAccountExpiryTimestamp(12)">{{ t('payment.oneYear') }}</AntButton>
        </div>
      </div>
    </div>
    <div class="account-expiry-policy" :title="t('admin.accounts.autoPauseOnExpiredDesc')">
      <span>{{ t('admin.accounts.autoPauseOnExpired') }}</span>
      <AntSwitch v-model:checked="autoPause" size="small" :aria-label="t('admin.accounts.autoPauseOnExpired')" />
    </div>
  </div>
</template>

<style scoped>
.account-expiry { display: flex; flex-wrap: wrap; align-items: end; gap: 8px 18px; }
.account-expiry-date { flex: 1 1 340px; min-width: 0; }
.account-expiry-label, .account-expiry-controls, .account-expiry-presets, .account-expiry-policy { display: flex; align-items: center; gap: 6px; }
.account-expiry-label { flex-wrap: wrap; margin-block-end: 4px; }
.account-expiry-label > .input-label { margin: 0; }
.account-expiry-label > span { color: var(--ikun-muted); font-size: 11px; }
.account-expiry-controls { flex-wrap: wrap; }
.account-expiry-controls > .ant-input { flex: 1 1 180px; min-width: 0; }
.account-expiry-policy { flex-wrap: wrap; justify-content: space-between; min-height: 32px; font-size: 13px; }
.account-expiry-presets > .ant-btn.ant-btn-sm { white-space: nowrap; }
</style>
