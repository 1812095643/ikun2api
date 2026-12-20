<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import UserRequestAuditTranscript from '@/components/admin/UserRequestAuditTranscript.vue'
import type { useUserRequestAudit } from './useUserRequestAudit'
import { formatAuditTime } from './auditDisplay'

const props = defineProps<{ workspace: ReturnType<typeof useUserRequestAudit>; active: boolean }>()
const { t } = useI18n()
const {
  expandedConversationID, conversation, conversationLoading, conversationError, conversationMoreLoading, conversationWindow,
  closeConversation, loadConversation, loadPreviousConversation, loadMoreConversation, detail, detailVisible, detailLoading, detailKeys,
  openDetail, closeDetail, protocolLabel,
} = props.workspace
const timeKeys = new Set(['created_at', 'updated_at', 'expires_at'])
const fields = computed(() => {
  const row = detail.value
  if (!row) return []
  return detailKeys.map(key => {
    const entry = row[key]
    const value = typeof entry === 'object' && entry != null ? JSON.stringify(entry) : entry ?? '—'
    return {
      key,
      value: timeKeys.has(key) ? formatAuditTime(String(entry ?? '')) : key === 'protocol' ? protocolLabel(String(value)) : value,
    }
  })
})
</script>
<template>
  <BusinessDrawer :open="active && expandedConversationID !== null" :width="940" class="audit-drawer"
    :title="t('admin.userRequestAudit.conversationReader') + (conversation?.user_label ? ' · ' + conversation.user_label : '')" @close="closeConversation">
    <UserRequestAuditTranscript :conversation="conversation" :loading="conversationLoading" :error="conversationError"
      :loading-more="conversationMoreLoading" :window-size="conversationWindow"
      @retry="expandedConversationID !== null && loadConversation(expandedConversationID)" @load-more="loadMoreConversation" @load-previous="loadPreviousConversation" />
    <template #footer>
      <AntButton :disabled="expandedConversationID === null" @click="expandedConversationID !== null && openDetail(expandedConversationID)">{{ t('admin.userRequestAudit.detail') }}</AntButton>
      <AntButton @click="closeConversation">{{ t('common.close') }}</AntButton>
    </template>
  </BusinessDrawer>
  <BusinessDrawer :open="active && detailVisible" :width="840" class="audit-drawer" :title="t('admin.userRequestAudit.detail')" @close="closeDetail">
    <div v-if="detailLoading" class="audit-loading"><AntSpin :tip="t('common.loading')" /></div>
    <div v-else-if="detail" class="audit-drawer-stack">
      <dl class="audit-facts">
        <div v-for="field in fields" :key="field.key">
          <dt>{{ t('admin.userRequestAudit.detailFields.' + field.key) }}</dt><dd>{{ field.value }}</dd>
        </div>
      </dl>
      <AntAlert v-if="detail.request_chatml || detail.response_chatml" type="warning" show-icon :message="t('admin.userRequestAudit.sensitivity')" />
      <section v-if="detail.request_chatml" class="audit-section">
        <h3>{{ t('admin.userRequestAudit.requestChatml') }}</h3><pre class="audit-code">{{ detail.request_chatml }}</pre>
      </section>
      <section v-if="detail.response_chatml" class="audit-section">
        <h3>{{ t('admin.userRequestAudit.responseChatml') }}</h3><pre class="audit-code">{{ detail.response_chatml }}</pre>
      </section>
    </div>
    <template #footer>
      <AntButton v-if="detail" @click="loadConversation(detail.id)">{{ t('admin.userRequestAudit.readConversation') }}</AntButton>
      <AntButton @click="closeDetail">{{ t('common.close') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
