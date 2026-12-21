<template>
  <SettingsSectionCard :title="t('adminAccessKeys.title')" :description="t('adminAccessKeys.authorizationHint')">
    <template #actions>
      <AntButton :loading="loading" :disabled="busy" @click="load">{{ t('adminAccessKeys.refresh') }}</AntButton>
      <AntButton type="primary" data-test="create" :disabled="busy || loading || !loaded" @click="edit()">{{ t('adminAccessKeys.create') }}</AntButton>
    </template>
    <div class="space-y-3">
      <AntAlert type="warning" show-icon :message="t('adminAccessKeys.sharedAccountWarning')" />
      <AntAlert v-if="error" type="error" show-icon :message="error" data-test="key-error" />
      <AntAlert v-if="notice" type="success" show-icon role="status" :message="notice" />
      <AntAlert v-if="secret" type="warning" show-icon :message="t('adminAccessKeys.secretWarning')">
        <template #description>
          <code class="my-2 block select-all break-all">{{ secret }}</code>
          <div class="settings-card-actions">
            <AntButton size="small" @click="copySecret">{{ t('adminAccessKeys.copySecret') }}</AntButton>
            <AntButton size="small" data-test="dismiss-secret" @click="secret = ''">{{ t('adminAccessKeys.dismissSecret') }}</AntButton>
          </div>
        </template>
      </AntAlert>

      <div v-if="loading" class="py-3 text-center"><AntSpin :tip="t('adminAccessKeys.loading')" /></div>
      <article v-for="item in items" :key="item.id" data-settings-search-exclude class="settings-subpanel space-y-2">
        <div class="settings-control-row">
          <strong>{{ item.name }}</strong><code>{{ item.key_prefix }}…</code>
          <AntTag class="m-0" :color="item.enabled && !item.revoked_at ? 'blue' : undefined">{{ status(item) }}</AntTag>
        </div>
        <p class="settings-hint">{{ item.description || t('adminAccessKeys.noDescription') }} · {{ t('adminAccessKeys.expires', { value: item.expires_at || t('adminAccessKeys.never') }) }}</p>
        <p class="settings-hint">{{ t('adminAccessKeys.lastUsed', { value: item.last_used_at || t('adminAccessKeys.neverUsed') }) }} {{ item.last_used_ip }}</p>
        <div class="space-y-1 settings-hint" :aria-label="t('adminAccessKeys.summaryLabel')">
          <AntTag v-if="item.policy.full_access" color="error">{{ t('adminAccessKeys.fullAccessLabel') }}</AntTag>
          <p>{{ t('adminAccessKeys.summary', { globals: item.policy.global_permissions.length, rules: item.policy.rules.length }) }}</p>
          <p v-for="(rule, index) in item.policy.rules" :key="index">{{ t('adminAccessKeys.ruleLine', { index: index + 1, summary: ruleSummary(rule) }) }}</p>
        </div>
        <div v-if="!item.revoked_at" class="settings-card-actions">
          <AntButton size="small" :disabled="busy" @click="edit(item)">{{ t('adminAccessKeys.editPermissions') }}</AntButton>
          <AntButton size="small" :disabled="busy" @click="toggle(item)">{{ item.enabled ? t('adminAccessKeys.disable') : t('adminAccessKeys.enable') }}</AntButton>
          <AntButton size="small" :disabled="busy" @click="pendingKeyAction = { item, kind: 'rotate' }">{{ t('adminAccessKeys.rotate') }}</AntButton>
          <AntButton size="small" danger :disabled="busy" @click="pendingKeyAction = { item, kind: 'revoke' }">{{ t('adminAccessKeys.revoke') }}</AntButton>
        </div>
        <AntButton v-else size="small" danger :disabled="busy" @click="pendingKeyAction = { item, kind: 'delete' }">{{ t('adminAccessKeys.deleteRecord') }}</AntButton>
      </article>

      <div v-if="draft" class="settings-divided-section space-y-4">
        <h3 class="settings-subheading">{{ editingID ? t('adminAccessKeys.editTitle') : t('adminAccessKeys.createTitle') }}</h3>
        <div class="settings-form-grid">
          <label><span class="input-label">{{ t('adminAccessKeys.name') }}</span><AntInput v-model:value="draft.name" data-test="name" :maxlength="100" /></label>
          <label><span class="input-label">{{ t('adminAccessKeys.expiration') }}</span><AntInput v-model:value="expiration" type="datetime-local" /></label>
          <label><span class="input-label">{{ t('adminAccessKeys.description') }}</span><AntTextarea v-model:value="draft.description" :rows="2" :maxlength="1000" /></label>
          <label><span class="input-label">{{ t('adminAccessKeys.allowedIps') }}</span><AntTextarea v-model:value="ips" :rows="2" placeholder="192.0.2.1&#10;2001:db8::/32" /></label>
        </div>
        <AntCheckbox v-model:checked="draft.enabled" :disabled="busy">{{ t('adminAccessKeys.enabled') }}</AntCheckbox>
        <AntAlert type="warning" show-icon :message="t('adminAccessKeys.fullAccessWarning')">
          <template #description>
            <AntCheckbox data-test="full-access" :checked="draft.policy.full_access || fullAccessPrompt" :disabled="busy"
              @update:checked="changeFullAccess">{{ t('adminAccessKeys.fullAccessLabel') }}</AntCheckbox>
            <p v-if="draft.policy.full_access" class="mt-1">{{ t('adminAccessKeys.rulesSuspended') }}</p>
          </template>
        </AntAlert>

        <fieldset :disabled="busy || !!draft.policy.full_access" class="min-w-0 space-y-3">
          <fieldset v-for="(rule, index) in draft.policy.rules" :key="index" class="settings-subpanel space-y-3">
            <legend class="px-1">{{ t('adminAccessKeys.ruleLegend', { index: index + 1 }) }}</legend>
            <div class="settings-control-row">
              <AntCheckbox v-model:checked="rule.all_groups" :disabled="rulesDisabled">{{ t('adminAccessKeys.allGroups') }}</AntCheckbox>
              <AntCheckbox v-model:checked="rule.include_ungrouped" :disabled="rulesDisabled">{{ t('adminAccessKeys.includeUngrouped') }}</AntCheckbox>
            </div>
            <div class="settings-form-grid">
              <div>
                <label class="input-label" :for="'access-key-groups-' + index">{{ t('adminAccessKeys.groups') }}</label>
                <AntSelect :id="'access-key-groups-' + index" v-model:value="rule.group_ids" :data-test="`groups-${index}`"
                  mode="multiple" :options="groupOptions(rule.group_ids)" :max-tag-count="3" option-filter-prop="label"
                  :disabled="rulesDisabled || rule.all_groups" />
              </div>
              <div>
                <label class="input-label" :for="'access-key-platforms-' + index">{{ t('adminAccessKeys.platforms') }}</label>
                <AntSelect :id="'access-key-platforms-' + index" v-model:value="rule.platforms" mode="multiple"
                  :options="CONCRETE_PLATFORM_OPTIONS" :max-tag-count="3" option-filter-prop="label" :disabled="rulesDisabled" />
              </div>
            </div>
            <div>
              <p class="input-label">{{ t('adminAccessKeys.accountTypes') }}</p>
              <div class="settings-control-row">
                <AntCheckbox v-for="type in accountTypes" :key="type" :value="type" :checked="rule.account_types.includes(type)"
                  :disabled="rulesDisabled" @update:checked="rule.account_types = toggleSelection(rule.account_types, type, $event)">{{ type }}</AntCheckbox>
              </div>
            </div>
            <div>
              <p class="input-label">{{ t('adminAccessKeys.accountOperations') }}</p>
              <div class="settings-permission-grid">
                <AntCheckbox v-for="permission in accountPermissions" :key="permission.id" :value="permission.id"
                  :disabled="rulesDisabled" :checked="rule.permissions.includes(permission.id)"
                  @update:checked="rule.permissions = toggleSelection(rule.permissions, permission.id, $event)">
                  {{ permissionLabel(permission) }} <small class="settings-muted">{{ permission.id }}</small>
                </AntCheckbox>
              </div>
            </div>
            <div v-if="groupPermissions.length" class="settings-divided-section">
              <p class="input-label">{{ t('adminAccessKeys.groupOperations') }}</p>
              <p class="settings-hint mb-2">{{ t('adminAccessKeys.modelAllowlistHint') }}</p>
              <div class="settings-permission-grid">
                <AntCheckbox v-for="permission in groupPermissions" :key="permission.id" :value="permission.id"
                  :disabled="rulesDisabled" :checked="rule.permissions.includes(permission.id)"
                  @update:checked="rule.permissions = toggleSelection(rule.permissions, permission.id, $event)">
                  {{ permissionLabel(permission) }} <small class="settings-muted">{{ permission.id }}</small>
                </AntCheckbox>
              </div>
            </div>
            <AntButton type="text" danger size="small" :disabled="rulesDisabled" @click="draft.policy.rules.splice(index, 1)">{{ t('adminAccessKeys.removeRule') }}</AntButton>
          </fieldset>
          <AntButton type="dashed" data-test="add-rule" :disabled="rulesDisabled" @click="draft.policy.rules.push(emptyRule())">{{ t('adminAccessKeys.addRule') }}</AntButton>
          <fieldset class="settings-subpanel space-y-3">
            <legend class="px-1">{{ t('adminAccessKeys.globalPermissions') }}</legend>
            <div v-for="category in globalCategories" :key="category.name" class="space-y-2">
              <p class="input-label">{{ category.name }}</p>
              <div class="settings-permission-grid">
                <AntCheckbox v-for="permission in category.permissions" :key="permission.id" :value="permission.id" :disabled="rulesDisabled"
                  :checked="draft.policy.global_permissions.includes(permission.id)"
                  @update:checked="draft.policy.global_permissions = toggleSelection(draft.policy.global_permissions, permission.id, $event)">
                  {{ permissionLabel(permission) }} <small class="settings-muted">{{ permission.id }}</small>
                </AntCheckbox>
              </div>
            </div>
          </fieldset>
        </fieldset>
        <div class="settings-card-actions justify-end">
          <AntButton :disabled="busy" @click="draft = null">{{ t('adminAccessKeys.cancel') }}</AntButton>
          <AntButton type="primary" data-test="save" :loading="busy" :disabled="busy || fullAccessPrompt" @click="save">{{ t('adminAccessKeys.save') }}</AntButton>
        </div>
      </div>
    </div>
  </SettingsSectionCard>

  <AntModal :open="fullAccessPrompt" :title="t('adminAccessKeys.fullAccessConfirmTitle')" :mask-closable="false" @cancel="cancelFullAccess">
    <AntAlert type="warning" show-icon :message="t('adminAccessKeys.fullAccessWarning')" />
    <label v-if="fullAccessPrompt" class="mt-4 block">
      <span class="input-label">{{ t('adminAccessKeys.fullAccessPhraseHint', { phrase: t('adminAccessKeys.fullAccessPhrase') }) }}</span>
      <AntInput v-model:value="fullAccessPhrase" data-test="full-access-phrase" autocomplete="off" />
    </label>
    <template #footer>
      <AntButton data-test="full-access-cancel" @click="cancelFullAccess">{{ t('adminAccessKeys.cancel') }}</AntButton>
      <AntButton type="primary" danger data-test="full-access-confirm" :disabled="fullAccessPhrase !== t('adminAccessKeys.fullAccessPhrase')"
        @click="confirmFullAccess">{{ t('adminAccessKeys.fullAccessConfirmTitle') }}</AntButton>
    </template>
  </AntModal>

  <AntModal :open="!!pendingKeyAction" :title="pendingActionLabel" :mask-closable="false"
    @cancel="pendingKeyAction = null">
    <p data-test="key-action-description" v-if="pendingKeyAction">{{ t('adminAccessKeys.' + pendingKeyAction.kind + 'Confirm', { name: pendingKeyAction.item.name }) }}</p>
    <template #footer>
      <AntButton @click="pendingKeyAction = null">{{ t('adminAccessKeys.cancel') }}</AntButton>
      <AntButton type="primary" danger data-test="confirm-key-action" @click="confirmKeyAction">{{ pendingActionLabel }}</AntButton>
    </template>
  </AntModal>
  <TotpStepUpDialog :controller="stepUp" drawer />
</template>

<script setup lang="ts">
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'

import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/admin/adminAccessKeys'
import type { AccessRule, AdminKey, AdminKeyInput, Permission } from '@/api/admin/adminAccessKeys'
import { getAllIncludingInactive } from '@/api/admin/groups'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useAdminAccessKeyPermissions } from '@/composables/useAdminAccessKeyPermissions'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'

const { t, locale } = useI18n()
const { permissionLabel, permissionCategory } = useAdminAccessKeyPermissions()
const stepUp = useStepUp()
const items = ref<AdminKey[]>([])
const permissions = ref<Permission[]>([])
const groups = ref<{ id: number; name: string }[]>([])
const loading = ref(false)
const loaded = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const secret = ref('')
const draft = ref<AdminKeyInput | null>(null)
const editingID = ref('')
const expiration = ref('')
const initialExpiration = ref('')
const ips = ref('')
const fullAccessPrompt = ref(false)
const fullAccessPhrase = ref('')
const fullAccessConfirmed = ref(false)
const rulesDisabled = computed(() => busy.value || !!draft.value?.policy.full_access)
type KeyAction = 'rotate' | 'revoke' | 'delete'
const pendingKeyAction = ref<{ item: AdminKey; kind: KeyAction } | null>(null)
const pendingActionLabel = computed(() => {
  const kind = pendingKeyAction.value?.kind
  return kind ? t('adminAccessKeys.' + (kind === 'delete' ? 'deleteRecord' : kind)) : ''
})

function groupOptions(ids: number[]) {
  const options = new Map(groups.value.map(group => [group.id, { value: group.id, label: group.name }]))
  for (const id of ids) {
    if (!options.has(id)) options.set(id, { value: id, label: t('adminAccessKeys.groupFallback', { id }) })
  }
  return [...options.values()]
}
function toggleSelection(values: string[], value: string, checked: boolean) {
  return checked ? [...new Set([...values, value])] : values.filter(item => item !== value)
}
async function confirmKeyAction() {
  const pending = pendingKeyAction.value
  if (!pending || busy.value) return
  pendingKeyAction.value = null
  if (pending.kind === 'rotate') await rotateKey(pending.item)
  else if (pending.kind === 'revoke') await revokeKey(pending.item)
  else await deleteRecord(pending.item)
}
// 切换语言后重新阅读当前语言的风险说明，不能复用尚未保存的扩权确认。
watch(locale, () => {
  if (fullAccessConfirmed.value && draft.value) draft.value.policy.full_access = false
  fullAccessConfirmed.value = false
  cancelFullAccess()
})
const accountTypes = ['oauth', 'setup-token', 'apikey', 'upstream', 'bedrock', 'service_account']
const accountPermissions = computed(() => permissions.value.filter(p => p.scope === 'account'))
const groupPermissions = computed(() => permissions.value.filter(p => p.scope === 'group'))
const globalCategories = computed(() => {
  const categories = new Map<string, Permission[]>()
  for (const permission of permissions.value.filter(p => p.scope === 'global')) {
    const name = permissionCategory(permission)
    categories.set(name, [...(categories.get(name) || []), permission])
  }
  return Array.from(categories, ([name, permissions]) => ({ name, permissions }))
})
// Go 的空切片可能序列化为 null；统一为空数组且不增加任何授权。
function normalizeItem(item: AdminKey): AdminKey {
  return { ...item, allowed_ips: item.allowed_ips ?? [], policy: {
    full_access: item.policy?.full_access ?? false,
    global_permissions: item.policy?.global_permissions ?? [],
    rules: (item.policy?.rules ?? []).map(rule => ({ ...rule,
      permissions: rule.permissions ?? [], group_ids: rule.group_ids ?? [],
      account_types: rule.account_types ?? [], platforms: rule.platforms ?? []
    }))
  } }
}
function ruleSummary(rule: AccessRule): string {
  const selectedGroups = rule.all_groups ? t('adminAccessKeys.allGroupsSummary') : rule.group_ids.map(id => groups.value.find(group => group.id === id)?.name || t('adminAccessKeys.groupFallback', { id })).join(t('adminAccessKeys.listSeparator')) || t('adminAccessKeys.noGroups')
  const groupLabel = selectedGroups + (rule.include_ungrouped ? t('adminAccessKeys.ungroupedSummary') : '')
  const types = rule.account_types.join(t('adminAccessKeys.listSeparator')) || t('adminAccessKeys.noAccountTypes')
  const platforms = rule.platforms.join(t('adminAccessKeys.listSeparator')) || t('adminAccessKeys.anyPlatform')
  return t('adminAccessKeys.ruleSummary', { groups: groupLabel, types, platforms, count: rule.permissions.length })
}
function emptyRule(): AccessRule { return { permissions: [], group_ids: [], all_groups: false, include_ungrouped: false, account_types: [], platforms: [] } }
function report(e: unknown) { if (!isStepUpCancelled(e)) error.value = (e as { message?: string })?.message || t('adminAccessKeys.operationFailed') }
async function load() {
  loading.value = true
  error.value = ''
  try {
    const [result, allGroups] = await Promise.all([api.list(), getAllIncludingInactive()])
    items.value = (result.items ?? []).map(normalizeItem)
    permissions.value = result.permissions ?? []
    groups.value = allGroups ?? []
    loaded.value = true
  } catch (e) { report(e) } finally { loading.value = false }
}
function edit(item?: AdminKey) {
  error.value = ''; notice.value = ''; secret.value = ''
  cancelFullAccess()
  fullAccessConfirmed.value = false
  editingID.value = item?.id || ''
  draft.value = item ? JSON.parse(JSON.stringify({ name: item.name, description: item.description, enabled: item.enabled, expires_at: item.expires_at, allowed_ips: item.allowed_ips, policy: item.policy })) : { name: '', description: '', enabled: true, expires_at: null, allowed_ips: [], policy: { rules: [emptyRule()], global_permissions: [] } }
  const date = item?.expires_at ? new Date(item.expires_at) : null
  expiration.value = date ? new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16) : ''
  initialExpiration.value = expiration.value
  ips.value = item?.allowed_ips.join('\n') || ''
}
function changeFullAccess(checked: boolean) {
  if (!draft.value || busy.value) return
  if (checked) {
    fullAccessPhrase.value = ''
    fullAccessPrompt.value = true
  } else {
    draft.value.policy.full_access = false
    fullAccessConfirmed.value = false
  }
}
function cancelFullAccess() {
  fullAccessPrompt.value = false
  fullAccessPhrase.value = ''
}
function confirmFullAccess() {
  if (!draft.value || fullAccessPhrase.value !== t('adminAccessKeys.fullAccessPhrase')) return
  draft.value.policy.full_access = true
  fullAccessConfirmed.value = true
  cancelFullAccess()
}
async function mutate(action: () => Promise<void>) {
  busy.value = true; error.value = ''; notice.value = ''; secret.value = ''
  try { await stepUp.run(action) } catch (e) { report(e) } finally { busy.value = false }
}
function replace(item: AdminKey) { items.value = [normalizeItem(item), ...items.value.filter(key => key.id !== item.id)] }
async function save() {
  if (!draft.value || busy.value || fullAccessPrompt.value) return
  if (!draft.value.name.trim()) { error.value = t('adminAccessKeys.nameRequired'); return }
  const date = expiration.value ? new Date(expiration.value) : null
  if (date && !Number.isFinite(date.getTime())) { error.value = t('adminAccessKeys.expirationInvalid'); return }
  const input: AdminKeyInput = JSON.parse(JSON.stringify(draft.value))
  input.confirm_full_access = !!input.policy.full_access && fullAccessConfirmed.value
  input.name = input.name.trim()
  // 未修改日期时保留服务端原值，避免丢失秒数、微秒或时区精度。
  if (expiration.value !== initialExpiration.value) input.expires_at = date?.toISOString() || null
  input.allowed_ips = ips.value.split(/[\n,]/).map(ip => ip.trim()).filter(Boolean)
  await mutate(async () => {
    if (editingID.value) replace(await api.update(editingID.value, input))
    else { const result = await api.create(input); replace(result.item); secret.value = result.key }
    draft.value = null
    notice.value = t('adminAccessKeys.saved')
  })
}
async function toggle(item: AdminKey) { await mutate(async () => { replace(await api.update(item.id, { name: item.name, description: item.description, enabled: !item.enabled, expires_at: item.expires_at, allowed_ips: item.allowed_ips, policy: item.policy })); notice.value = t('adminAccessKeys.statusUpdated') }) }
async function rotateKey(item: AdminKey) {
  await mutate(async () => { const result = await api.rotate(item.id); replace(result.item); secret.value = result.key; notice.value = t('adminAccessKeys.rotated') })
}
async function revokeKey(item: AdminKey) {
  await mutate(async () => { await api.revoke(item.id); replace({ ...item, enabled: false, revoked_at: new Date().toISOString() }); if (editingID.value === item.id) draft.value = null; notice.value = t('adminAccessKeys.revoked') })
}
async function deleteRecord(item: AdminKey) {
  if (busy.value || !item.revoked_at) return
  await mutate(async () => {
    await api.deleteRecord(item.id)
    items.value = items.value.filter(key => key.id !== item.id)
    if (editingID.value === item.id) draft.value = null
    notice.value = t('adminAccessKeys.removed')
  })
}
async function copySecret() { try { await navigator.clipboard.writeText(secret.value); notice.value = t('adminAccessKeys.copied') } catch { error.value = t('adminAccessKeys.copyFailed') } }
function status(item: AdminKey) { return item.revoked_at ? t('adminAccessKeys.statusRevoked') : !item.enabled ? t('adminAccessKeys.statusDisabled') : item.expires_at && new Date(item.expires_at).getTime() <= Date.now() ? t('adminAccessKeys.statusExpired') : t('adminAccessKeys.statusEnabled') }
onMounted(load)
</script>
