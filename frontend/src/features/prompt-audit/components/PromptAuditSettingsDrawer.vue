<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import type { PromptAuditDraft, PromptAuditEndpointDraft, PromptAuditGroup, PromptProbeResult } from '../types'
import EndpointPool from './EndpointPool.vue'
import PolicyPanel from './PolicyPanel.vue'

const props = defineProps<{
  open: boolean; draft: PromptAuditDraft | null; groups: PromptAuditGroup[]
  probeResults: Record<string, PromptProbeResult>; probingIds: string[]
  configurationError: string; groupsError: string
  loading: boolean; saving: boolean; confirming: boolean; dirty: boolean
}>()
const emit = defineEmits<{
  close: []; retry: []; reset: []; save: []; 'update:draft': [draft: PromptAuditDraft]
  enabled: [value: boolean]; blocking: [value: boolean]; probe: [endpoint: PromptAuditEndpointDraft]
}>()
const { t } = useI18n()
function patch(value: Partial<PromptAuditDraft>) {
  if (props.draft) emit('update:draft', { ...props.draft, ...value })
}
</script>

<template>
  <BusinessDrawer :open="open" :title="t('nav.promptAudit') + ' · ' + t('admin.promptAudit.tabs.config')" :width="880"
    :busy="saving || confirming" class="audit-drawer" @close="$emit('close')">
    <AntAlert v-if="configurationError" type="error" show-icon :message="configurationError">
      <template #action><AntButton size="small" :loading="loading" @click="$emit('retry')">{{ t('admin.promptAudit.actions.retry') }}</AntButton></template>
    </AntAlert>
    <div v-else-if="loading && !draft" class="audit-loading"><AntSpin :tip="t('common.loading')" /></div>
    <fieldset v-else-if="draft" class="audit-drawer-stack" :disabled="saving || confirming">
      <section class="audit-section">
        <div class="audit-fields prompt-audit-switches">
          <label class="audit-toggle-line">
            <span>{{ t('admin.promptAudit.saveBar.enabled') }}</span>
            <AntSwitch :checked="draft.enabled" :disabled="saving || confirming" data-test="enabled-toggle"
              :aria-label="t('admin.promptAudit.saveBar.enabled')" @update:checked="$emit('enabled', $event === true)" />
          </label>
          <label class="audit-toggle-line">
            <span>{{ t('admin.promptAudit.saveBar.blocking') }}</span>
            <AntSwitch :checked="draft.blocking_enabled" :disabled="!draft.enabled || saving || confirming" data-test="blocking-toggle"
              :aria-label="t('admin.promptAudit.saveBar.blocking')" @update:checked="$emit('blocking', $event === true)" />
          </label>
          <label class="audit-toggle-line">
            <span>{{ t('admin.promptAudit.saveBar.blockingLatestTurnOnly') }}</span>
            <AntSwitch :checked="draft.blocking_latest_turn_only" :disabled="!draft.enabled || !draft.blocking_enabled || saving || confirming"
              data-test="blocking-latest-turn-only-toggle" :aria-label="t('admin.promptAudit.saveBar.blockingLatestTurnOnly')"
              @update:checked="patch({ blocking_latest_turn_only: $event === true })" />
          </label>
          <label class="audit-toggle-line">
            <span>{{ t('admin.promptAudit.saveBar.storePass') }}</span>
            <AntSwitch :checked="draft.store_pass_events" :disabled="saving || confirming" data-test="store-pass-toggle"
              :aria-label="t('admin.promptAudit.saveBar.storePass')" @update:checked="patch({ store_pass_events: $event === true })" />
          </label>
        </div>
      </section>
      <EndpointPool :endpoints="draft.endpoints" :probe-results="probeResults" :probing-ids="probingIds" :disabled="saving || confirming"
        @update:endpoints="patch({ endpoints: $event })" @probe="$emit('probe', $event)" />
      <AntAlert v-if="groupsError" type="warning" show-icon :message="groupsError" />
      <PolicyPanel :draft="draft" :groups="groups" :disabled="saving || confirming" @update:draft="$emit('update:draft', $event)" />
    </fieldset>
    <template #footer>
      <div v-if="draft" class="audit-footer-status">
        <AntTag :color="dirty ? 'warning' : 'default'">{{ t(dirty ? 'admin.promptAudit.saveBar.dirty' : 'admin.promptAudit.saveBar.synced') }}</AntTag>
        <small class="audit-form-note">{{ t('admin.promptAudit.configVersion', { version: draft.config_version }) }}</small>
      </div>
      <AntButton :disabled="!dirty || saving || probingIds.length > 0" @click="$emit('reset')">{{ t('common.reset') }}</AntButton>
      <AntButton type="primary" :disabled="!draft || !dirty || probingIds.length > 0" :loading="saving"
        data-test="save-config" @click="$emit('save')">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
