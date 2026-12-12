<script setup lang="ts">
import { computed, reactive, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntInputPassword from 'ant-design-vue/es/input/Password'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import type { UserWebhookDestination, UserWebhookStatus, UserWebhookUpdate } from '@/api/user'

const props = defineProps<{ open: boolean; row: UserWebhookStatus; busy: boolean }>()
const emit = defineEmits<{ save: [config: UserWebhookUpdate]; cancel: []; closed: [] }>()
const { t } = useI18n()
const formId = useId()
const endpoint = shallowRef('')
const credential = shallowRef('')
const clearSecret = shallowRef(false)
const kind = computed(() => props.row.kind)
const urlMode = computed(() => ['webhook', 'feishu_webhook', 'lark_webhook', 'wecom'].includes(kind.value))
const supportsSignature = computed(() => urlMode.value && kind.value !== 'wecom')
const telegram = computed(() => kind.value === 'telegram')
const feishuApp = computed(() => kind.value === 'feishu_app' || kind.value === 'lark_app')
const targetKinds = computed(() => feishuApp.value ? ['chat_id', 'open_id', 'user_id'] : ['group', 'user'])
const copy = (key: string) => t('profile.webhooks.' + key)
const targetOptions = computed(() => targetKinds.value.map(value => ({ value, label: copy('targetTypes.' + value) })))
const form = reactive({
  address: props.row.destination?.address ?? '',
  type: props.row.destination?.type ?? (feishuApp.value ? 'chat_id' : 'group'),
  threadID: props.row.destination?.thread_id ?? '',
  appID: props.row.destination?.app_id ?? '',
  robotCode: props.row.destination?.robot_code ?? '',
})
const secretLabel = computed(() => urlMode.value ? 'signingSecret' : telegram.value ? 'botToken' : 'appSecret')
const addressLabel = computed(() => {
  if (telegram.value) return copy('telegramChat')
  if (kind.value === 'qq') return copy(form.type === 'group' ? 'qqGroup' : 'qqUser')
  if (kind.value === 'dingtalk' && form.type === 'group') return copy('dingtalkGroup')
  return copy('targetAddresses.' + form.type)
})
const destination = computed<UserWebhookDestination>(() => {
  const address = form.address.trim()
  if (telegram.value) {
    return { address, ...(form.threadID.trim() ? { thread_id: form.threadID.trim() } : {}) }
  }
  return {
    address,
    type: form.type,
    app_id: form.appID.trim(),
    ...(kind.value === 'dingtalk' ? { robot_code: form.robotCode.trim() } : {}),
  }
})
const destinationChanged = computed(() => {
  const previous = props.row.destination
  const next = destination.value
  return !previous || next.address !== previous.address || next.type !== previous.type ||
    next.app_id !== previous.app_id || next.robot_code !== previous.robot_code || next.thread_id !== previous.thread_id
})
const canSave = computed(() => {
  if (urlMode.value) {
    return Boolean(endpoint.value.trim() || props.row.configured && (credential.value.trim() || clearSecret.value))
  }
  const current = destination.value
  return Boolean(current.address && (telegram.value || current.app_id) &&
    (kind.value !== 'dingtalk' || current.robot_code) &&
    (credential.value.trim() || props.row.secret_configured) &&
    (destinationChanged.value || credential.value.trim()))
})

function submit() {
  if (!canSave.value || props.busy) return
  const config: UserWebhookUpdate = { enabled: props.row.configured ? props.row.enabled : true }
  if (urlMode.value) {
    if (endpoint.value.trim()) config.url = endpoint.value.trim()
    if (supportsSignature.value && clearSecret.value) config.signing_secret = ''
    else if (supportsSignature.value && credential.value.trim()) config.signing_secret = credential.value.trim()
  } else {
    if (destinationChanged.value) config.destination = destination.value
    if (credential.value.trim()) config.credential = credential.value.trim()
  }
  emit('save', config)
}
</script>

<template>
  <AntModal
    :open="open"
    :title="t(row.configured ? 'profile.webhooks.editChannel' : 'profile.webhooks.configureChannel', { name: copy('channels.' + kind) })"
    :width="490"
    :mask-closable="false"
    :closable="!busy"
    :keyboard="!busy"
    :after-close="() => emit('closed')"
    centered
    destroy-on-close
    @cancel="emit('cancel')"
  >
    <form :id="formId" class="profile-push-form" novalidate @submit.prevent="submit">
      <div v-if="urlMode" class="profile-push-field">
        <label :for="formId + '-endpoint'">{{ copy('url') }}</label>
        <AntInputPassword :id="formId + '-endpoint'" v-model:value="endpoint" :maxlength="2048" :disabled="busy"
          autocomplete="off" :placeholder="row.configured ? copy('keepURL') : 'https://'" />
      </div>

      <template v-else-if="!telegram">
        <div class="profile-push-field">
          <label :for="formId + '-app'">{{ kind === 'dingtalk' ? 'App Key' : 'App ID' }}</label>
          <AntInput :id="formId + '-app'" v-model:value="form.appID" :maxlength="256" :disabled="busy" autocomplete="off" />
        </div>
        <div v-if="kind === 'dingtalk'" class="profile-push-field">
          <label :for="formId + '-robot'">{{ copy('robotCode') }}</label>
          <AntInput :id="formId + '-robot'" v-model:value="form.robotCode" :maxlength="256" :disabled="busy" autocomplete="off" />
        </div>
      </template>

      <div v-if="!urlMode || supportsSignature" class="profile-push-field">
        <label :for="formId + '-credential'">{{ copy(secretLabel) }}</label>
        <AntInputPassword :id="formId + '-credential'" v-model:value="credential" :maxlength="512"
          :disabled="busy || clearSecret" autocomplete="off"
          :placeholder="row.secret_configured ? copy('keepSecret') : supportsSignature ? copy('optional') : undefined" />
        <AntCheckbox v-if="supportsSignature && row.secret_configured" v-model:checked="clearSecret" :disabled="busy">
          {{ copy('removeSecret') }}
        </AntCheckbox>
      </div>

      <div v-if="!urlMode" class="profile-push-target" :class="{ 'is-telegram': telegram }">
        <div v-if="!telegram" class="profile-push-field">
          <label :for="formId + '-target-type'">{{ copy('targetType') }}</label>
          <AntSelect :id="formId + '-target-type'" v-model:value="form.type" :options="targetOptions" :disabled="busy" />
        </div>
        <div class="profile-push-field">
          <label :for="formId + '-address'">{{ addressLabel }}</label>
          <AntInput :id="formId + '-address'" v-model:value="form.address" :maxlength="256" :disabled="busy"
            autocomplete="off" :placeholder="telegram ? copy('telegramChatHint') : undefined" />
        </div>
        <div v-if="telegram" class="profile-push-field">
          <label :for="formId + '-thread'">{{ copy('telegramThread') }}</label>
          <AntInput :id="formId + '-thread'" v-model:value="form.threadID" :maxlength="19" :disabled="busy"
            autocomplete="off" inputmode="numeric" :placeholder="copy('optional')" />
        </div>
      </div>
    </form>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('cancel')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" :form="formId" :loading="busy" :disabled="!canSave">
        {{ t('common.save') }}
      </AntButton>
    </template>
  </AntModal>
</template>

<style scoped>
.profile-push-form { display: grid; gap: 13px; padding-block: 5px; }
.profile-push-field { display: grid; min-width: 0; gap: 5px; }
.profile-push-field > label { color: var(--ikun-text); font-size: 13px; }
.profile-push-target { display: grid; grid-template-columns: minmax(106px, auto) minmax(0, 1fr); gap: 8px 12px; }
.profile-push-target.is-telegram { grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); }

@media (max-width: 430px) {
  .profile-push-target, .profile-push-target.is-telegram { grid-template-columns: minmax(0, 1fr); }
}
</style>
