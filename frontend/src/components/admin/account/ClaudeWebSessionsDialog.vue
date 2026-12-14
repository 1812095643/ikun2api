<template>
  <AccountDrawer :show="true" :title="t(label + 'title', { name: account.name })" width="extra-wide"
    :busy="working" :blocked="closeIds.length > 0" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="detail" class="flex flex-wrap items-center justify-between gap-2">
        <AntButton size="small" @click="showList">
          {{ t(label + 'back') }}
        </AntButton>
        <div v-if="!detail.closed_at" class="flex flex-wrap gap-2">
          <AntButton size="small" :disabled="working" @click="operate('verify', [detail.id])">
            {{ t(label + 'verify') }}
          </AntButton>
          <AntButton size="small" :disabled="working" @click="confirmClose([detail.id])">
            {{ t(label + 'close') }}
          </AntButton>
        </div>
      </div>
      <template v-else>
        <p v-if="idlePolicy" class="text-sm text-gray-500 dark:text-gray-400">
          {{ idlePolicy.enabled ? t(label + 'idleExpiry', { minutes: idlePolicy.minutes }) : t(label + 'idleExpiryOff') }}
        </p>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <form class="flex flex-wrap items-center gap-2" @submit.prevent="applyFilters">
            <AntInput v-model:value="searchInput" type="search" :maxlength="36"
              :aria-label="t(label + 'search')" :placeholder="t(label + 'search')" />
            <AntSelect v-model:value="state" :aria-label="t(label + 'status')" @change="applyFilters" class="w-auto">
              <AntSelectOption value="">{{ t(label + 'all') }}</AntSelectOption>
              <AntSelectOption value="open">{{ t(label + 'open') }}</AntSelectOption>
              <AntSelectOption value="closed">{{ t(label + 'closed') }}</AntSelectOption>
            </AntSelect>
            <AntButton html-type="submit" size="small">{{ t('common.search') }}</AntButton>
          </form>
          <AntButton size="small" :disabled="loading || working" @click="load">
            <Icon name="refresh" size="sm" />
            {{ t('common.refresh') }}
          </AntButton>
        </div>
        <div v-if="selected.length" class="flex flex-wrap items-center gap-2 rounded-lg bg-primary-50 px-3 py-2 dark:bg-primary-900/20">
          <span class="mr-1 text-sm">{{ t(label + 'selected', { count: selected.length }) }}</span>
          <AntButton size="small" :disabled="working" @click="operate('verify', selected)">
            {{ t(label + 'verify') }}
          </AntButton>
          <AntButton size="small" :disabled="working" @click="confirmClose(selected)">
            {{ t(label + 'close') }}
          </AntButton>
        </div>
      </template>
      <dl v-if="detail" class="grid gap-x-6 gap-y-2 rounded-lg bg-gray-50 px-4 py-3 text-sm dark:bg-dark-700/50 sm:grid-cols-2">
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t(label + 'sessionId') }}</dt>
          <dd class="break-all font-mono">{{ detail.id }}</dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t(label + 'webId') }}</dt>
          <dd class="break-all font-mono">{{ detail.web_id }}</dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t(label + 'model') }}</dt>
          <dd>{{ detail.model || '—' }}</dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t(label + 'status') }}</dt>
          <dd>{{ statusLabel(detail) }}</dd>
        </div>
      </dl>
      <p v-if="outcome" role="status" class="text-sm" :class="outcome.warning ? 'text-amber-700 dark:text-amber-400' : 'text-green-700 dark:text-green-400'">
        {{ outcome.message }}
      </p>
      <p v-if="loadError" role="alert" class="text-sm text-red-600 dark:text-red-400">
        {{ loadError }}
        <AntButton type="text" size="small" @click="load">{{ t('common.refresh') }}</AntButton>
      </p>
      <p v-else-if="loading" role="status" class="py-8 text-center text-sm text-gray-500">{{ t('common.loading') }}</p>
      <p v-else-if="detail ? !turns.length : !sessions.length" class="py-8 text-center text-sm text-gray-500">
        {{ t(label + (detail ? 'noTurns' : 'empty')) }}
      </p>
      <div v-else class="overflow-hidden rounded-lg border border-gray-200 dark:border-dark-700">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead class="bg-gray-50 text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              <tr v-if="detail">
                <th scope="col" class="px-3 py-2">{{ t(label + 'turnId') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'status') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'lastActivity') }}</th>
              </tr>
              <tr v-else>
                <th scope="col" class="w-10 px-3 py-2">
                  <AntCheckbox :aria-label="t(label + 'selectPage')" :checked="allSelected"
                    :indeterminate="selected.length > 0 && !allSelected" :disabled="!openIds.length || working" @change="togglePage" />
                </th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'sessionId') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'model') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'status') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'turns') }}</th>
                <th scope="col" class="px-3 py-2">{{ t(label + 'lastActivity') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <template v-if="detail">
                <tr v-for="turn in turns" :key="turn.id">
                  <td class="whitespace-nowrap px-3 py-3 font-mono">{{ turn.id }}</td>
                  <td class="whitespace-nowrap px-3 py-3">{{ te(label + 'turnStates.' + turn.state) ? t(label + 'turnStates.' + turn.state) : turn.state }}</td>
                  <td class="whitespace-nowrap px-3 py-3">{{ formatDateTime(turn.updated_at) }}</td>
                </tr>
              </template>
              <template v-else>
                <tr v-for="session in sessions" :key="session.id">
                  <td class="px-3 py-3">
                    <AntCheckbox :checked="selected.includes(session.id)"
                      @update:checked="selected = $event ? [...selected, session.id] : selected.filter(id => id !== session.id)" :disabled="!!session.closed_at || working"
                      :aria-label="t(label + 'selectSession', { id: session.id })" />
                  </td>
                  <td class="px-3 py-3">
                    <AntButton type="link" size="small" :title="session.id" @click="showTurns(session)">{{ session.id }}</AntButton>
                  </td>
                  <td class="whitespace-nowrap px-3 py-3">{{ session.model || '—' }}</td>
                  <td class="whitespace-nowrap px-3 py-3">{{ statusLabel(session) }}</td>
                  <td class="px-3 py-3 tabular-nums">{{ session.turn_count }}</td>
                  <td class="whitespace-nowrap px-3 py-3">{{ formatDateTime(session.last_activity_at) }}</td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <Pagination v-if="total > pageSize" :page="page" :page-size="pageSize" :total="total" :show-page-size-selector="false"
          @update:page="goToPage" />
      </div>
    </div>
    <ConfirmDialog :show="closeIds.length > 0" :title="t(label + 'close')" :message="t(label + 'confirmClose', { count: closeIds.length })"
      :confirm-text="t(label + 'close')" danger @confirm="closeSelected" @cancel="closeIds = []" />
  </AccountDrawer>
</template>

<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect, { SelectOption as AntSelectOption } from 'ant-design-vue/es/select'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { accountsAPI, type ClaudeWebIdlePolicy, type ClaudeWebSession, type ClaudeWebSessionAction, type ClaudeWebSessionTurn } from '@/api/admin/accounts'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import ConfirmDialog from '@/components/admin/account/AccountConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import { Icon } from '@/components/icons'
import type { Account } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ account: Pick<Account, 'id' | 'name'> }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const label = 'admin.accounts.web.sessions.'
const pageSize = 20
const page = ref(1)
const listPage = ref(1)
const total = ref(0)
const loading = ref(false)
const working = ref(false)
const searchInput = ref('')
const search = ref('')
const state = ref('')
const idlePolicy = ref<ClaudeWebIdlePolicy | null>(null)
const sessions = ref<ClaudeWebSession[]>([])
const turns = ref<ClaudeWebSessionTurn[]>([])
const detail = ref<ClaudeWebSession | null>(null)
const selected = ref<string[]>([])
const closeIds = ref<string[]>([])
const loadError = ref('')
const outcome = ref<{ message: string; warning: boolean } | null>(null)
let activeRead: AbortController | undefined
let disposed = false

const openIds = computed(() => sessions.value.filter(session => !session.closed_at).map(session => session.id))
const allSelected = computed(() => openIds.value.length > 0 && selected.value.length === openIds.value.length)
const togglePage = () => { selected.value = allSelected.value ? [] : [...openIds.value] }
const statusLabel = (session: ClaudeWebSession) => t(label + (
  session.closed_at ? 'closed' : session.verify_requested_at ? 'verifyPending' : session.pending_count > 0 ? 'turnPending' : 'open'
))

const load = async () => {
  activeRead?.abort()
  const request = new AbortController()
  activeRead = request
  loading.value = true
  loadError.value = ''
  try {
    if (detail.value) {
      const result = await accountsAPI.listClaudeWebSessionTurns(props.account.id, detail.value.id, page.value, pageSize, request.signal)
      if (request.signal.aborted) return
      turns.value = result.items
      total.value = result.total
    } else {
      const result = await accountsAPI.listClaudeWebSessions(props.account.id, page.value, pageSize, search.value, state.value, request.signal)
      if (request.signal.aborted) return
      idlePolicy.value = result.idle_cleanup ?? null
      sessions.value = result.items
      total.value = result.total
      if (page.value > result.pages) {
        page.value = result.pages
        await load()
        return
      }
      selected.value = selected.value.filter(id => openIds.value.includes(id))
    }
  } catch (error) {
    if (!request.signal.aborted) loadError.value = extractApiErrorMessage(error, t(label + 'loadFailed'))
  } finally {
    if (activeRead === request) loading.value = false
  }
}

const goToPage = (next: number) => {
  page.value = next
  selected.value = []
  void load()
}

const applyFilters = () => {
  search.value = searchInput.value.trim()
  outcome.value = null
  goToPage(1)
}

const showTurns = (session: ClaudeWebSession) => {
  listPage.value = page.value
  detail.value = session
  outcome.value = null
  goToPage(1)
}

const showList = () => {
  detail.value = null
  goToPage(listPage.value)
}

const confirmClose = (ids: string[]) => { closeIds.value = [...ids] }

const operate = async (action: ClaudeWebSessionAction, ids: string[]) => {
  if (working.value || !ids.length) return
  working.value = true
  outcome.value = null
  try {
    const results = await accountsAPI.updateClaudeWebSessions(props.account.id, action, ids)
    if (disposed) return
    const updated = new Set(results.filter(result => result.status === 'updated').map(result => result.id))
    const closed = new Set(results.filter(result => result.status === 'closed').map(result => result.id))
    const busy = results.filter(result => result.status === 'busy').length
    const missing = results.length - updated.size - closed.size - busy
    selected.value = results.filter(result => result.status === 'busy').map(result => result.id)
    outcome.value = {
      message: t(label + 'result', { updated: updated.size, closed: closed.size, busy, missing }),
      warning: busy > 0 || missing > 0
    }
    const current = detail.value
    if (current && (updated.has(current.id) || closed.has(current.id))) {
      const now = new Date().toISOString()
      if (action === 'close' || closed.has(current.id)) {
        detail.value = { ...current, closed_at: now, verify_requested_at: undefined }
      } else {
        detail.value = { ...current, verify_requested_at: now }
      }
    }
    await load()
  } catch (error) {
    if (!disposed) outcome.value = { message: extractApiErrorMessage(error, t(label + 'actionFailed')), warning: true }
  } finally {
    working.value = false
  }
}

const closeSelected = () => {
  const ids = closeIds.value
  closeIds.value = []
  void operate('close', ids)
}

onMounted(load)
onUnmounted(() => {
  disposed = true
  activeRead?.abort()
})
</script>
