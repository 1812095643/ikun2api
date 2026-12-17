<script setup lang="ts">
import { ref } from 'vue'
import { Textarea } from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntAlert from 'ant-design-vue/es/alert'
import { UploadOutlined } from '@ant-design/icons-vue'
import { parseReloginImport } from '@/utils/reloginImport'
import type { LoginSecret } from '@/api/relogin'
const props = defineProps<{ busy: boolean; accountEmail?: string }>()
const emit = defineEmits<{ import: [items: LoginSecret[], authorize: boolean, apply: boolean] }>()
const input = ref(''),
  error = ref(''),
  apply = ref(true)
function submit(authorize = true) {
  if (props.busy) return
  error.value = ''
  try {
    emit('import', parseReloginImport(input.value, props.accountEmail), authorize, apply.value)
  } catch (e) {
    error.value = e instanceof Error ? e.message : '请检查账号资料格式后重试。'
  }
}
async function fileChanged(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  if (file.size > 2 * 1024 * 1024) {
    error.value = '文件超过 2 MB，请拆分后导入。'
    return
  }
  try {
    input.value = await file.text()
    error.value = ''
  } catch {
    error.value = '文件未能读取，请重新选择或直接粘贴资料。'
  } finally {
    (event.target as HTMLInputElement).value = ''
  }
}
const picker = ref<HTMLInputElement>()
</script>

<template>
  <form class="vault-form" @submit.prevent="submit()">
    <p v-if="accountEmail">当前账号 · {{ accountEmail }}</p>
    <label>账号资料
      <Textarea v-model:value="input" :rows="6" :disabled="busy" :maxlength="2 * 1024 * 1024" spellcheck="false" autocomplete="off"
        placeholder="邮箱----密码----2FA 密钥&#10;每行一条，密钥可省略" />
    </label>
    <div class="flex flex-wrap items-center gap-2">
      <input ref="picker" type="file" accept=".json,.txt" hidden :disabled="busy" @change="fileChanged" />
      <AntButton size="small" :disabled="busy" @click="picker?.click()"><template #icon><UploadOutlined /></template>选择文件</AntButton>
      <span class="vault-muted">JSON / TXT，每次最多 100 条。</span>
    </div>
    <AntCheckbox v-model:checked="apply" :disabled="busy">验证成功后写回本站账号</AntCheckbox>
    <p class="vault-muted">资料加密保存到 GPT 重登资料。选择授权时会发送至原有授权服务 session.ameng2027.xyz。</p>
    <AntAlert v-if="error" type="warning" :message="error" role="alert" show-icon />
    <div class="vault-buttons">
      <AntButton :disabled="busy" @click="submit(false)">仅保存资料</AntButton>
      <AntButton type="primary" html-type="submit" :loading="busy">导入并授权</AntButton>
    </div>
  </form>
</template>
