<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useIntervalFn } from '@vueuse/core'
import { MailOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { userAPI } from '@/api'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { NotifyEmailEntry } from '@/types'

const maxTotalEmails = 3
const props = defineProps<{
  siteEnabled: boolean
  enabled: boolean
  threshold: number | null
  extraEmails: NotifyEmailEntry[]
  systemDefaultThreshold: number
  userEmail: string
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const customThreshold = ref(props.threshold ?? undefined)
const newEmail = ref(props.extraEmails.length ? '' : props.userEmail)
const saving = ref<'enabled' | 'threshold' | null>(null)
const busyEmails = reactive(new Set<string>())
const sendingNew = ref(false)
// 以邮箱为键，避免并行验证时先完成的一行改变其他行的下标。
const pending = reactive(new Map<string, { code: string; remaining: number }>())
const recipients = computed(() => {
  const rows = props.extraEmails.map(entry => ({ ...entry, saved: true }))
  for (const email of pending.keys()) {
    if (!rows.some(row => row.email.toLowerCase() === email.toLowerCase())) {
      rows.push({ email, verified: false, disabled: false, saved: false })
    }
  }
  return rows.map(row => ({ ...row, verification: pending.get(row.email) }))
})
const canAdd = computed(() => recipients.value.length < maxTotalEmails)
const { pause, resume } = useIntervalFn(() => {
  let counting = false
  for (const item of pending.values()) {
    if (item.remaining > 0) item.remaining--
    if (item.remaining > 0) counting = true
  }
  if (!counting) pause()
}, 1000, { immediate: false })

watch(() => props.threshold, value => { customThreshold.value = value ?? undefined })

async function savePreference(field: 'enabled' | 'threshold') {
  if (saving.value) return
  saving.value = field
  try {
    authStore.user = await userAPI.updateProfile(field === 'enabled'
      ? { balance_notify_enabled: !props.enabled }
      : { balance_notify_threshold: customThreshold.value || 0 })
    if (field === 'threshold') appStore.showSuccess(t('common.saved'))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    saving.value = null
  }
}

async function emailAction(email: string, action: () => Promise<void>) {
  if (busyEmails.has(email)) return
  busyEmails.add(email)
  try {
    await action()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    busyEmails.delete(email)
  }
}

function sendCode(email: string) {
  if (pending.get(email)?.remaining) return
  return emailAction(email, async () => {
    await userAPI.sendNotifyEmailCode(email)
    pending.set(email, { code: '', remaining: 60 })
    resume()
    if (newEmail.value.trim() === email) newEmail.value = ''
    appStore.showSuccess(t('profile.balanceNotify.codeSentTo', { email }))
  })
}

async function addEmail() {
  const email = newEmail.value.trim()
  if (sendingNew.value || !canAdd.value || !email) return
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    appStore.showError(t('common.invalidEmail'))
    return
  }
  if (recipients.value.some(row => row.email.toLowerCase() === email.toLowerCase())) {
    appStore.showError(t('profile.balanceNotify.emailDuplicate'))
    return
  }
  sendingNew.value = true
  try {
    await sendCode(email)
  } finally {
    sendingNew.value = false
  }
}

function verifyEmail(email: string) {
  const code = pending.get(email)?.code.trim()
  if (!code || code.length !== 6) return
  return emailAction(email, async () => {
    await userAPI.verifyNotifyEmail(email, code)
    pending.delete(email)
    appStore.showSuccess(t('profile.balanceNotify.verifySuccess'))
    authStore.user = await userAPI.getProfile()
  })
}

function removeEmail(email: string, saved: boolean) {
  return emailAction(email, async () => {
    if (saved) {
      await userAPI.removeNotifyEmail(email)
      appStore.showSuccess(t('profile.balanceNotify.removeSuccess'))
      authStore.user = await userAPI.getProfile()
    }
    pending.delete(email)
  })
}

function toggleEmail(entry: NotifyEmailEntry) {
  return emailAction(entry.email, async () => {
    authStore.user = await userAPI.toggleNotifyEmail(entry.email, !entry.disabled)
  })
}
</script>

<template>
  <section class="profile-surface balance-notify" aria-labelledby="balance-alert-title">
    <header class="profile-section-head">
      <h2 id="balance-alert-title" class="profile-section-title">{{ t('profile.balanceNotify.title') }}</h2>
      <AntSwitch :checked="enabled" :disabled="!!saving" :loading="saving === 'enabled'"
        :aria-label="t('profile.balanceNotify.enabled')" @change="savePreference('enabled')" />
      <p class="profile-section-description">{{ t(siteEnabled ? 'profile.balanceNotify.description' : 'profile.balanceNotify.siteDisabled') }}</p>
    </header>
    <div class="balance-content">
      <div class="balance-threshold">
        <label for="balance-threshold">{{ t('profile.balanceNotify.threshold') }}</label>
        <div class="balance-inputs">
          <AntInputNumber id="balance-threshold" v-model:value="customThreshold" prefix="$" :min="0" :step="0.01"
            :placeholder="systemDefaultThreshold > 0 ? `${t('profile.balanceNotify.systemDefault')} $${systemDefaultThreshold}` : t('profile.balanceNotify.thresholdHint')"
            :disabled="!!saving" @press-enter="savePreference('threshold')" />
          <AntButton :disabled="!!saving || (customThreshold || 0) === (threshold || 0)" :loading="saving === 'threshold'"
            @click="savePreference('threshold')">{{ t('common.save') }}</AntButton>
        </div>
      </div>
      <div class="balance-email-heading">
        <MailOutlined aria-hidden="true" />
        <h3>{{ t('profile.balanceNotify.extraEmails') }}</h3>
        <span>{{ recipients.length }} / {{ maxTotalEmails }}</span>
      </div>
      <p class="profile-section-description">{{ t('profile.balanceNotify.extraEmailsHint') }}</p>
      <div v-for="entry in recipients" :key="entry.email" class="balance-recipient" :class="{ 'is-pending': !!entry.verification }">
        <div class="balance-email-row">
          <AntSwitch v-if="entry.verified" size="small" :checked="!entry.disabled" :aria-label="entry.email"
            :disabled="busyEmails.has(entry.email)" @change="toggleEmail(entry)" />
          <span class="balance-address">{{ entry.email }}</span>
          <AntTag v-if="entry.verified" color="success">{{ t('profile.balanceNotify.verified') }}</AntTag>
          <AntButton v-else-if="!entry.verification" type="link" size="small" :loading="busyEmails.has(entry.email)"
            @click="sendCode(entry.email)">{{ t('profile.balanceNotify.sendCode') }}</AntButton>
          <AntButton type="text" size="small" :danger="entry.saved" :disabled="busyEmails.has(entry.email)"
            @click="removeEmail(entry.email, entry.saved)">{{ t(entry.saved ? 'profile.balanceNotify.removeEmail' : 'common.cancel') }}</AntButton>
        </div>
        <div v-if="entry.verification && !entry.verified" class="balance-inputs">
          <AntInput v-model:value="entry.verification.code" inputmode="numeric" autocomplete="one-time-code" :maxlength="6"
            :aria-label="`${entry.email} ${t('profile.balanceNotify.enterCode')}`" :placeholder="t('profile.balanceNotify.codePlaceholder')"
            @press-enter="verifyEmail(entry.email)" />
          <AntButton :disabled="!!entry.verification.remaining || busyEmails.has(entry.email)" @click="sendCode(entry.email)">
            {{ entry.verification.remaining ? `${entry.verification.remaining}s` : t('profile.balanceNotify.resend') }}
          </AntButton>
          <AntButton type="primary" :loading="busyEmails.has(entry.email)" :disabled="entry.verification.code.trim().length !== 6"
            @click="verifyEmail(entry.email)">{{ t('profile.balanceNotify.verify') }}</AntButton>
        </div>
      </div>
      <div v-if="canAdd" class="balance-inputs balance-add">
        <AntInput v-model:value="newEmail" type="email" :aria-label="t('profile.balanceNotify.addEmail')"
          :placeholder="t('profile.balanceNotify.emailPlaceholder')" :disabled="sendingNew" @press-enter="addEmail" />
        <AntButton type="primary" :loading="sendingNew" :disabled="!newEmail.trim()" @click="addEmail">{{ t('profile.balanceNotify.sendCode') }}</AntButton>
      </div>
    </div>
  </section>
</template>

<style scoped>
.balance-notify .profile-section-head { align-items: center; gap: 4px 8px; }
.balance-notify .profile-section-head p { flex-basis: 100%; margin: 0; }
.balance-content { padding: 0 var(--profile-pad) var(--profile-pad); }
.balance-threshold { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 14px; padding-bottom: 16px; border-bottom: 1px solid var(--ikun-line); }
.balance-inputs, .balance-email-heading, .balance-email-row { display: flex; align-items: center; gap: 8px; min-width: 0; }
.balance-threshold .balance-inputs { flex: 1 1 225px; }
.balance-inputs > :first-child { flex: 1; min-width: 0; }
.balance-inputs :deep(.ant-input-number) { width: 100%; }
.balance-email-heading { margin-top: 16px; }
.balance-email-heading h3 { margin: 0; font-size: 14px; font-weight: 600; }
.balance-email-heading .anticon { color: var(--ikun-accent); }
.balance-email-heading > span:last-child { margin-inline-start: auto; color: var(--ikun-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.balance-recipient { display: grid; gap: 8px; padding-block: 12px; border-bottom: 1px solid var(--ikun-line); }
.balance-email-row { flex-wrap: wrap; }
.balance-email-row .ant-tag { margin: 0; }
.balance-address { flex: 1 1 100px; overflow-wrap: anywhere; font-size: 13px; }
.balance-add { margin-top: 12px; }
</style>
