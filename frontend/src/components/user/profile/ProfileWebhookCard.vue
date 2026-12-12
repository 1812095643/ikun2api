<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { ApiOutlined, DingdingOutlined, EditOutlined, MessageOutlined, QqOutlined, SendOutlined, WechatOutlined } from '@ant-design/icons-vue'
import {
  listNotifyWebhooks,
  removeNotifyWebhook,
  testNotifyWebhook,
  updateNotifyWebhook,
  type UserWebhookKind,
  type UserWebhookStatus,
  type UserWebhookUpdate,
} from '@/api/user'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import ProfileWebhookEditor from './ProfileWebhookEditor.vue'

defineProps<{ siteEnabled: boolean; balanceEnabled: boolean }>()
const { t } = useI18n()
const appStore = useAppStore()
const statuses = shallowRef<UserWebhookStatus[]>([])
const loading = shallowRef(false)
const loadFailed = shallowRef(false)
const editing = shallowRef<UserWebhookKind>()
const editorOpen = shallowRef(false)
const request = shallowRef<{ kind: UserWebhookKind; action: 'save' | 'send' | 'remove' | 'toggle' }>()
const editingRow = computed(() => statuses.value.find(row => row.kind === editing.value))
const channelIcons = {
  telegram: SendOutlined,
  dingtalk: DingdingOutlined,
  feishu_webhook: MessageOutlined,
  feishu_app: MessageOutlined,
  lark_webhook: MessageOutlined,
  lark_app: MessageOutlined,
  wecom: WechatOutlined,
  qq: QqOutlined,
  webhook: ApiOutlined,
}

function openEditor(kind: UserWebhookKind) {
  editing.value = kind
  editorOpen.value = true
}

function closeEditor() {
  editorOpen.value = false
}

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    statuses.value = await listNotifyWebhooks()
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

function setRow(status: UserWebhookStatus) {
  statuses.value = statuses.value.map(row => row.kind === status.kind ? status : row)
}

async function act(kind: UserWebhookKind, action: NonNullable<typeof request.value>['action'], run: () => Promise<void>) {
  if (request.value) return
  request.value = { kind, action }
  try {
    await run()
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('profile.webhooks.actionFailed')))
  } finally {
    request.value = undefined
  }
}

function save(kind: UserWebhookKind, config: UserWebhookUpdate) {
  return act(kind, 'save', async () => {
    setRow(await updateNotifyWebhook(kind, config))
    closeEditor()
    appStore.showSuccess(t('profile.webhooks.saved'))
  })
}

function toggle(kind: UserWebhookKind, enabled: boolean) {
  return act(kind, 'toggle', async () => {
    setRow(await updateNotifyWebhook(kind, { enabled }))
  })
}

function sendTest(kind: UserWebhookKind) {
  return act(kind, 'send', async () => {
    await testNotifyWebhook(kind)
    appStore.showSuccess(t('profile.webhooks.testSent'))
  })
}

function remove(kind: UserWebhookKind) {
  return act(kind, 'remove', async () => {
    await removeNotifyWebhook(kind)
    setRow({ kind, configured: false, secret_configured: false, enabled: false })
    if (editing.value === kind) editing.value = undefined
    appStore.showSuccess(t('profile.webhooks.removed'))
  })
}

onMounted(load)
</script>

<template>
  <section class="profile-surface profile-webhooks" aria-labelledby="profile-webhooks-heading">
    <header class="profile-section-head">
      <div>
        <h2 id="profile-webhooks-heading" class="profile-section-title">{{ t('profile.webhooks.title') }}</h2>
        <p class="profile-section-description">
          {{ t(!siteEnabled ? 'profile.webhooks.siteDisabled' : !balanceEnabled ? 'profile.webhooks.balanceDisabled' : 'profile.webhooks.description') }}
        </p>
      </div>
    </header>
    <div class="profile-webhook-content" :aria-busy="loading">
      <div v-if="loading" class="profile-webhook-loading"><AntSpin size="small" /></div>
      <AntAlert v-else-if="loadFailed" :message="t('profile.webhooks.loadFailed')" type="warning" show-icon>
        <template #action><AntButton size="small" @click="load">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <div v-for="row in statuses" v-else :key="row.kind" class="profile-webhook-item">
        <div class="profile-webhook-row">
          <div class="profile-webhook-name">
            <component :is="channelIcons[row.kind]" aria-hidden="true" />
            <h3>{{ t(`profile.webhooks.channels.${row.kind}`) }}</h3>
            <AntTag v-if="!row.configured">{{ t('profile.webhooks.unconfigured') }}</AntTag>
          </div>
          <div class="profile-form-actions profile-webhook-actions">
            <AntSwitch
              v-if="row.configured"
              size="small"
              :checked="row.enabled"
              :disabled="!!request"
              :loading="request?.kind === row.kind && request.action === 'toggle'"
              :aria-label="t('profile.webhooks.enabled', { name: t(`profile.webhooks.channels.${row.kind}`) })"
              @change="toggle(row.kind, $event === true)"
            />
            <AntButton
              size="small"
              :type="row.configured ? 'text' : 'default'"
              :disabled="!!request"
              aria-haspopup="dialog"
              :aria-label="t(row.configured ? 'profile.webhooks.editChannel' : 'profile.webhooks.configureChannel', { name: t(`profile.webhooks.channels.${row.kind}`) })"
              @click="openEditor(row.kind)"
            >
              <template #icon><EditOutlined /></template>
              {{ t(row.configured ? 'common.edit' : 'profile.webhooks.configure') }}
            </AntButton>
            <template v-if="row.configured">
              <AntButton
                size="small" type="text" :disabled="!!request"
                :loading="request?.kind === row.kind && request.action === 'send'" @click="sendTest(row.kind)"
              >
                <template #icon><SendOutlined /></template>
                {{ t('profile.webhooks.sendTest') }}
              </AntButton>
              <AntPopconfirm
                :title="t('profile.webhooks.removeConfirm')"
                :ok-text="t('common.delete')"
                :cancel-text="t('common.cancel')"
                @confirm="remove(row.kind)"
              >
                <AntButton size="small" type="text" danger :disabled="!!request">{{ t('common.delete') }}</AntButton>
              </AntPopconfirm>
            </template>
          </div>
        </div>
      </div>
    </div>
    <ProfileWebhookEditor
      v-if="editingRow"
      :key="editingRow.kind"
      :open="editorOpen"
      :row="editingRow"
      :busy="request?.action === 'save'"
      @save="save(editingRow.kind, $event)"
      @cancel="closeEditor"
      @closed="!editorOpen && (editing = undefined)"
    />
  </section>
</template>
