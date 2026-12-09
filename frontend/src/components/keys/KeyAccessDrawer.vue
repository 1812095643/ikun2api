<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import type { ApiKey } from '@/types'
import UseKeyModal from './UseKeyModal.vue'
import KeyAgentGuide from './KeyAgentGuide.vue'
import CcSwitchImportDialog from './CcSwitchImportDialog.vue'
import MagpieImportDialog from './MagpieImportDialog.vue'
import { getMagpieFormats } from '@/utils/magpieImport'
import { getCcSwitchClients, type CcSwitchClientType } from '@/utils/ccswitchImport'
import ApiKeyCopyCell from './ApiKeyCopyCell.vue'
import { maskApiKey } from '@/utils/maskApiKey'
import { useClipboard } from '@/composables/useClipboard'
import ccSwitchIcon from '@/assets/icons/client-import/cc-switch.svg'
import magpieIcon from '@/assets/icons/client-import/magpie.svg'

const props = defineProps<{ apiKey: ApiKey; baseUrl: string; siteName: string; hideOneClick?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const mode = shallowRef('manual')
const app = shallowRef('ccswitch')
const preferredClient = shallowRef<CcSwitchClientType>()
const modes = computed(() => [
  { value: 'manual', label: t('keys.access.manual') },
  ...(!props.hideOneClick ? [{ value: 'one-click', label: t('keys.access.oneClick') }] : []),
  { value: 'guide', label: t('keys.access.guide.title') },
])
const magpieAvailable = computed(() => getMagpieFormats(props.apiKey.group ?? null).length > 0)
const ccSwitchAvailable = computed(() => getCcSwitchClients(props.apiKey.group ?? null).length > 0)
watch(() => props.apiKey.id, () => { mode.value = 'manual'; app.value = 'ccswitch'; preferredClient.value = undefined })
watch(() => props.hideOneClick, hidden => { if (hidden && mode.value === 'one-click') mode.value = 'manual' })
function openClientImport(client: CcSwitchClientType) {
  if (props.hideOneClick) return
  preferredClient.value = client
  app.value = 'ccswitch'
  mode.value = 'one-click'
}
</script>

<template>
  <AntDrawer open :title="t('keys.access.action')" root-class-name="keys-drawer keys-access-drawer"
    width="min(100%, 760px)" :body-style="{ padding: '0 20px 20px' }" @close="emit('close')">
    <div class="keys-access-head">
      <div class="keys-access-identity">
        <strong>{{ apiKey.name }}</strong>
        <ApiKeyCopyCell :preview="maskApiKey(apiKey.key)" :copied="copied" show-copy
          @copy="copyToClipboard(apiKey.key, t('keys.copied'))" />
      </div>
      <AntSegmented v-model:value="mode" class="keys-access-modes" :options="modes" :aria-label="t('keys.access.action')" block />
    </div>
    <AntAlert v-if="apiKey.status !== 'active'" type="warning" show-icon :message="t('keys.access.inactive')" class="keys-access-alert" />
    <AntAlert v-if="!apiKey.group && mode === 'one-click'" type="info" show-icon :message="t('keys.access.ungrouped')" class="keys-access-alert" />
    <UseKeyModal v-if="mode === 'manual'" embedded :show="true" :api-key="apiKey.key" :base-url="baseUrl"
      :platform="apiKey.group?.platform ?? null" :claude-code-only="apiKey.group?.claude_code_only ?? false"
      :allow-messages-dispatch="apiKey.group?.allow_messages_dispatch ?? false" />
    <KeyAgentGuide v-else-if="mode === 'guide'" :api-key="apiKey" :base-url="baseUrl" :allow-import="!hideOneClick" @import="openClientImport" />
    <template v-else>
      <AntTabs v-model:active-key="app" class="keys-import-apps">
        <AntTabPane key="ccswitch">
          <template #tab><span class="keys-import-app-label"><img :src="ccSwitchIcon" alt="" />CC Switch</span></template>
        </AntTabPane>
        <AntTabPane key="magpie" :disabled="!magpieAvailable">
          <template #tab><span class="keys-import-app-label"><img :src="magpieIcon" alt="" />Magpie</span></template>
        </AntTabPane>
      </AntTabs>
      <CcSwitchImportDialog v-if="app === 'ccswitch' && ccSwitchAvailable" embedded :preferred-client="preferredClient" :api-key="apiKey" :base-url="baseUrl" :site-name="siteName" />
      <MagpieImportDialog v-else-if="app === 'magpie' && magpieAvailable" embedded :api-key="apiKey" :base-url="baseUrl" :site-name="siteName" />
      <AntAlert v-else type="info" :message="t('keys.access.importUnavailable')" show-icon />
    </template>
    <AntCollapse class="keys-access-troubleshooting" ghost>
      <AntCollapsePanel key="help" :header="t('keys.access.troubleshooting')">
        <p>{{ t('keys.access.troubleshootingHint') }}</p>
      </AntCollapsePanel>
    </AntCollapse>
  </AntDrawer>
</template>

<style scoped>
.keys-access-head { position: sticky; inset-block-start: 0; z-index: 5; display: grid; gap: 14px; padding-block: 14px; border-bottom: 1px solid var(--ikun-line); margin-block-end: 16px; background: var(--ikun-panel); }
.keys-access-identity { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px; font-size: 13px; }
.keys-access-identity strong { max-width: 100%; overflow-wrap: anywhere; font-weight: 500; }
.keys-access-modes { max-width: 100%; }
.keys-access-alert { margin-block-end: 12px; }
.keys-import-apps :deep(.ant-tabs-content-holder) { display: none; }
.keys-import-app-label { display: inline-flex; align-items: center; gap: 7px; }
.keys-import-app-label img { width: 20px; height: 20px; object-fit: contain; }
:global(.dark .keys-import-app-label img[src*='magpie']) { filter: invert(1); }
.keys-access-troubleshooting { margin-block-start: 20px; border-block-start: 1px solid var(--ikun-line); }
.keys-access-troubleshooting :deep(.ant-collapse-header) { padding-inline: 0; font-size: 13px; }
.keys-access-troubleshooting :deep(.ant-collapse-content-box) { padding: 0 !important; color: var(--ikun-muted); line-height: 1.8; font-size: 13px; }
</style>
