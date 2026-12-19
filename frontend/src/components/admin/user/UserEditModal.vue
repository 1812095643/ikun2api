<script setup lang="ts">
import { computed, ref, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { adminAPI } from '@/api/admin'
import type { AdminUser, UserAttributeValuesMap } from '@/types'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import { CheckOutlined, CopyOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import DownstreamFields from '@/components/admin/business/DownstreamFields.vue'
import UserAttributeForm from '@/components/user/UserAttributeForm.vue'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'

const props = defineProps<{ show: boolean, user: AdminUser | null, create?: boolean }>()
const emit = defineEmits(['close', 'success'])
const { t } = useI18n(); const appStore = useAppStore(); const { copyToClipboard } = useClipboard()

const submitting = ref(false); const passwordCopied = ref(false)
const roleOptions = computed(() => [
  { value: 'user', label: t('admin.users.roles.user') },
  { value: 'admin', label: t('admin.users.roles.admin') }
])
const form = reactive({
  balance: '',
  is_downstream: false,
  email: '',
  password: '',
  username: '',
  notes: '',
  role: 'user' as AdminUser['role'],
  concurrency: 1,
  rpm_limit: 0,
  customAttributes: {} as UserAttributeValuesMap
})

watch([() => props.show, () => props.user], ([open, u]) => {
  if (!open) return
  if (props.create) {
    Object.assign(form, { balance: '', is_downstream: false, email: '', password: '', username: '', notes: '', role: 'user', concurrency: 1, rpm_limit: 0, customAttributes: {} })
    passwordCopied.value = false
    return
  }
  if (u) {
    Object.assign(form, { email: u.email, password: '', username: u.username || '', notes: u.notes || '', role: u.role || 'user', concurrency: u.concurrency, rpm_limit: u.rpm_limit ?? 0, customAttributes: {} })
    passwordCopied.value = false
  }
}, { immediate: true })

const generatePassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%^&*'
  form.password = Array.from(crypto.getRandomValues(new Uint32Array(16)), n => chars[n % chars.length]).join('')
}
const copyPassword = async () => {
  if (form.password && await copyToClipboard(form.password, t('admin.users.passwordCopied'))) {
    passwordCopied.value = true; setTimeout(() => passwordCopied.value = false, 2000)
  }
}
const stepUp = useStepUp()

const handleUpdateUser = async () => {
  if ((!props.create && !props.user) || submitting.value) return
  if (!form.email.trim()) {
    appStore.showError(t('admin.users.emailRequired'))
    return
  }
  // 0 = 不限制，与网关 (AcquireUserSlot: maxConcurrency <= 0) 和批量改限额一致
  if (!Number.isInteger(form.concurrency) || form.concurrency < 0) {
    appStore.showError(t('admin.users.concurrencyNonNegative'))
    return
  }
  if (!Number.isInteger(form.rpm_limit) || form.rpm_limit < 0) {
    appStore.showError(t('admin.users.form.rpmLimitHint'))
    return
  }
  const userId = props.user?.id
  submitting.value = true
  try {
    const data = { email: form.email.trim(), username: form.username, notes: form.notes, role: form.role, concurrency: form.concurrency, rpm_limit: form.rpm_limit }
    if (props.create) {
      const balance = String(form.balance).trim()
      await stepUp.run(() => adminAPI.users.create({ ...data, ...(form.role === 'user' ? { is_downstream: form.is_downstream } : {}), password: form.password, ...(balance ? { balance: Number(balance) } : {}) }))
      appStore.showSuccess(t('admin.users.userCreated'))
    } else if (userId) {
      const password = form.password.trim()
      await stepUp.run(() => adminAPI.users.update(userId, password ? { ...data, password } : data))
      if (Object.keys(form.customAttributes).length) {
        await adminAPI.userAttributes.updateUserAttributeValues(userId, form.customAttributes)
      }
      appStore.showSuccess(t('admin.users.userUpdated'))
    }
    emit('success'); emit('close')
  } catch (e: any) {
    if (isStepUpCancelled(e)) {
      // 用户主动取消二次验证：静默返回，表单保持打开。
    } else if (isStepUpBlocked(e)) {
      appStore.showError(
        stepUpBlockReason(e) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
          ? t('stepUp.adminApiKeyForbidden')
          : t('stepUp.notEnabled')
      )
    } else {
      appStore.showError(e?.message || t(props.create ? 'admin.users.failedToCreate' : 'admin.users.failedToUpdate'))
    }
  } finally { submitting.value = false }
}
</script>

<template>
  <BusinessDrawer :open="show" :busy="submitting" :width="620" :title="create ? t('admin.users.createUser') : `${t('admin.users.editUser')} · #${user?.id ?? ''}`" @close="emit('close')">
    <form v-if="user || create" id="user-details-form" class="user-fields" @submit.prevent="handleUpdateUser">
      <fieldset :disabled="submitting">
        <label class="full">{{ t('admin.users.email') }}<AntInput v-model:value="form.email" required type="email" autocomplete="off" :placeholder="t('admin.users.enterEmail')" /></label>
        <label>{{ t('admin.users.username') }}<AntInput v-model:value="form.username" :placeholder="t('admin.users.enterUsername')" /></label>
        <label>{{ t('admin.users.form.roleLabel') }}<AntSelect v-model:value="form.role" :options="roleOptions" :disabled="submitting" /></label>
        <div class="full field">
          <label for="user-password">{{ t('admin.users.password') }}</label>
          <div class="password-tools">
            <AntInput.Password id="user-password" v-model:value="form.password" :required="create" autocomplete="new-password" :placeholder="t(create ? 'admin.users.enterPassword' : 'admin.users.enterNewPassword')" @input="passwordCopied = false" />
            <AntButton :title="t('admin.users.generatePassword')" :aria-label="t('admin.users.generatePassword')" @click="generatePassword"><template #icon><ReloadOutlined /></template></AntButton>
            <AntButton :title="t('common.copy')" :aria-label="t('common.copy')" :disabled="!form.password" @click="copyPassword"><template #icon><CheckOutlined v-if="passwordCopied" /><CopyOutlined v-else /></template></AntButton>
          </div>
        </div>
        <label class="full">{{ t('admin.users.notes') }}<AntInput.TextArea v-model:value="form.notes" :auto-size="{ minRows: 2, maxRows: 5 }" /></label>
        <label v-if="create" class="full">{{ t('admin.users.columns.balance') }}<AntInput v-model:value="form.balance" type="number" step="any" prefix="$" /></label>
        <label>{{ t('admin.users.columns.concurrency') }}<AntInput type="number" data-test="concurrency-input" :value="form.concurrency" required min="0" step="1" @update:value="v => form.concurrency = v === '' ? NaN : Number(v)" /><small>{{ t('admin.users.form.concurrencyHint') }}</small></label>
        <label>{{ t('admin.users.form.rpmLimit') }}<AntInput type="number" :value="form.rpm_limit" required min="0" step="1" @update:value="v => form.rpm_limit = v === '' ? NaN : Number(v)" /><small>{{ t('admin.users.form.rpmLimitHint') }}</small></label>
        <div v-if="create && form.role === 'user'" class="full"><DownstreamFields v-model:enabled="form.is_downstream" /></div>
      </fieldset>
      <UserAttributeForm v-if="user && !create" :key="user.id" v-model="form.customAttributes" :user-id="user.id" />
    </form>
    <template #footer>
      <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="user-details-form" :loading="submitting">{{ t(create ? 'admin.users.createUser' : 'common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
  <Teleport to="body"><TotpStepUpDialog class="user-step-up" :controller="stepUp" /></Teleport>
</template>
<style scoped>
:global(.user-step-up) { z-index: 1150 !important; }
.user-fields fieldset { display:grid; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items:start; gap:18px 14px; border:0; margin:0; padding:0; }
.user-fields .full { grid-column:1/-1; }
.user-fields fieldset > label,.field { display:grid; gap:6px; min-width:0; }
.password-tools { display:flex; gap:8px; }
.password-tools .ant-input-affix-wrapper { flex:1; min-width:0; }
.user-fields small { color:var(--ikun-muted); font-size:13px; }
@media(max-width:480px) { .user-fields fieldset { grid-template-columns:minmax(0,1fr); } }
</style>
