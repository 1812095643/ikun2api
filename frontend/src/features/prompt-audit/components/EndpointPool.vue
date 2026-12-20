<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiOutlined, DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AuditConfirmDrawer from '@/components/admin/business/AuditConfirmDrawer.vue'
import type { PromptAuditEndpointDraft, PromptProbeResult } from '../types'
import { cloneData, createDefaultEndpoint } from '../viewModel'

const props = defineProps<{
  endpoints: PromptAuditEndpointDraft[]
  probeResults: Record<string, PromptProbeResult>
  probingIds: string[]
  disabled?: boolean
}>()
const emit = defineEmits<{
  (event: 'update:endpoints', value: PromptAuditEndpointDraft[]): void
  (event: 'probe', endpoint: PromptAuditEndpointDraft): void
}>()
const { t } = useI18n()
const editing = ref<PromptAuditEndpointDraft | null>(null)
const editingIndex = ref(-1)
const removing = ref<PromptAuditEndpointDraft | null>(null)

function openCreate() {
  editingIndex.value = -1
  editing.value = createDefaultEndpoint(props.endpoints.length + 1)
}
function openEdit(endpoint: PromptAuditEndpointDraft) {
  editingIndex.value = props.endpoints.findIndex((item) => item.id === endpoint.id)
  editing.value = cloneData(endpoint)
}
function closeEditor() {
  editing.value = null
  editingIndex.value = -1
}
function saveEditor() {
  if (!editing.value?.id.trim() || !editing.value.name.trim() || !editing.value.base_url.trim()) return
  const next = props.endpoints.map((item) => cloneData(item))
  const value = cloneData(editing.value)
  if (value.clear_token) value.token = ''
  if (editingIndex.value < 0) next.push(value)
  else next.splice(editingIndex.value, 1, value)
  emit('update:endpoints', next)
  closeEditor()
}
function toggleEndpoint(id: string) {
  emit('update:endpoints', props.endpoints.map((item) => item.id === id ? { ...item, enabled: !item.enabled } : cloneData(item)))
}
function removeEndpoint() {
  if (!removing.value) return
  emit('update:endpoints', props.endpoints.filter((item) => item.id !== removing.value?.id).map(item => cloneData(item)))
  removing.value = null
}
function hasCredential(endpoint: PromptAuditEndpointDraft): boolean {
  return Boolean(endpoint.token.trim() || (endpoint.has_token && !endpoint.clear_token))
}
function credentialInvalid(endpoint: PromptAuditEndpointDraft): boolean {
  return endpoint.token_status === 'invalid' && !endpoint.token.trim() && !endpoint.clear_token
}
</script>

<template>
  <section class="audit-section">
    <div class="audit-actions justify-between">
      <h3>{{ t('admin.promptAudit.pool.title') }}</h3>
      <AntButton data-test="add-endpoint" :disabled="disabled" @click="openCreate">
        <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.promptAudit.pool.add') }}
      </AntButton>
    </div>
    <AntEmpty v-if="!endpoints.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.promptAudit.pool.empty')" />
    <div v-else class="audit-node-list">
      <article v-for="endpoint in endpoints" :key="endpoint.id" class="audit-node" :data-test="'endpoint-' + endpoint.id">
        <div class="audit-node-primary">
          <AntSwitch size="small" :checked="endpoint.enabled" :disabled="disabled"
            :aria-label="t('admin.promptAudit.pool.toggleNode', { name: endpoint.name })" @change="toggleEndpoint(endpoint.id)" />
          <div class="min-w-0">
            <AntButton type="link" class="audit-plain-link" :disabled="disabled" @click="openEdit(endpoint)">{{ endpoint.name }}</AntButton>
            <small class="audit-cell-meta" :title="endpoint.base_url">{{ endpoint.base_url }}</small>
          </div>
        </div>
        <div class="min-w-0 audit-wrap">
          {{ endpoint.model }}
          <small class="audit-cell-meta">{{ endpoint.timeout_ms }} ms · {{ endpoint.input_limit }}</small>
          <AntTag :color="credentialInvalid(endpoint) ? 'error' : hasCredential(endpoint) ? 'success' : 'default'">
            {{ credentialInvalid(endpoint) ? t('admin.promptAudit.pool.invalid') : hasCredential(endpoint) ? t('admin.promptAudit.pool.configured') : t('admin.promptAudit.pool.missing') }}
          </AntTag>
        </div>
        <div class="audit-row-actions">
          <AntButton type="text" class="audit-row-action" :disabled="disabled" :loading="probingIds.includes(endpoint.id)" @click="$emit('probe', endpoint)">
            <template #icon><ApiOutlined aria-hidden="true" /></template>{{ t('admin.promptAudit.pool.probe') }}
          </AntButton>
          <AntButton type="text" class="audit-row-action" :disabled="disabled" @click="openEdit(endpoint)">
            <template #icon><EditOutlined aria-hidden="true" /></template>{{ t('common.edit') }}
          </AntButton>
          <AntButton type="text" danger class="audit-row-action" :disabled="disabled" @click="removing = endpoint">
            <template #icon><DeleteOutlined aria-hidden="true" /></template>{{ t('common.delete') }}
          </AntButton>
        </div>
        <AntAlert v-if="probingIds.includes(endpoint.id)" type="info" show-icon class="audit-node-result" :message="t('admin.promptAudit.pool.probeProgress')" />
        <AntAlert v-else-if="probeResults[endpoint.id]" :type="probeResults[endpoint.id].ok ? 'success' : 'error'" show-icon class="audit-node-result"
          :message="[t('admin.promptAudit.pool.probeResult', { status: probeResults[endpoint.id].status, http: probeResults[endpoint.id].http_status || '—', latency: probeResults[endpoint.id].latency_ms }), probeResults[endpoint.id].message].filter(Boolean).join(' · ')" />
      </article>
    </div>
    <BusinessDrawer :open="Boolean(editing)" :title="editingIndex < 0 ? t('admin.promptAudit.pool.add') : t('admin.promptAudit.pool.edit')" :width="620" class="audit-drawer" @close="closeEditor">
      <form v-if="editing" id="prompt-endpoint-form" class="grid gap-3 sm:grid-cols-2" @submit.prevent="saveEditor">
        <label class="audit-field">
          <span>{{ t('admin.promptAudit.pool.name') }}</span>
          <AntInput v-model:value="editing.name" class="w-full" required :aria-label="t('admin.promptAudit.pool.name')" />
        </label>
        <label class="audit-field">
          <span>{{ t('admin.promptAudit.pool.id') }}</span>
          <AntInput v-model:value="editing.id" class="w-full" required :disabled="editingIndex >= 0" :aria-label="t('admin.promptAudit.pool.id')" />
        </label>
        <label class="audit-field sm:col-span-2">
          <span>{{ t('admin.promptAudit.pool.baseUrl') }}</span>
          <AntInput v-model:value="editing.base_url" class="w-full" required inputmode="url" :aria-label="t('admin.promptAudit.pool.baseUrl')" />
        </label>
        <label class="audit-field sm:col-span-2">
          <span>{{ t('admin.promptAudit.pool.apiKey') }}</span>
          <AntInput v-model:value="editing.token" class="w-full" type="password" :disabled="editing.clear_token" autocomplete="new-password" :placeholder="editing.has_token ? (editing.token_status === 'invalid' ? t('admin.promptAudit.pool.reenterSecret') : t('admin.promptAudit.pool.keepSecret')) : ''" :aria-label="t('admin.promptAudit.pool.apiKey')" />
          <span class="block text-xs text-gray-500 dark:text-dark-400">{{ t('admin.promptAudit.pool.secretHint') }}</span>
        </label>
        <AntCheckbox v-if="editing.has_token" v-model:checked="editing.clear_token" class="sm:col-span-2" :aria-label="t('admin.promptAudit.pool.clearSecret')">
          {{ t('admin.promptAudit.pool.clearSecret') }}
        </AntCheckbox>
        <label class="audit-field sm:col-span-2">
          <span>{{ t('admin.promptAudit.pool.model') }}</span>
          <AntInput v-model:value="editing.model" class="w-full" :aria-label="t('admin.promptAudit.pool.model')" />
        </label>
        <label class="audit-field">
          <span>{{ t('admin.promptAudit.pool.timeout') }}</span>
          <AntInput v-model:value.number="editing.timeout_ms" class="w-full" type="number" min="100" max="30000" required :aria-label="t('admin.promptAudit.pool.timeout')" />
        </label>
        <label class="audit-field">
          <span>{{ t('admin.promptAudit.pool.inputLimit') }}</span>
          <AntInput v-model:value.number="editing.input_limit" class="w-full" type="number" min="128" max="100000" required :aria-label="t('admin.promptAudit.pool.inputLimit')" />
        </label>
      </form>
      <template #footer>
          <AntButton @click="closeEditor">{{ t('common.cancel') }}</AntButton>
          <AntButton type="primary" html-type="submit" form="prompt-endpoint-form" data-test="save-endpoint">{{ t('common.save') }}</AntButton>
      </template>
    </BusinessDrawer>
    <AuditConfirmDrawer :open="!!removing" :title="t('common.delete')"
      :message="t('admin.promptAudit.pool.deleteConfirm', { name: removing?.name })" :confirm-text="t('common.delete')"
      @close="removing = null" @confirm="removeEndpoint" />
  </section>
</template>
