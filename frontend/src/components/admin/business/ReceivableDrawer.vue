<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DollarOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import { adminAPI } from '@/api/admin'
import { businessAPI, type ReceivableAccount, type ReceivableHistory } from '@/api/admin/business'
import { useBusinessRequest } from '@/composables/useBusinessRequest'
import { useAppStore } from '@/stores/app'
import type { AdminUser } from '@/types'
import { extractApiErrorCode } from '@/utils/apiError'
import BusinessDrawer from './BusinessDrawer.vue'
import BusinessError from './BusinessError.vue'
import ReceivableEntryForm from './ReceivableEntryForm.vue'
import ReceivableHistoryTable from './ReceivableHistoryTable.vue'
import { receivableMoney, receivableUnits } from './receivableAmounts'

type LedgerMode = 'statement' | 'credit' | 'payment'
const props = defineProps<{ initialMode: LedgerMode; initialAccount?: ReceivableAccount }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const app = useAppStore()
const mode = ref(props.initialMode)
const choosing = ref(!props.initialAccount)
const pickedUser = shallowRef<AdminUser>()
const accountId = ref(props.initialAccount?.user_id)
const busy = ref(false)
const canSubmit = ref(false)
const page = ref(1)
const history = useBusinessRequest<ReceivableHistory>()
const users = useBusinessRequest<AdminUser[]>()
const search = ref('')
let searchTimer: ReturnType<typeof setTimeout> | undefined

const account = computed(() => history.data.value?.account ??
  (props.initialAccount?.user_id === accountId.value ? props.initialAccount : undefined))
const title = computed(() => t(mode.value === 'payment' ? 'business.registerPayment'
  : mode.value === 'credit' ? 'business.addCredit' : 'business.statement'))
const hasDebt = computed(() => (receivableUnits(account.value?.outstanding) ?? 0n) > 0n)
const userOptions = computed(() => [...new Map([
  ...(pickedUser.value ? [pickedUser.value] : []), ...(users.data.value ?? []),
].map(user => [user.id, user])).values()].map(user => ({
  value: user.id,
  label: [user.username && user.username !== user.email ? user.username : '', user.email, `#${user.id}`].filter(Boolean).join(' · '),
})))

function fetchUsers() {
  const term = search.value.trim()
  void users.load(async signal => {
    const id = /^#?\d+$/.test(term) ? Number(term.replace(/^#/, '')) : 0
    if (Number.isSafeInteger(id) && id > 0) {
      try {
        const user = await adminAPI.users.getById(id)
        return user.deleted_at ? [] : [user]
      } catch (err) {
        if (extractApiErrorCode(err) !== 'USER_NOT_FOUND' && (err as { status?: number })?.status !== 404) throw err
        if (term.startsWith('#')) return []
      }
    }
    const result = await adminAPI.users.list(1, 30, { search: term, include_subscriptions: false }, { signal })
    return result.items ?? []
  })
}

function searchUsers(value: string) {
  search.value = value
  clearTimeout(searchTimer)
  users.clear()
  if (!value.trim()) fetchUsers()
  else searchTimer = setTimeout(fetchUsers, 250)
}

function selectUser(value: unknown) {
  const id = typeof value === 'number' ? value : undefined
  const selected = users.data.value?.find(user => user.id === id) ?? (pickedUser.value?.id === id ? pickedUser.value : undefined)
  if (selected?.id === accountId.value) return
  pickedUser.value = selected
  accountId.value = selected?.id
  canSubmit.value = false
  history.clear()
  page.value = 1
}

function loadHistory() {
  const id = accountId.value
  if (id) void history.load(signal => businessAPI.history(id, page.value, signal))
}

function changeMode(next: LedgerMode) {
  if (busy.value || next === mode.value) return
  canSubmit.value = false
  mode.value = next
  if (next !== 'statement') {
    history.clear()
    void loadHistory()
  } else if (!history.data.value) void loadHistory()
}

function saved() {
  app.showSuccess(t(mode.value === 'payment' ? 'business.collected' : 'business.creditSaved'))
  choosing.value = false
  mode.value = 'statement'
  canSubmit.value = false
  emit('saved')
  if (page.value !== 1) page.value = 1
  else void loadHistory()
}

watch([accountId, page], loadHistory, { immediate: true })
if (choosing.value) fetchUsers()
onBeforeUnmount(() => clearTimeout(searchTimer))
</script>

<template>
  <BusinessDrawer open :title="title" :width="mode === 'statement' ? 960 : 570" :busy="busy" @close="emit('close')">
    <div class="receivable-drawer-body">
      <div v-if="choosing" class="ledger-user-picker">
        <label for="ledger-credit-user">{{ t('business.user') }}</label>
        <AntSelect id="ledger-credit-user" :value="accountId" :search-value="search" :options="userOptions" :filter-option="false"
          :placeholder="t('business.ledgerSearch')" :loading="users.loading.value" :disabled="busy" show-search allow-clear
          @search="searchUsers" @change="selectUser">
          <template #notFoundContent>
            <AntSpin v-if="users.loading.value" size="small" />
            <span v-else>{{ t('common.noOptionsFound') }}</span>
          </template>
        </AntSelect>
        <BusinessError v-if="users.error.value" :message="users.error.value" @retry="fetchUsers" />
      </div>

      <header v-if="!choosing && account" class="ledger-account">
        <div class="ledger-account-name">
          <span>{{ account.username || account.email || `#${account.user_id}` }}</span>
          <AntTag v-if="account.is_downstream" color="blue">{{ t('business.downstream') }}</AntTag>
          <AntTag v-if="account.deleted">{{ t('business.deleted') }}</AntTag>
        </div>
        <div class="ledger-account-meta">
          <span>#{{ account.user_id }}</span>
          <span v-if="account.username && account.email && account.username !== account.email">{{ account.email }}</span>
        </div>
      </header>

      <BusinessError v-if="history.error.value" :message="history.error.value" @retry="loadHistory" />

      <template v-if="mode === 'statement' && account">
        <dl class="ledger-account-totals">
          <div v-for="key in ['outstanding', 'received', 'credited', 'balance'] as const" :key="key">
            <dt>{{ t(`business.${key}`) }}</dt><dd>{{ receivableMoney(account[key]) }}</dd>
          </div>
        </dl>
        <ReceivableHistoryTable :items="history.data.value?.items ?? []" :total="history.data.value?.total ?? 0"
          :page="page" :loading="history.loading.value" @page="page = $event" />
      </template>

      <template v-else-if="mode !== 'statement' && accountId">
        <AntSpin v-if="history.loading.value && !history.data.value" class="receivable-history-loading" />
        <AntAlert v-if="account?.deleted && mode === 'credit'" show-icon type="warning" :message="t('business.ledgerDeletedUser')" />
        <AntAlert v-else-if="account && mode === 'payment' && !hasDebt && !history.loading.value"
          show-icon type="info" :message="t('business.ledgerNoOutstanding')" />
        <ReceivableEntryForm v-else-if="account && (history.data.value || history.error.value)" :key="`${account.user_id}:${mode}`"
          :mode="mode" :account="account" :refreshing="history.loading.value || !!history.error.value"
          @busy="busy = $event" @ready="canSubmit = $event" @saved="saved" @refresh="loadHistory" />
      </template>
    </div>

    <template #footer>
      <template v-if="mode === 'statement'">
        <AntButton v-if="account && !account.deleted" :disabled="history.loading.value || !!history.error.value" @click="changeMode('credit')">
          <template #icon><PlusOutlined /></template>{{ t('business.addCredit') }}
        </AntButton>
        <AntButton v-if="hasDebt" type="primary" :disabled="history.loading.value || !!history.error.value" @click="changeMode('payment')">
          <template #icon><DollarOutlined /></template>{{ t('business.registerPayment') }}
        </AntButton>
        <AntButton v-if="account?.deleted && !hasDebt" @click="emit('close')">{{ t('common.close') }}</AntButton>
      </template>
      <template v-else>
        <AntButton :disabled="busy" @click="choosing ? emit('close') : changeMode('statement')">
          {{ t(choosing ? 'common.cancel' : 'business.ledgerBackToHistory') }}
        </AntButton>
        <AntButton type="primary" html-type="submit" form="receivable-entry-form" :loading="busy" :disabled="!canSubmit">
          {{ t(mode === 'payment' ? 'business.ledgerConfirmPayment' : 'business.ledgerConfirmCredit') }}
        </AntButton>
      </template>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.receivable-drawer-body, .ledger-user-picker { display: grid; min-width: 0; gap: 16px; }
.ledger-user-picker { gap: 6px; }
.ledger-user-picker :deep(.ant-select) { width: 100%; }
.ledger-account { padding-bottom: 12px; border-bottom: 1px solid var(--ikun-line); }
.ledger-account-name, .ledger-account-meta { display: flex; flex-wrap: wrap; align-items: baseline; gap: 5px 8px; overflow-wrap: anywhere; }
.ledger-account-name > span:first-child { font-size: 1.06em; }
.ledger-account-name :deep(.ant-tag) { margin: 0; }
.ledger-account-meta { color: var(--ikun-muted); margin-top: 3px; }
.ledger-account-totals { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 132px), 1fr)); margin: 0; gap: 10px 14px; }
.ledger-account-totals dt { color: var(--ikun-muted); }
.ledger-account-totals dd { margin: 3px 0 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.ledger-account-totals > div:first-child dd { color: var(--ikun-accent); }
.receivable-history-loading { min-height: 32px; display: grid; place-items: center; }
</style>
