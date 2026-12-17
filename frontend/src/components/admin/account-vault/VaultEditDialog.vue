<script setup lang="ts">
import { reactive, ref } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput, { InputPassword, Textarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import { SaveOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { emptyVaultEntry, vaultStates, vaultFields, type VaultEntry } from '@/api/accountVault'
import VaultPlatformSelect from './VaultPlatformSelect.vue'
const props = defineProps<{ show: boolean; entry: VaultEntry; saving: boolean; platforms: string[] }>()
const emit = defineEmits<{ close: []; save: [value: VaultEntry] }>()
const form = reactive({ ...emptyVaultEntry(), ...props.entry })
const custom = ref(false)
const error = ref('')
const sections = [
  { name: '登录资料', fields: ['email', 'login', 'password', 'mfa_secret'] },
  { name: '授权凭据', fields: ['access_token', 'refresh_token', 'id_token', 'session_key', 'client_id', 'client_secret', 'api_key'] },
  { name: '邮箱与其他资料', fields: ['auxiliary_email', 'auxiliary_password', 'mail_url', 'auxiliary_url', 'extra', 'notes'] }
].map(section => ({ ...section, fields: section.fields.map(key => vaultFields.find(([field]) => field === key)!) }))
function setPlatform(id: string) {
  custom.value = id === '__custom__'
  form.platform = custom.value ? '' : id
}
function submit() {
  if (props.saving) return
  error.value = ''
  if (!form.platform.trim() || /[\s/]/.test(form.platform)) error.value = '请选择平台或填写不含空格和斜线的平台标识。'
  else if (![form.email, form.login, form.access_token, form.refresh_token, form.id_token, form.session_key, form.api_key].some(v => v?.trim())) {
    error.value = '请填写邮箱、登录名或至少一项账号凭据。'
  } else if (['claude', 'anthropic'].includes(form.platform) && form.session_key && !form.session_key.startsWith('sk-ant-sid')) {
    error.value = '请核对 Claude SessionKey 的类型。'
  } else emit('save', { ...form, account_id: form.account_id || null })
}
</script>

<template>
  <AccountDrawer :show="show" :title="entry.existing_id ? '编辑资料' : '新增资料'" width="wide" :busy="saving" @close="emit('close')">
    <form id="vault-edit" class="vault-form" autocomplete="off" spellcheck="false" @submit.prevent="submit">
      <fieldset :disabled="saving" :inert="saving || undefined" class="vault-grid">
        <div>
          <label for="vault-platform">平台</label>
          <VaultPlatformSelect v-if="!custom" id="vault-platform" :value="form.platform" :platforms="platforms" custom @update:value="setPlatform" />
          <AntInput v-else id="vault-platform" v-model:value="form.platform" :maxlength="32" placeholder="平台标识" required>
            <template #suffix><AntButton type="link" size="small" @click="setPlatform('')">返回列表</AntButton></template>
          </AntInput>
        </div>
        <div><label for="vault-status">状态</label><AntSelect id="vault-status" v-model:value="form.status" :options="vaultStates" /></div>
        <div><label for="vault-title">名称</label><AntInput id="vault-title" v-model:value="form.title" :maxlength="200" placeholder="留空显示邮箱或登录名" /></div>
        <div><label for="vault-tags">标签</label><AntInput id="vault-tags" v-model:value="form.tags" :maxlength="200" placeholder="可用于搜索" /></div>
        <div class="full"><label for="vault-link">关联账号 ID</label>
          <AntInputNumber id="vault-link" :value="form.account_id ?? undefined" @update:value="form.account_id = $event ? Number($event) : null" :min="1" :precision="0" placeholder="留空按同平台主邮箱自动匹配 OAuth 账号" /></div>
      </fieldset>
      <section v-for="section in sections" :key="section.name">
        <h3>{{ section.name }}</h3>
        <div class="vault-grid">
          <div v-for="[key, label] in section.fields" :key="key" :class="{ full: key === 'api_key' || key === 'extra' || key === 'notes' }">
            <label :for="'vault-' + key">{{ label }}</label>
            <Textarea v-if="key === 'notes' || key === 'extra'" :id="'vault-' + key" v-model:value="form[key]" :disabled="saving"
              :maxlength="key === 'notes' ? 16000 : 32768" :auto-size="{ minRows: 2, maxRows: 6 }" />
            <AntInput v-else-if="key === 'login' || key.includes('email') || key.endsWith('_url')" :id="'vault-' + key" v-model:value="form[key]"
              :type="key === 'login' ? 'text' : key.includes('email') ? 'email' : 'url'" :disabled="saving" :maxlength="key.endsWith('_url') ? 2048 : 320" />
            <InputPassword v-else :id="'vault-' + key" v-model:value="form[key]" :disabled="saving" autocomplete="new-password" :maxlength="32768" />
          </div>
        </div>
      </section>
    </form>
    <template #footer>
      <AntAlert v-if="error" role="alert" type="warning" :message="error" class="mr-auto" />
      <AntButton :disabled="saving" @click="emit('close')">取消</AntButton>
      <AntButton type="primary" html-type="submit" form="vault-edit" :loading="saving"><template #icon><SaveOutlined /></template>保存</AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.vault-form, .vault-grid { display: grid; min-width: 0; gap: 14px; }
.vault-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.vault-grid label { display: block; margin-bottom: 5px; }
.full { grid-column: 1 / -1; }
.ant-input-number, .ant-select { width: 100%; }
section { border-top: 1px solid var(--ikun-line); padding-top: 14px; }
h3 { font-size: 15px; font-weight: 500; margin: 0 0 12px; }
@media (max-width: 540px) { .vault-grid { grid-template-columns: minmax(0,1fr); } }
</style>
