<script setup lang="ts">
import { onMounted, ref } from 'vue'
import AntSwitch from 'ant-design-vue/es/switch'
import AntButton from 'ant-design-vue/es/button'
import { accountVaultAPI } from '@/api/accountVault'
import { isStepUpCancelled } from '@/composables/useStepUp'
import { useAppStore } from '@/stores/app'
const props=defineProps<{ protect:<T>(fn:()=>Promise<T>)=>Promise<T> }>()
const enabled=ref(false),ready=ref(false),busy=ref(false),error=ref('')
const app=useAppStore()
async function load(){
  busy.value=true;error.value=''
  try { enabled.value=(await accountVaultAPI.security()).two_factor_enabled;ready.value=true }
  catch { ready.value=false;error.value='保护设置读取失败' }
  finally { busy.value=false }
}
async function change(value:boolean){
  if(busy.value||!ready.value)return
  busy.value=true;error.value=''
  try { enabled.value=(await props.protect(()=>accountVaultAPI.saveSecurity(value))).two_factor_enabled;app.showSuccess(enabled.value?'资料库两步验证保护已开启':'资料库两步验证保护已关闭') }
  catch(e){if(!isStepUpCancelled(e))error.value='保护设置未保存，请重试'}
  finally {busy.value=false}
}
onMounted(load)
</script>
<template>
  <div class="vault-security" title="保护资料库的导入、查看、编辑与删除。更改保护设置需要两步验证。">
    <AntSwitch size="small" :checked="enabled" :loading="busy" :disabled="busy || !ready" aria-label="资料库两步验证保护" @update:checked="change(Boolean($event))" />
    <span v-if="!error">两步验证</span>
    <AntButton v-else type="link" size="small" danger :title="error" @click="load">重试</AntButton>
  </div>
</template>

<style scoped>
.vault-security { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; padding-inline: 5px; }
</style>
