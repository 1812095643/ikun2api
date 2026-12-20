<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { ContentModerationExcludedAccount } from '@/api/admin/riskControl'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import { CloseOutlined } from '@ant-design/icons-vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  modelValue: ContentModerationExcludedAccount[]
  allGroups: boolean
  groupIds: number[]
}>()

const emit = defineEmits<{
  (event: 'update:modelValue', value: ContentModerationExcludedAccount[]): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const searchQuery = ref('')
const searchResults = ref<ContentModerationExcludedAccount[]>([])
const searching = ref(false)
const showDropdown = ref(false)
let searchTimer: ReturnType<typeof setTimeout> | null = null
let searchRequestId = 0

const scopeEmpty = computed(() => !props.allGroups && props.groupIds.length === 0)

const selectedIdSet = computed(() => new Set(props.modelValue.map((item) => item.id)))

const summaryLabel = computed(() =>
  props.modelValue.length > 0
    ? t('admin.riskControl.excludedAccounts.summaryCount', { count: props.modelValue.length })
    : t('admin.riskControl.excludedAccounts.summaryNone')
)

watch(
  () => [props.allGroups, props.groupIds.join(',')] as const,
  () => {
    searchRequestId += 1
    if (searchTimer) {
      clearTimeout(searchTimer)
      searchTimer = null
    }
    searching.value = false
    searchResults.value = []
    if (scopeEmpty.value) {
      showDropdown.value = false
    } else if (showDropdown.value) {
      void runSearch()
    }
  }
)

onUnmounted(() => {
  if (searchTimer) clearTimeout(searchTimer)
  searchRequestId += 1
})

function formatAccountType(type: string): string {
  switch (type.toLowerCase()) {
    case 'oauth':
      return 'OAuth'
    case 'apikey':
    case 'api_key':
      return 'API Key'
    case 'setup-token':
      return 'Setup Token'
    default:
      return type
  }
}

function handleOpen(open: boolean) {
  showDropdown.value = open
  if (!open || scopeEmpty.value) return
  if (!searchResults.value.length && !searching.value) void runSearch()
}

function scheduleSearch(value: string) {
  searchQuery.value = value
  searchRequestId++
  if (searchTimer) clearTimeout(searchTimer)
  if (scopeEmpty.value) {
    searchResults.value = []
    searching.value = false
    return
  }
  searching.value = true
  searchTimer = setTimeout(() => void runSearch(), 250)
}

async function runSearch() {
  if (scopeEmpty.value) {
    searchResults.value = []
    searching.value = false
    return
  }
  const requestId = ++searchRequestId
  searching.value = true
  try {
    const items = await adminAPI.riskControl.searchAccounts({
      search: searchQuery.value.trim() || undefined,
      all_groups: props.allGroups,
      group_ids: props.allGroups ? undefined : props.groupIds,
      limit: 20,
    })
    if (requestId === searchRequestId) {
      searchResults.value = Array.isArray(items) ? items : []
    }
  } catch (error: unknown) {
    if (requestId === searchRequestId) {
      searchResults.value = []
      appStore.showError(
        extractApiErrorMessage(error, t('admin.riskControl.excludedAccounts.searchFailed'))
      )
    }
  } finally {
    if (requestId === searchRequestId) {
      searching.value = false
    }
  }
}

const options = computed(() => searchResults.value.map(account => ({
  value: account.id,
  label: [account.name, '#' + account.id, account.platform, formatAccountType(account.type || '')].filter(Boolean).join(' · '),
  disabled: selectedIdSet.value.has(account.id),
})))

function addAccount(value: unknown) {
  const account = searchResults.value.find(item => item.id === value)
  if (!account || scopeEmpty.value || selectedIdSet.value.has(account.id)) return
  emit('update:modelValue', [...props.modelValue, account])
}

function removeAccount(accountId: number) {
  emit(
    'update:modelValue',
    props.modelValue.filter((item) => item.id !== accountId)
  )
}

function clearAll() {
  emit('update:modelValue', [])
}
</script>

<template>
  <section class="audit-section" data-test="excluded-accounts-section">
    <div class="audit-actions justify-between">
      <h3>{{ t('admin.riskControl.excludedAccounts.title') }}</h3>
      <AntTag>{{ summaryLabel }}</AntTag>
    </div>
    <p class="audit-form-note">{{ t('admin.riskControl.excludedAccounts.hint') }}</p>
    <AntSelect data-test="excluded-account-search" class="w-full" show-search :filter-option="false" :options="options"
      :loading="searching" :disabled="scopeEmpty" :aria-label="t('admin.riskControl.excludedAccounts.title')"
      :placeholder="t(scopeEmpty ? 'admin.riskControl.excludedAccounts.selectGroupFirst' : 'admin.riskControl.excludedAccounts.searchPlaceholder')"
      :not-found-content="searching ? t('common.loading') : t('admin.riskControl.excludedAccounts.noSearchResults')"
      @search="scheduleSearch" @dropdown-visible-change="handleOpen" @select="addAccount" />
    <p class="audit-form-note">
      {{ allGroups ? t('admin.riskControl.excludedAccounts.scopeAllHint') : t('admin.riskControl.excludedAccounts.scopeSelectedHint', { count: groupIds.length }) }}
    </p>
    <div v-if="modelValue.length" class="audit-actions">
      <AntTag v-for="account in modelValue" :key="account.id" :data-test="'excluded-account-chip-' + account.id" class="audit-account-chip">
        <span>{{ account.name }} · #{{ account.id }}<template v-if="account.platform"> · {{ account.platform }}</template>
          <template v-if="account.type"> · {{ formatAccountType(account.type) }}</template>
        </span>
        <AntButton type="text" size="small" :data-test="'excluded-account-remove-' + account.id"
          :aria-label="t('common.remove') + ' ' + account.name" @click="removeAccount(account.id)">
          <template #icon><CloseOutlined aria-hidden="true" /></template>
        </AntButton>
      </AntTag>
      <AntButton type="text" size="small" danger data-test="excluded-accounts-clear" @click="clearAll">{{ t('admin.riskControl.excludedAccounts.clearAll') }}</AntButton>
    </div>
  </section>
</template>
