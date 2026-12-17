<script setup lang="ts">
import { reactive } from 'vue'
import AntInput, { InputPassword } from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntSelect from 'ant-design-vue/es/select'
import type { LoginSecret, ReloginAccount } from '@/api/relogin'
const props = defineProps<{ account: ReloginAccount | null; busy: boolean }>()
const emit = defineEmits<{
  start: [payload: LoginSecret & { account_id?: number; apply: boolean }]
}>()
const draft = reactive<LoginSecret & { apply: boolean }>({
  email: props.account?.email || '',
  password: '',
  mfa_secret: '',
  mfa_code: '',
  inbox_url: '',
  auth_mode: 'password_2fa',
  apply: true
})
const options = [{ value: 'password_2fa', label: '密码 / 两步验证' }, { value: 'email_otp', label: '邮箱验证码' }]
function submit() {
  if (props.busy) return
  const common = { email: draft.email, auth_mode: draft.auth_mode, account_id: props.account?.id, apply: draft.apply }
  emit('start', draft.auth_mode === 'email_otp' ? { ...common, inbox_url: draft.inbox_url }
    : { ...common, password: draft.password, mfa_secret: draft.mfa_secret, mfa_code: draft.mfa_code })
}
</script>

<template>
  <form class="vault-form" @submit.prevent="submit">
    <label>账号邮箱<AntInput v-model:value="draft.email" type="email" required :disabled="busy" :readonly="!!account" autocomplete="off" /></label>
    <label>验证方式<AntSelect v-model:value="draft.auth_mode" :options="options" :disabled="busy" /></label>
    <template v-if="draft.auth_mode === 'password_2fa'">
      <label>密码<InputPassword v-model:value="draft.password" required autocomplete="new-password" :disabled="busy" /></label>
      <label>MFA 密钥（选填）<InputPassword v-model:value="draft.mfa_secret" autocomplete="off" :disabled="busy" /></label>
      <label>当前验证码（选填）<AntInput v-model:value="draft.mfa_code" inputmode="numeric" :maxlength="12" autocomplete="one-time-code" :disabled="busy" /></label>
    </template>
    <label v-else>收件箱地址（选填）<AntInput v-model:value="draft.inbox_url" type="url" placeholder="留空可手动输入邮箱验证码" :disabled="busy" /></label>
    <AntCheckbox v-model:checked="draft.apply" :disabled="busy">验证成功后写回本站账号</AntCheckbox>
    <p class="vault-muted">登录资料将发送至原有授权服务 session.ameng2027.xyz 完成验证。此表单不会保存密码。</p>
    <div class="vault-buttons"><AntButton type="primary" html-type="submit" :loading="busy">开始授权</AntButton></div>
  </form>
</template>
