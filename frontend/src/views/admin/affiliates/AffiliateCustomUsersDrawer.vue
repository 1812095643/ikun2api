<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntPagination from 'ant-design-vue/es/pagination'
import AntPopconfirm from 'ant-design-vue/es/popconfirm'
import AntSelect from 'ant-design-vue/es/select'
import AntTable from 'ant-design-vue/es/table'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { affiliatesAPI as api, type AffiliateAdminEntry, type SimpleUser } from '@/api/admin/affiliates'
import { extractApiErrorMessage } from '@/utils/apiError'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const tr = (key: string, values: Record<string, unknown> = {}) => t('admin.settings.features.affiliate.customUsers.' + key, values)
const search = ref('')
const page = ref(1)
const size = 15
const total = ref(0)
const revision = ref(0)
const rows = ref<AffiliateAdminEntry[]>([])
const selected = ref<number[]>([])
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const editor = ref<'add' | 'edit' | 'batch'>()
const userId = ref<number>()
const editingName = ref('')
const inviteCode = ref('')
const previousInviteCode = ref('')
const rebateRate = ref<number | null>(null)
const lookupQuery = ref('')
const lookupLoading = ref(false)
const users = ref<SimpleUser[]>([])
const columns = computed(() => [
  { key: 'email', dataIndex: 'email', title: tr('col.email') },
  { key: 'code', dataIndex: 'aff_code', title: tr('col.code') },
  { key: 'rate', title: tr('col.rate'), width: 105 },
  { key: 'actions', title: tr('col.actions'), width: 138 },
])
const matched = computed(() => users.value.map(user => ({ value: user.id, label: user.email || user.username || '#' + user.id })))
const rowSelection = computed(() => ({
  selectedRowKeys: selected.value,
  onChange: (keys: (number | string)[]) => { selected.value = keys.map(Number) },
}))
const validCode = computed(() => !inviteCode.value.trim() || /^[a-z0-9_-]{4,32}$/i.test(inviteCode.value.trim()))
const canSave = computed(() => {
  if (!validCode.value || (rebateRate.value != null && !(rebateRate.value >= 0 && rebateRate.value <= 100))) return false
  if (editor.value === 'batch') return selected.value.length > 0
  if (editor.value === 'add') return !!userId.value && (!!inviteCode.value.trim() || rebateRate.value !== null)
  return editor.value === 'edit' && !!userId.value
})

watchDebounced([search, page, revision], async ([query, current], _, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  loading.value = true
  error.value = ''
  try {
    const result = await api.listUsers({ search: query.trim(), page: current, page_size: size })
    if (!stale) { rows.value = result.items; total.value = result.total }
  } catch (cause) {
    if (!stale) error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.loadRetry'))
  } finally {
    if (!stale) loading.value = false
  }
}, { debounce: 200, immediate: true })
watch(search, () => { page.value = 1; selected.value = [] })
watch(page, () => { selected.value = [] })

watchDebounced(lookupQuery, async (value, _, onCleanup) => {
  const query = value.trim()
  if (!query) return
  let stale = false
  onCleanup(() => { stale = true })
  lookupLoading.value = true
  try {
    const result = await api.lookupUsers(query)
    if (!stale) {
      const chosen = users.value.find(user => user.id === userId.value)
      users.value = chosen && !result.some(user => user.id === chosen.id) ? [chosen, ...result] : result
    }
  } catch (cause) {
    if (!stale) error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.searchRetry'))
  } finally {
    if (!stale) lookupLoading.value = false
  }
}, { debounce: 240 })

function openEditor(mode: 'add' | 'edit' | 'batch', row?: AffiliateAdminEntry) {
  error.value = ''
  editor.value = mode
  userId.value = row?.user_id
  editingName.value = row ? (row.email || row.username || '#' + row.user_id) : ''
  inviteCode.value = row?.aff_code || ''
  previousInviteCode.value = inviteCode.value
  rebateRate.value = row?.aff_rebate_rate_percent ?? null
  lookupQuery.value = ''
}

async function save() {
  if (!canSave.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    if (editor.value === 'batch') {
      await api.batchSetRate({
        user_ids: [...selected.value],
        aff_rebate_rate_percent: rebateRate.value,
        clear: rebateRate.value == null,
      })
    } else if (userId.value) {
      const code = inviteCode.value.trim()
      await api.updateUserSettings(userId.value, {
        aff_code: code && code.toUpperCase() !== previousInviteCode.value ? code : undefined,
        aff_rebate_rate_percent: rebateRate.value,
        clear_rebate_rate: rebateRate.value == null,
      })
    }
    app.showSuccess(t('common.saved'))
    editor.value = undefined
    selected.value = []
    revision.value++
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.saveRetry'))
  } finally {
    saving.value = false
  }
}

async function reset(row: AffiliateAdminEntry) {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api.clearUserSettings(row.user_id)
    if (rows.value.length === 1 && page.value > 1) page.value--
    revision.value++
    app.showSuccess(t('common.saved'))
  } catch (cause) {
    error.value = extractApiErrorMessage(cause, t('admin.affiliates.campaign.saveRetry'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BusinessDrawer open :title="t('admin.affiliates.policy.customUsers')" :width="690" :busy="saving" @close="emit('close')">
    <form v-if="editor" id="affiliate-custom-promoter-form" class="custom-promoter-editor" @submit.prevent="save">
      <strong v-if="editor === 'batch'">{{ tr('batchButton', { count: selected.length }) }}</strong>
      <strong v-if="editor === 'edit'">{{ editingName }}</strong>
      <div v-if="editor === 'add'" class="custom-promoter-field">
        <label for="custom-promoter-user">{{ t('admin.affiliates.policy.selectUser') }}</label>
        <AntSelect id="custom-promoter-user" v-model:value="userId" show-search :filter-option="false"
          :options="matched" :loading="lookupLoading" :placeholder="tr('searchPlaceholder')" @search="lookupQuery = $event" />
      </div>
      <div v-if="editor !== 'batch'" class="custom-promoter-field">
        <label for="custom-promoter-code">{{ tr('col.code') }}</label>
        <AntInput id="custom-promoter-code" v-model:value="inviteCode" :maxlength="32" :status="!validCode ? 'error' : undefined" />
        <small>{{ t('admin.affiliates.policy.codeFormat') }}</small>
      </div>
      <div class="custom-promoter-field">
        <label for="custom-promoter-rate">{{ tr('col.rate') }}</label>
        <AntInputNumber id="custom-promoter-rate" :value="rebateRate ?? undefined" :min="0" :max="100"
          addon-after="%" :placeholder="tr('useGlobal')" @update:value="rebateRate = typeof $event === 'number' ? $event : null" />
        <small>{{ t('admin.affiliates.policy.rateHint') }}</small>
      </div>
    </form>
    <template v-else>
      <div class="custom-promoter-toolbar">
        <AntInput v-model:value="search" allow-clear :placeholder="tr('searchPlaceholder')" :aria-label="tr('searchPlaceholder')" />
        <AntButton v-if="selected.length" type="primary" @click="openEditor('batch')">{{ tr('batchButton', { count: selected.length }) }}</AntButton>
        <AntButton v-else type="primary" @click="openEditor('add')">{{ tr('addButton') }}</AntButton>
      </div>
      <AntTable row-key="user_id" size="small" :data-source="rows" :columns="columns" :pagination="false"
        :row-selection="rowSelection" :loading="loading" :scroll="{ x: 520 }">
        <template #emptyText>{{ tr('empty') }}</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'rate'">{{ record.aff_rebate_rate_percent == null ? tr('useGlobal') : record.aff_rebate_rate_percent + '%' }}</template>
          <template v-else-if="column.key === 'actions'">
            <AntButton type="link" size="small" :disabled="saving" @click="openEditor('edit', record as AffiliateAdminEntry)">{{ t('common.edit') }}</AntButton>
            <AntPopconfirm :title="t('admin.affiliates.policy.reset', { user: record.email || '#' + record.user_id })"
              :ok-text="t('common.confirm')" :cancel-text="t('common.cancel')" @confirm="reset(record as AffiliateAdminEntry)">
              <AntButton type="link" size="small" danger :disabled="saving">{{ t('admin.affiliates.policy.resetLabel') }}</AntButton>
            </AntPopconfirm>
          </template>
        </template>
      </AntTable>
      <AntPagination v-if="total > size" v-model:current="page" :page-size="size" :total="total" :show-size-changer="false" class="custom-promoter-pagination" />
    </template>
    <AntAlert v-if="error" class="custom-promoter-error" type="warning" show-icon :message="error" />
    <template v-if="editor" #footer>
      <AntButton :disabled="saving" @click="editor = undefined; error = ''">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="affiliate-custom-promoter-form" :loading="saving" :disabled="!canSave">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.custom-promoter-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-bottom: 12px; }
.custom-promoter-toolbar > :first-child { flex: 1 1 200px; min-width: 0; }
.custom-promoter-editor, .custom-promoter-field { display: grid; min-width: 0; gap: 14px; }
.custom-promoter-field { gap: 6px; }
.custom-promoter-field small { color: var(--ikun-muted); }
.custom-promoter-field :deep(.ant-input-number-group-wrapper) { width: min(100%, 240px); }
.custom-promoter-pagination, .custom-promoter-error { margin-top: 12px; }
</style>
