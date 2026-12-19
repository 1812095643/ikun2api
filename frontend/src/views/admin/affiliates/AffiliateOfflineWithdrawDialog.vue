<template>
  <BusinessDrawer
    :open="show" :busy="submitting"
    :title="t('admin.affiliates.withdraw.title')"
    :width="490"
    @close="handleClose"
  >
    <form :id="formId" class="withdraw-form" @submit.prevent="submit">
      <div class="withdraw-field">
        <label :for="selectedUser ? undefined : formId + '-user'">{{ t('admin.affiliates.withdraw.user') }}</label>
        <div
          v-if="selectedUser"
          class="withdraw-user"
          data-test="withdraw-selected-user"
        >
          <div>
            <strong>{{ selectedUser.username || selectedUser.email || '#' + selectedUser.id }}</strong>
            <small>{{ selectedUser.username && selectedUser.email && selectedUser.username !== selectedUser.email ? selectedUser.email + ' · ' : '' }}#{{ selectedUser.id }}</small>
          </div>
          <AntButton type="link" size="small"
            :disabled="submitting || outcomeUncertain"
            data-test="withdraw-clear-user"
            @click="clearUser"
          >{{ t('admin.affiliates.withdraw.changeUser') }}</AntButton>
        </div>
        <template v-else>
          <AntInput
            :id="formId + '-user'" :value="userQuery" allow-clear
            :placeholder="t('admin.affiliates.withdraw.userPlaceholder')"
            data-test="withdraw-user-search"
            @update:value="onUserQueryInput"
          >
            <template #prefix><SearchOutlined aria-hidden="true" /></template>
          </AntInput>
          <div v-if="searching" class="withdraw-feedback" role="status"><AntSpin size="small" />{{ t('common.loading') }}</div>
          <AntList v-else-if="userResults.length" class="withdraw-results" size="small" bordered :data-source="userResults">
            <template #renderItem="{ item }">
              <AntListItem>
                <AntButton type="text" data-test="withdraw-user-option" @click="selectUser(item)">
                  <span>{{ item.username || item.email || '#' + item.id }}</span>
                  <small v-if="item.username && item.email && item.username !== item.email">{{ item.email }}</small>
                </AntButton>
              </AntListItem>
            </template>
          </AntList>
          <p v-else-if="searched" class="withdraw-hint" role="status">{{ t('admin.affiliates.withdraw.noUserFound') }}</p>
        </template>
      </div>

      <div v-if="selectedUser" class="withdraw-quota">
        <div>
          <span>{{ t('admin.affiliates.withdraw.availableQuota') }}</span>
          <AntSpin v-if="overviewLoading" size="small" />
          <AntButton v-else-if="overviewFailed" type="link" size="small" @click="loadAvailableQuota(selectedUser.id)">{{ t('common.refresh') }}</AntButton>
          <strong v-else data-test="withdraw-available-quota">${{ formatPreciseAmount(availableQuota) }}</strong>
        </div>
        <p class="withdraw-hint">{{ t('admin.affiliates.withdraw.frozenHint') }}</p>
      </div>

      <div class="withdraw-field">
        <label :for="formId + '-amount'">{{ t('admin.affiliates.withdraw.amount') }}</label>
        <div class="withdraw-amount">
          <AntInput
            :id="formId + '-amount'" v-model:value="amount" type="number" min="0" step="any" inputmode="decimal"
            :disabled="!selectedUser || overviewLoading || overviewFailed || submitting || outcomeUncertain"
            :status="amountError ? 'error' : undefined" :aria-describedby="formId + '-hint'"
            data-test="withdraw-amount"
          />
          <AntButton
            :disabled="!selectedUser || overviewLoading || overviewFailed || submitting || outcomeUncertain || availableQuota <= 0"
            data-test="withdraw-fill-all"
            @click="fillAll"
          >{{ t('admin.affiliates.withdraw.fillAll') }}</AntButton>
        </div>
        <p v-if="amountError" :id="formId + '-hint'" class="withdraw-invalid" data-test="withdraw-amount-error">{{ amountError }}</p>
        <p v-else :id="formId + '-hint'" class="withdraw-hint">{{ t('admin.affiliates.withdraw.amountHint') }}</p>
      </div>

      <AntAlert v-if="outcomeUncertain" type="info" show-icon
        :message="t('admin.affiliates.withdraw.uncertainHint')" data-test="withdraw-uncertain-hint" />
      <AntAlert type="warning" show-icon :message="t('admin.affiliates.withdraw.warning')" />
    </form>

    <template #footer>
      <AntButton :disabled="submitting" @click="handleClose">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" :form="formId" :disabled="!canSubmit" :loading="submitting" data-test="withdraw-submit">
        {{ t('admin.affiliates.withdraw.submit') }}
      </AntButton>
    </template>
  </BusinessDrawer>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { SearchOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntList, { ListItem as AntListItem } from 'ant-design-vue/es/list'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { useAppStore } from '@/stores/app'
import { affiliatesAPI, type AffiliateWithdrawResult, type SimpleUser } from '@/api/admin/affiliates'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import {
  completeAffiliateWithdrawOperation,
  prepareAffiliateWithdrawOperation,
  type AffiliateWithdrawOperation,
} from './affiliateWithdrawOperation'

const props = defineProps<{
  show: boolean
  initialUser?: SimpleUser
}>()

const emit = defineEmits<{
  close: []
  success: [result: AffiliateWithdrawResult, user: SimpleUser]
}>()

// 返利额度按 8 位小数记账，金额比较在同一精度上进行。
const LEDGER_SCALE = 1e8

const { t } = useI18n()
const appStore = useAppStore()
const formId = useId()

const userQuery = ref('')
const userResults = ref<SimpleUser[]>([])
const searched = ref(false)
const searching = ref(false)
const selectedUser = ref<SimpleUser | null>(null)
const availableQuota = ref(0)
const overviewLoading = ref(false)
const overviewFailed = ref(false)
const amount = ref('')
const submitting = ref(false)
// 已提交、尚未拿到确定结果的登记。结果未知时锁定用户与金额，重试沿用它的幂等键。
const pendingOperation = ref<AffiliateWithdrawOperation | null>(null)
const outcomeUncertain = computed(() => pendingOperation.value?.outcomeUncertain === true)

let searchTimer: ReturnType<typeof setTimeout> | null = null
let searchSeq = 0
let overviewSeq = 0

const amountText = computed(() => String(amount.value ?? '').trim())
const parsedAmount = computed(() => (amountText.value === '' ? Number.NaN : Number(amountText.value)))

const amountError = computed(() => {
  if (outcomeUncertain.value || !selectedUser.value || overviewLoading.value || overviewFailed.value || amountText.value === '') return ''
  const value = parsedAmount.value
  if (!Number.isFinite(value) || Math.round(value * LEDGER_SCALE) <= 0) {
    return t('admin.affiliates.withdraw.amountRequired')
  }
  if (Math.round(value * LEDGER_SCALE) > Math.round(availableQuota.value * LEDGER_SCALE)) {
    return t('admin.affiliates.withdraw.amountExceeds')
  }
  return ''
})

// 结果未知的登记可能已经扣减，重试不受刷新后的可提取额度约束。
const canSubmit = computed(() => {
  if (selectedUser.value === null || submitting.value) return false
  if (outcomeUncertain.value) return true
  return !overviewLoading.value && !overviewFailed.value && amountText.value !== '' && amountError.value === ''
})

function formatPreciseAmount(value: number): string {
  const [intPart, fraction = ''] = Number(value || 0).toFixed(8).replace(/0+$/, '').split('.')
  return `${intPart}.${fraction.padEnd(2, '0')}`
}

function showError(error: unknown) {
  appStore.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
}

function clearSearchTimer() {
  if (searchTimer) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
}

function onUserQueryInput(value: string) {
  userQuery.value = value
  clearSearchTimer()
  const seq = ++searchSeq
  searched.value = false
  userResults.value = []
  const query = userQuery.value.trim()
  searching.value = !!query
  if (!query) return
  searchTimer = setTimeout(() => {
    void searchUsers(query, seq)
  }, 300)
}

async function searchUsers(query: string, seq: number) {
  try {
    const users = await affiliatesAPI.lookupUsers(query)
    if (seq !== searchSeq) return
    userResults.value = users || []
    searched.value = true
  } catch (error) {
    if (seq !== searchSeq) return
    showError(error)
  } finally {
    if (seq === searchSeq) searching.value = false
  }
}

async function loadAvailableQuota(userId: number) {
  const seq = ++overviewSeq
  overviewLoading.value = true
  overviewFailed.value = false
  try {
    const overview = await affiliatesAPI.getUserOverview(userId)
    if (seq !== overviewSeq) return
    availableQuota.value = Number(overview.available_quota || 0)
    if (selectedUser.value?.id === userId) {
      selectedUser.value = { id: userId, email: overview.email || selectedUser.value.email, username: overview.username || selectedUser.value.username }
    }
  } catch (error) {
    if (seq !== overviewSeq) return
    availableQuota.value = 0
    // 从未产生过邀请返利的用户没有返利档案，概览接口返回 USER_NOT_FOUND，可提取额度即为 0。
    if (extractApiErrorCode(error) === 'USER_NOT_FOUND') return
    overviewFailed.value = true
    showError(error)
  } finally {
    if (seq === overviewSeq) overviewLoading.value = false
  }
}

function selectUser(user: SimpleUser) {
  clearSearchTimer()
  searchSeq++
  selectedUser.value = user
  userQuery.value = ''
  userResults.value = []
  searched.value = false
  searching.value = false
  availableQuota.value = 0
  amount.value = ''
  void loadAvailableQuota(user.id)
}

function clearUser() {
  overviewSeq++
  selectedUser.value = null
  availableQuota.value = 0
  overviewLoading.value = false
  overviewFailed.value = false
  amount.value = ''
}

function fillAll() {
  amount.value = String(Math.round(availableQuota.value * LEDGER_SCALE) / LEDGER_SCALE)
}

function resetForm() {
  clearSearchTimer()
  searchSeq++
  overviewSeq++
  userQuery.value = ''
  userResults.value = []
  searched.value = false
  searching.value = false
  selectedUser.value = null
  availableQuota.value = 0
  overviewLoading.value = false
  overviewFailed.value = false
  amount.value = ''
  submitting.value = false
  pendingOperation.value = null
}

function handleClose() {
  if (submitting.value) return
  emit('close')
}

async function submit() {
  const user = selectedUser.value
  if (!user || !canSubmit.value) return
  if (!pendingOperation.value) {
    pendingOperation.value = prepareAffiliateWithdrawOperation(user.id, parsedAmount.value)
  }
  const operation = pendingOperation.value
  submitting.value = true
  try {
    const { result, replayed } = await affiliatesAPI.withdrawUserQuota(
      operation.userId,
      { amount: operation.amount },
      operation.key,
    )
    completeAffiliateWithdrawOperation(operation)
    pendingOperation.value = null
    appStore.showSuccess(
      t(replayed ? 'admin.affiliates.withdraw.replayed' : 'admin.affiliates.withdraw.success', {
        amount: `$${formatPreciseAmount(result.amount)}`,
        remaining: `$${formatPreciseAmount(result.available_quota_after)}`,
      }),
    )
    emit('success', result, user)
  } catch (error) {
    showError(error)
    // 网络错误、超时、5xx 与 408/409 时服务端可能已经登记：保留这笔登记，
    // 重试沿用同一请求与幂等键，直到拿到确定结果。
    const status = (error as { status?: number } | null)?.status
    if (!operation.outcomeUncertain && status && status >= 400 && status < 500 && status !== 408 && status !== 409) {
      completeAffiliateWithdrawOperation(operation)
      pendingOperation.value = null
    } else {
      operation.outcomeUncertain = true
    }
    void loadAvailableQuota(operation.userId)
  } finally {
    submitting.value = false
  }
}

watch(
  () => props.show,
  (show) => {
    if (!show) {
      clearSearchTimer()
      searchSeq++
      overviewSeq++
      return
    }
    if (outcomeUncertain.value) {
      if (selectedUser.value) void loadAvailableQuota(selectedUser.value.id)
      return
    }
    resetForm()
    if (props.initialUser) selectUser(props.initialUser)
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  clearSearchTimer()
  searchSeq++
  overviewSeq++
})
</script>

<style scoped>
.withdraw-form, .withdraw-field, .withdraw-user > div { display: grid; gap: 14px; min-width: 0; }
.withdraw-field, .withdraw-user > div { gap: 5px; }
.withdraw-user, .withdraw-quota > div, .withdraw-amount, .withdraw-feedback { display: flex; align-items: center; gap: 8px; min-width: 0; }
.withdraw-user, .withdraw-quota > div { justify-content: space-between; }
.withdraw-user strong, .withdraw-quota strong { overflow-wrap: anywhere; font-weight: 500; }
.withdraw-user small, .withdraw-hint, .withdraw-feedback { margin: 0; color: var(--ikun-muted); font-size: 13px; overflow-wrap: anywhere; }
.withdraw-quota { padding: 10px 12px; border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius); }
.withdraw-quota strong { color: var(--ikun-balance-text); font-variant-numeric: tabular-nums; }
.withdraw-amount > .ant-btn { flex: none; }
.withdraw-results { max-height: 190px; overflow-y: auto; }
.withdraw-results :deep(.ant-list-item) { padding: 0; }
.withdraw-results .ant-btn { width: 100%; height: auto; padding: 7px 10px; text-align: start; white-space: normal; }
.withdraw-results small { display: block; color: var(--ikun-muted); }
.withdraw-invalid { margin: 0; color: var(--ikun-vendor-warning); font-size: 13px; }
</style>
