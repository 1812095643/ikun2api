<script setup lang="ts">
import { ref, watch } from 'vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntInput, { InputPassword } from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import { CopyOutlined, SaveOutlined } from '@ant-design/icons-vue'
import type { LoginSecret } from '@/api/relogin'
import { workspaceError } from '@/api/workspace'

const props = defineProps<{ secret: LoginSecret | null; email?: string; busy: boolean; error?: string }>()
const emit = defineEmits<{ close: []; save: [secret: LoginSecret] }>()
const draft = ref<LoginSecret | null>(null)
const copied = ref('')
const copyError = ref('')
watch(() => props.secret, value => {
  draft.value = value ? { ...value } : null
  copied.value = ''
  copyError.value = ''
}, { immediate: true })
async function copy(value: string) {
  try { await navigator.clipboard.writeText(value); copied.value = '已复制'; copyError.value = '' }
  catch (error) { copyError.value = workspaceError(error) }
}
function save() { if (draft.value && !props.busy) emit('save', { ...draft.value }) }
const fields = [
  { key: 'password', label: '密码' }, { key: 'mfa_secret', label: 'MFA 密钥' }, { key: 'inbox_url', label: '收件箱地址' }
] as const
const options = [{ value: 'password_2fa', label: '密码 / MFA' }, { value: 'email_otp', label: '邮箱验证码' }]
</script>

<template>
  <AccountDrawer v-if="draft" :show="true" title="GPT 重登资料" :busy="busy" @close="emit('close')">
    <form id="relogin-secret-form" class="vault-form" autocomplete="off" spellcheck="false" @submit.prevent="save">
      <AntAlert v-if="error || copyError" :message="error || copyError" type="error" role="alert" show-icon />
      <AntAlert v-if="copied" type="success" role="status" :message="copied" />
      <label>邮箱<div class="flex gap-2"><AntInput :value="draft.email" readonly aria-label="资料邮箱" />
        <AntButton :disabled="busy" @click="copy(draft.email)"><template #icon><CopyOutlined /></template>复制</AntButton></div></label>
      <label>登录方式<AntSelect v-model:value="draft.auth_mode" :options="options" :disabled="busy" aria-label="资料登录方式" /></label>
      <div v-for="field in fields" :key="field.key">
        <label class="input-label" :for="'saved-' + field.key">{{ field.label }}</label>
        <div class="flex gap-2">
          <InputPassword :id="'saved-' + field.key" v-model:value="draft[field.key]" :disabled="busy" autocomplete="new-password" :aria-label="'资料' + field.label" />
          <AntButton :disabled="busy || !draft[field.key]" @click="copy(draft[field.key] || '')"><template #icon><CopyOutlined /></template>复制</AntButton>
        </div>
      </div>
    </form>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">关闭</AntButton>
      <AntButton :disabled="busy" @click="copy([draft.email, draft.password || '', draft.mfa_secret || draft.mfa_code || '', ...(draft.inbox_url ? [draft.inbox_url] : [])].join('----'))">复制整行</AntButton>
      <AntButton type="primary" html-type="submit" form="relogin-secret-form" :loading="busy"><template #icon><SaveOutlined /></template>保存资料</AntButton>
    </template>
  </AccountDrawer>
</template>
