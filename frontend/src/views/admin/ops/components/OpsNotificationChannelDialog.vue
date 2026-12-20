<script setup lang="ts">
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsMonitorAPI, type ChannelKind, type NotificationChannel, type NotificationChannelInput, type NotificationTarget } from '@/api/admin/opsMonitor'

const props = defineProps<{ show: boolean; channel?: NotificationChannel | null; targets: NotificationTarget[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const form = ref<NotificationChannelInput | null>(null), saving = shallowRef(false), error = shallowRef(''), testing = shallowRef(''), testResult = shallowRef(''), testTargetID = shallowRef('')
const kinds: ChannelKind[] = ['email', 'feishu_webhook', 'feishu_app', 'lark_webhook', 'lark_app', 'telegram', 'wecom', 'dingtalk', 'qq', 'webhook']
const kindOptions = computed(() => kinds.map(value => ({ value, label: t(`admin.ops.enhanced.channels.${value}`) })))
const webhook = computed(() => !!form.value && ['feishu_webhook', 'lark_webhook', 'wecom', 'webhook'].includes(form.value.kind))
const app = computed(() => !!form.value && ['feishu_app', 'lark_app', 'dingtalk', 'qq'].includes(form.value.kind))
const isNew = computed(() => !form.value?.revision)
const secretFields = computed(() => !form.value ? [] : webhook.value ? ['webhook', ...(['wecom'].includes(form.value.kind) ? [] : ['signing_secret'])] : form.value.kind === 'telegram' ? ['bot_token'] : app.value ? ['app_secret'] : [])
const typeOptions = computed(() => form.value?.kind.endsWith('_app') ? ['chat_id', 'open_id', 'user_id'].map(value => ({ value, label: t(`admin.ops.enhanced.targetTypes.${value}`) })) : ['group', 'user'].map(value => ({ value, label: t(`admin.ops.enhanced.targetTypes.${value}`) })))
function addTarget() {
  if (!form.value) return
  form.value.targets.push({ id: crypto.randomUUID(), channel_id: form.value.id, name: '', address: webhook.value ? 'group' : '', enabled: true, settings: { type: form.value.kind.endsWith('_app') ? 'chat_id' : 'group' } })
}
function reset() {
  const c = props.channel
  form.value = c ? { ...JSON.parse(JSON.stringify(c)), settings: { ...c.settings }, secrets: {}, clear_secrets: [], targets: JSON.parse(JSON.stringify(props.targets.filter(target => target.channel_id === c.id))) } : { id: crypto.randomUUID(), kind: 'feishu_webhook', name: '', enabled: false, settings: {}, secret_configured: [], revision: 0, secrets: {}, clear_secrets: [], targets: [] }
  if (form.value && !form.value.targets.length) addTarget()
  testTargetID.value = form.value?.targets[0]?.id || ''
  error.value = ''; testResult.value = ''
}
watch(() => props.show, show => { if (show) reset() }, { immediate: true })
watch(() => form.value?.kind, (kind, previous) => { if (!kind || !previous || !isNew.value) return; if (form.value) { form.value.settings = {}; form.value.secrets = {}; form.value.targets = []; addTarget() } })
function clearSecret(key: string, checked: boolean) { if (!form.value) return; form.value.clear_secrets = checked ? [...form.value.clear_secrets, key] : form.value.clear_secrets.filter(value => value !== key) }
async function save(andTest = false) {
  if (!form.value || saving.value) return
  saving.value = true; error.value = ''
  try {
    const wanted = form.value.targets.find(item => item.id === testTargetID.value) || form.value.targets[0]
    const result = await opsMonitorAPI.saveChannel(form.value)
    emit('saved')
    if (!andTest) { emit('close'); return }
    const savedChannel = result.channels.find(item => item.id === form.value?.id)
    if (savedChannel) { form.value.revision = savedChannel.revision; form.value.secret_configured = savedChannel.secret_configured }
    form.value.secrets = {}; form.value.clear_secrets = []
    const target = result.targets.find(item => item.channel_id === form.value?.id && item.address === wanted?.address)
    if (target) await test(target)
  }
  catch (e: any) { error.value = e?.message || t('admin.ops.enhanced.saveError') }
  finally { saving.value = false }
}
async function test(target: NotificationTarget) {
  if (!form.value) return
  testing.value = target.id; testResult.value = ''; error.value = ''
  try { const data = await opsMonitorAPI.testChannel(form.value.id, target.id); testResult.value = t(`admin.ops.enhanced.deliveryState.${data.state}`); if (data.error_class) error.value = t(`admin.ops.enhanced.deliveryError.${data.error_class}`) }
  catch (e: any) { error.value = e?.message || t('admin.ops.enhanced.saveError') }
  finally { testing.value = '' }
}
</script>

<template>
  <BusinessDrawer class="ops-drawer" :open="show" :title="t('admin.ops.enhanced.channelConfig')" :width="720" :busy="saving" @close="emit('close')">
    <form v-if="form" class="space-y-4" @submit.prevent="save()">
      <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
      <p v-if="testResult" class="text-sm text-emerald-600" role="status">{{ testResult }}</p>
      <div class="grid gap-3 sm:grid-cols-2"><div><label class="ops-input-label">{{ t('admin.ops.enhanced.name') }}</label><AntInput v-model:value="form.name" :maxlength="100" required /></div><div><label class="ops-input-label">{{ t('admin.ops.enhanced.platform') }}</label><AntSelect v-model:value="form.kind" :options="kindOptions" :disabled="!isNew" /></div></div>
      <p v-if="form.kind === 'email'" class="text-xs text-gray-500">{{ t('admin.ops.enhanced.systemSMTP') }}</p>
      <div v-if="app" class="grid gap-3 sm:grid-cols-2"><div><label class="ops-input-label">App ID / App Key</label><AntInput v-model:value="form.settings.app_id" autocomplete="off" /></div><div v-if="form.kind === 'dingtalk'"><label class="ops-input-label">Robot Code</label><AntInput v-model:value="form.settings.robot_code" /></div></div>
      <div v-for="key in secretFields" :key="key"><div class="mb-1 flex items-center justify-between"><label class="input-label !mb-0">{{ t(`admin.ops.enhanced.secretFields.${key}`) }}</label><AntCheckbox v-if="form.secret_configured.includes(key)" :checked="form.clear_secrets.includes(key)" @change="clearSecret(key, !!$event.target.checked)">{{ t('admin.ops.enhanced.clearSecret') }}</AntCheckbox></div><AntInput v-model:value="form.secrets[key]" type="password" autocomplete="new-password" :disabled="form.clear_secrets.includes(key)" :placeholder="form.secret_configured.includes(key) ? t('admin.ops.enhanced.keepSecret') : ''" /></div>
      <div class="flex items-center justify-between border-t border-gray-100 pt-3 dark:border-dark-700"><h4 class="text-sm font-medium">{{ t('admin.ops.enhanced.targets') }}</h4><AntButton type="text" size="small" v-if="!webhook" :disabled="form.targets.length >= 50" @click="addTarget">{{ t('common.add') }}</AntButton></div>
      <div v-for="(target, index) in form.targets" :key="target.id" class="space-y-2 rounded-xl bg-gray-50 p-3 dark:bg-dark-800">
        <div class="flex items-center gap-2"><AntInput v-model:value="target.name" class="min-w-0 flex-1" :placeholder="t('admin.ops.enhanced.targetName')" required /><AntSwitch v-model:checked="target.enabled" /><AntButton type="text" size="small" v-if="!webhook" @click="form.targets.splice(index, 1)">{{ t('common.delete') }}</AntButton></div>
        <div v-if="!webhook" class="flex gap-2"><AntSelect v-if="app && form.kind !== 'email'" v-model:value="target.settings.type" :options="typeOptions" class="w-32 shrink-0" /><AntInput v-model:value="target.address" class="min-w-0 flex-1" :placeholder="form.kind === 'email' ? t('admin.ops.enhanced.emailAddress') : t('admin.ops.enhanced.targetAddress')" required /></div>
        <AntInput v-if="form.kind === 'telegram'" v-model:value="target.settings.thread_id" :placeholder="t('admin.ops.enhanced.thread')" inputmode="numeric" />
        <AntInput v-if="form.kind === 'wecom'" v-model:value="target.settings.mentions" :placeholder="t('admin.ops.enhanced.mentions')" />
        <div v-if="!isNew && targets.some(item => item.id === target.id)" class="flex justify-end"><AntButton type="text" size="small" :disabled="!!testing" @click="test(target)">{{ t(testing === target.id ? 'admin.ops.enhanced.testing' : 'admin.ops.enhanced.testSaved') }}</AntButton></div>
      </div>
      <p v-if="form.kind === 'qq'" class="text-xs text-amber-600">{{ t('admin.ops.enhanced.qqHint') }}</p>
      <div class="flex items-center justify-between"><label class="text-sm">{{ t('admin.ops.enhanced.enableChannel') }}</label><AntSwitch v-model:checked="form.enabled" /></div>
      <AntButton html-type="submit" class="ops-hidden-submit" />
    </form>
    <template #footer><AntSelect v-if="form && form.targets.length > 1" v-model:value="testTargetID" :options="form.targets.map(item => ({ value: item.id, label: item.name || item.address }))" class="mr-auto w-40" /><AntButton @click="emit('close')">{{ t('common.cancel') }}</AntButton><AntButton :disabled="saving || !!testing || !form?.name.trim() || !form?.targets.length" @click="save(true)">{{ t('admin.ops.enhanced.saveAndTest') }}</AntButton><AntButton type="primary" :disabled="saving || !form?.name.trim()" @click="save()">{{ t(saving ? 'common.saving' : 'common.save') }}</AntButton></template>
  </BusinessDrawer>
</template>
