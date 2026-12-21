<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import { SearchOutlined } from '@ant-design/icons-vue'
import { adminAPI } from '@/api/admin'
import type { AdminUsageQueryParams } from '@/api/admin/usage'
import type { SelectOption } from '@/components/common/Select.vue'
import UsageFilterLayout from '@/components/usage/UsageFilterLayout.vue'
import UsageSelect from '@/components/usage/UsageSelect.vue'
import { useUsageFilterVisibility } from '@/composables/useUsageFilterVisibility'
import { COMMON_ERROR_STATUS_CODES } from '@/utils/errorBadges'

type Mode = 'usage' | 'errors' | 'ranking' | 'cleanup'
type RemoteKey = 'user_id' | 'api_key_id' | 'account_id'
type Option = { value: number; label: string; name: string }
type Field = { key: keyof AdminUsageQueryParams; label: string; options: SelectOption[]; searchable?: boolean }
const props = withDefaults(defineProps<{
  modelValue: AdminUsageQueryParams
  mode?: Mode
  modelOptions?: string[]
}>(), { mode: 'usage' })
const emit = defineEmits<{
  'update:modelValue': [filters: AdminUsageQueryParams]
  change: []
}>()
const { t } = useI18n()
const groups = ref<SelectOption[]>([])
const labels = ref<Partial<Record<RemoteKey, { id: number; name: string }>>>({})
let userInputRevision = 0
const { isVisible, toggle, reveal, reset: resetFilterVisibility } = useUsageFilterVisibility('admin', () => props.mode)

// 输入、清空和切换用户都会让旧搜索失效，避免较慢的返回覆盖当前候选。
function createSearch(load: (query: string) => Promise<Option[]>, allowEmpty = false) {
  const options = ref<Option[]>([])
  const loading = ref(false)
  let sequence = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function clear() {
    ++sequence
    clearTimeout(timer)
    timer = undefined
    loading.value = false
    options.value = []
  }

  function search(value: string) {
    clear()
    const query = value.trim()
    if (!query && !allowEmpty) return
    const revision = sequence
    loading.value = true
    timer = setTimeout(async () => {
      try {
        const results = await load(query)
        if (sequence === revision) options.value = results
      } catch {
        if (sequence === revision) options.value = []
      } finally {
        if (sequence === revision) loading.value = false
      }
    }, 300)
  }

  return { options, loading, search, clear }
}

const searches = {
  user_id: createSearch(async query => (await adminAPI.usage.searchUsers(query))
    .sort((a, b) => Number(a.deleted) - Number(b.deleted))
    .map(user => ({
      value: user.id,
      name: user.email,
      label: `${user.email}${user.deleted ? ` (${t('admin.usage.userDeletedBadge')})` : ''} · #${user.id}`,
    }))),
  api_key_id: createSearch(async query => (await adminAPI.usage.searchApiKeys(props.modelValue.user_id, query))
    .map(key => ({ value: key.id, name: key.name || String(key.id), label: key.name ? `${key.name} · #${key.id}` : `#${key.id}` })), true),
  account_id: createSearch(async query => (await adminAPI.accounts.list(1, 20, { search: query })).items
    .map(account => ({ value: account.id, name: account.name, label: `${account.name} · #${account.id}` }))),
}
const remoteFields = computed(() => [
  { key: 'user_id' as const, label: t('admin.usage.userFilter'), placeholder: t('admin.usage.searchUserPlaceholder') },
  { key: 'api_key_id' as const, label: t('usage.apiKeyFilter'), placeholder: t('admin.usage.searchApiKeyPlaceholder') },
  { key: 'account_id' as const, label: t('admin.usage.account'), placeholder: t('admin.usage.searchAccountPlaceholder') },
])
const option = (value: SelectOption['value'], label: string): SelectOption => ({ value, label: t(label) })
const fields = computed<Field[]>(() => {
  const modelOptions = (props.modelOptions ?? []).map(model => ({ value: model, label: model }))
  const currentModel = props.modelValue.model
  if (currentModel && !modelOptions.some(option => option.value === currentModel)) modelOptions.unshift({ value: currentModel, label: currentModel })
  const common = [
    { key: 'model', label: t('usage.model'), searchable: true,
      options: [option(null, 'admin.usage.allModels'), ...modelOptions] },
    { key: 'group_id', label: t('admin.usage.group'), searchable: true,
      options: [option(null, 'admin.usage.allGroups'), ...groups.value] },
  ] satisfies Field[]
  if (props.mode === 'errors') {
    return [...common,
      { key: 'error_phase', label: t('admin.ops.errorLog.type'), options: [
        option(null, 'admin.usage.allTypes'), option('upstream', 'admin.ops.errorLog.typeUpstream'),
        ...(props.modelValue.account_id ? [option('account_upstream', 'admin.usage.accountUpstreamErrors')] : []),
        option('account_auth', 'admin.ops.errorLog.typeAccountAuth'), option('request', 'admin.ops.errorLog.typeRequest'),
        option('auth', 'admin.ops.errorLog.typeAuth'), option('routing', 'admin.ops.errorLog.typeRouting'),
        option('internal', 'admin.ops.errorLog.typeInternal'),
      ] },
      { key: 'error_category', label: t('usage.errors.category'), options: [
        option(null, 'usage.errors.allCategories'),
        ...['auth', 'rate_limit', 'quota', 'invalid_request', 'service_unavailable', 'upstream', 'internal', 'cyber']
          .map(category => option(category, `usage.errors.categories.${category}`)),
      ] },
      { key: 'status_code', label: t('admin.ops.errorLog.status'), options: [
        option(null, 'usage.errors.allStatuses'),
        ...COMMON_ERROR_STATUS_CODES.map(code => ({ value: code, label: String(code) })),
      ] },
    ]
  }
  const result: Field[] = [...common,
    { key: 'request_type', label: t('usage.type'), options: [
      option(null, 'admin.usage.allTypes'), option('ws_v2', 'usage.ws'), option('live', 'usage.live'),
      option('stream', 'usage.stream'), option('sync', 'usage.sync'), option('cyber', 'usage.cyber'),
    ] },
    { key: 'billing_type', label: t('admin.usage.billingType'), options: [
      option(null, 'admin.usage.allBillingTypes'), option(0, 'admin.usage.billingTypeBalance'), option(1, 'admin.usage.billingTypeSubscription'),
    ] },
  ]
  if (props.mode !== 'cleanup') result.push({
    key: 'native_compaction_v2', label: t('usage.compactionFilter'),
    options: [option(null, 'usage.allCompactionTypes'), option(true, 'usage.compactionOnly')],
  })
  if (props.mode === 'usage') result.push(
    { key: 'billing_mode', label: t('admin.usage.billingMode'), options: [
      option(null, 'admin.usage.allBillingModes'), option('token', 'admin.usage.billingModeToken'),
      option('per_request', 'admin.usage.billingModePerRequest'), option('image', 'admin.usage.billingModeImage'),
      option('video', 'admin.usage.billingModeVideo'),
    ] },
    { key: 'upstream_model_mismatch', label: t('admin.usage.upstreamModelAudit'), options: [
      option(null, 'admin.usage.allUpstreamModelAudit'), option(true, 'admin.usage.upstreamModelMismatchOnly'),
      option(false, 'admin.usage.upstreamModelMatchedOnly'),
    ] },
  )
  return result
})
const filterSettings = computed(() => [...remoteFields.value, ...fields.value]
  .map(({ key, label }) => ({ key, label, checked: isVisible(key) })))
const visibleFields = computed(() => fields.value.filter(field => props.mode === 'cleanup' || isVisible(field.key)))
const visibleRemoteFields = computed(() => remoteFields.value.filter(field => props.mode === 'cleanup' || isVisible(field.key)))
const isSet = (value: unknown) => value != null && value !== ''

function update(values: Partial<AdminUsageQueryParams>) {
  emit('update:modelValue', { ...props.modelValue, ...values })
  emit('change')
}

function selectRemote(key: RemoteKey, value: unknown, selected: unknown) {
  const id = typeof value === 'number' ? value : undefined
  if (id != null) {
    const choice = selected as Option | undefined
    labels.value[key] = { id, name: choice?.name ?? `#${id}` }
  } else {
    delete labels.value[key]
  }
  searches[key].clear()
  if (key === 'user_id') {
    userInputRevision++
    searches.api_key_id.clear()
    delete labels.value.api_key_id
    update({ user_id: id, api_key_id: undefined })
  } else if (key === 'account_id' && id == null && props.modelValue.error_phase === 'account_upstream') {
    update({ account_id: undefined, error_phase: undefined })
  } else {
    update({ [key]: id })
  }
}

function searchRemote(key: RemoteKey, query: string) {
  if (key === 'user_id') userInputRevision++
  searches[key].search(query)
}

function remoteOptions(key: RemoteKey): Option[] {
  const options = [...searches[key].options.value]
  if (key === 'api_key_id' && (props.mode === 'usage' || (props.mode === 'cleanup' && props.modelValue.api_key_id === -1))) {
    const name = t('nav.webChat')
    options.unshift({ value: -1, name, label: name })
  }
  const id = props.modelValue[key]
  if (id == null || options.some(option => option.value === id)) return options
  const selection = labels.value[key]
  const name = selection?.id === id ? selection.name : `#${id}`
  return [...options, { value: id, label: name, name }]
}

function openRemote(key: RemoteKey, open: boolean) {
  if (key === 'api_key_id' && open && !searches[key].options.value.length && !searches[key].loading.value) searches[key].search('')
}

function toggleFilter(value: string) {
  const key = filterSettings.value.find(field => field.key === value)?.key
  if (!key) return
  if (toggle(key)) return
  if (key === 'user_id' || key === 'api_key_id' || key === 'account_id') {
    if (isSet(props.modelValue[key]) || (key === 'user_id' && isSet(props.modelValue.api_key_id))) selectRemote(key, undefined, undefined)
    else searches[key].clear()
  } else if (isSet(props.modelValue[key])) {
    update({ [key]: undefined })
  }
}

function setUserKeyword(email: string, id = props.modelValue.user_id) {
  userInputRevision++
  searches.user_id.clear()
  if (id) labels.value.user_id = { id, name: email || `#${id}` }
}
defineExpose({ setUserKeyword, getUserSearchRevision: () => userInputRevision, filterSettings, toggleFilter, resetFilterVisibility })

watch(() => props.modelValue.user_id, () => searches.api_key_id.clear(), { flush: 'sync' })
watch(() => [props.modelValue.user_id, props.modelValue.api_key_id, props.modelValue.account_id], (ids, previous) => {
  const keys = ['user_id', 'api_key_id', 'account_id'] as const
  keys.forEach((key, index) => {
    if (ids[index] === previous[index]) return
    searches[key].clear()
    if (labels.value[key]?.id !== ids[index]) delete labels.value[key]
  })
})
// 深链接与排行下钻需要显示已生效的筛选。
watch(() => [props.mode, ...filterSettings.value.map(({ key }) => props.modelValue[key])] as const, () => {
  if (props.mode === 'cleanup') return
  filterSettings.value.forEach(({ key }) => { if (isSet(props.modelValue[key])) reveal(key) })
}, { immediate: true })

onMounted(async () => {
  try {
    const response = await adminAPI.groups.list(1, 1000)
    groups.value = response.items.map(group => ({ value: group.id, label: group.name }))
  } catch {
    groups.value = []
  }
})
onUnmounted(() => Object.values(searches).forEach(search => search.clear()))
</script>

<template>
  <UsageFilterLayout>
    <div v-for="field in visibleRemoteFields" :key="field.key" class="usage-filter-field" :data-testid="`usage-filter-field-${field.key}`">
      <span class="usage-filter-label">{{ field.label }}</span>
      <AntSelect :value="modelValue[field.key]" :options="remoteOptions(field.key)" :placeholder="field.placeholder"
        :aria-label="field.label" show-search allow-clear :filter-option="false" :default-active-first-option="false"
        :loading="searches[field.key].loading.value" @search="searchRemote(field.key, $event)"
        @change="(value, option) => selectRemote(field.key, value, option)" @dropdown-visible-change="openRemote(field.key, $event)">
        <template #suffixIcon><SearchOutlined v-if="!searches[field.key].loading.value" aria-hidden="true" /><AntSpin v-else size="small" /></template>
      </AntSelect>
    </div>
    <div v-for="field in visibleFields" :key="field.key" class="usage-filter-field" :data-testid="`usage-filter-field-${field.key}`">
      <span class="usage-filter-label">{{ field.label }}</span>
      <UsageSelect :model-value="modelValue[field.key]" :label="field.label" :options="field.options" :searchable="field.searchable"
        @update:model-value="update({ [field.key]: $event ?? undefined })" />
    </div>
  </UsageFilterLayout>
</template>
