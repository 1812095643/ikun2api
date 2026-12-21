<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { CloseOutlined, SyncOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSpin from 'ant-design-vue/es/spin'
import { adminPaymentAPI, type RefundResult } from '@/api/admin/payment'
import { usersAPI } from '@/api/admin/users'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import type { AdminPaymentOrder, PaymentAuditLog } from '@/types/payment'
import EasyPayReview from './EasyPayReview.vue'
import AdminOrderDetail from './AdminOrderDetail.vue'
import AdminRefundDialog from './AdminRefundDialog.vue'
import { orderAction, orderActionKey, type OrderAction, type OrderDrawerRequest } from './adminOrderPresentation'

type RefundPayload = Parameters<typeof adminPaymentAPI.refundOrder>[1]
const props = defineProps<{ request: OrderDrawerRequest | null; timezone?: string; scopedUserId?: number }>()
const emit = defineEmits<{ close: []; updated: []; filterUser: [id: number] }>()
const { t } = useI18n()
const appStore = useAppStore()
const order = ref<AdminPaymentOrder | null>(null)
const logs = ref<PaymentAuditLog[]>([])
const loading = ref(false)
const loadError = ref('')
const mode = ref<Exclude<OrderAction, 'queryRefund'>>()
const busy = ref<OrderAction>()
const requireForce = ref(false)
const refundWarning = ref('')
const userBalance = ref<number | null>(null)
const refundForm = ref<InstanceType<typeof AdminRefundDialog>>()
let controller: AbortController | undefined

const available = computed(() => order.value ? orderAction(order.value) : undefined)
const ready = computed(() => Boolean(order.value && !loading.value && !loadError.value))
const canViewSubscription = computed(() => order.value?.order_type === 'subscription' && Boolean(order.value.completed_at))
const footerAction = computed(() => available.value === 'refund' ? undefined : available.value)
const title = computed(() => order.value && mode.value
  ? t(orderActionKey(order.value, mode.value))
  : t('payment.admin.orderDetail'))

function errorMessage(err: unknown, fallback: string) {
  return extractI18nErrorMessage(err, t, 'payment.errors', t(fallback))
}

async function loadOrder(request: OrderDrawerRequest) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  loadError.value = ''
  try {
    const { data } = await adminPaymentAPI.getOrder(request.id, { signal: current.signal })
    if (current.signal.aborted) return
    order.value = data.order
    logs.value = data.auditLogs || data.audit_logs || []
    if (mode.value && mode.value !== available.value) leaveAction()
  } catch (err) {
    if (!current.signal.aborted) loadError.value = errorMessage(err, 'payment.admin.orderDetailUnavailable')
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

watch(() => props.request, async (request) => {
  controller?.abort()
  order.value = request?.order ?? null
  logs.value = []
  loading.value = false
  loadError.value = ''
  busy.value = undefined
  leaveAction()
  if (!request) return
  await loadOrder(request)
  if (props.request === request && request.action) beginAction(request.action)
}, { immediate: true })
onBeforeUnmount(() => controller?.abort())

watch(() => mode.value === 'refund' && order.value?.order_type !== 'subscription' ? order.value?.user_id : undefined,
  async (userId, _previous, onCleanup) => {
    userBalance.value = null
    if (userId == null) return
    let current = true
    onCleanup(() => { current = false })
    try {
      const user = await usersAPI.getById(userId)
      if (current) userBalance.value = user.balance ?? null
    } catch {
      // 余额仅作提示，提交时仍由后端核对；读取不到余额不影响处理。
    }
  })

function leaveAction() {
  mode.value = undefined
  requireForce.value = false
  refundWarning.value = ''
}

function beginAction(action: OrderAction) {
  if (!ready.value || busy.value || action !== available.value) return
  if (action === 'queryRefund') void performAction(action)
  else mode.value = action
}

function reportRefund(result: RefundResult) {
  if (result.success) appStore.showSuccess(t('payment.admin.refundSuccess'))
  else if (result.pending || /^gateway refund is (?:still )?pending confirmation$/.test(result.warning ?? '')) {
    appStore.showInfo(t('payment.admin.refundPending'))
  } else {
    appStore.showError(result.warning || t('payment.admin.orderActionUnavailable'))
    return false
  }
  return true
}

async function performAction(action: OrderAction, payload?: RefundPayload) {
  const request = props.request
  if (!request || !ready.value || busy.value || action !== available.value) return
  busy.value = action
  let refresh = true
  try {
    if (action === 'cancel') {
      const { data } = await adminPaymentAPI.cancelOrder(request.id)
      // 网关可能在取消前已经收款，不能把状态同步误报为取消成功。
      if (data.message === 'already_paid') appStore.showInfo(t('payment.admin.orderAlreadyPaid'))
      else appStore.showSuccess(t('payment.admin.orderCancelled'))
    } else if (action === 'retry') {
      await adminPaymentAPI.retryRecharge(request.id)
      appStore.showSuccess(t('payment.admin.retrySuccess'))
    } else if (action === 'queryRefund') {
      const { data } = await adminPaymentAPI.queryRefund(request.id)
      reportRefund(data)
    } else if (payload) {
      const { data } = await adminPaymentAPI.refundOrder(request.id, payload)
      if (data.require_force) {
        refresh = false
        if (props.request === request) {
          requireForce.value = true
          refundWarning.value = data.warning || ''
        }
        return
      }
      if (!reportRefund(data)) return
    }
    if (props.request === request) leaveAction()
  } catch (err) {
    appStore.showError(errorMessage(err, 'payment.admin.orderActionUnavailable'))
  } finally {
    if (refresh) emit('updated')
    if (props.request === request) {
      busy.value = undefined
      if (refresh) void loadOrder(request)
    }
  }
}

function close() {
  if (!busy.value) emit('close')
}
</script>

<template>
  <AntDrawer :open="Boolean(request)" width="min(100%, 620px)" root-class-name="admin-order-drawer"
    :mask-closable="!busy" :keyboard="!busy" :closable="false" destroy-on-close @close="close">
    <template #title>
      <div class="order-drawer-heading">
        <h2 class="order-drawer-title">{{ title }}</h2>
        <span v-if="request" class="order-drawer-id">#{{ request.id }}</span>
      </div>
    </template>
    <template #extra>
      <AntButton type="text" shape="circle" class="order-drawer-close" :aria-label="t('common.close')"
        :title="t('common.close')" :disabled="Boolean(busy)" @click="close">
        <template #icon><CloseOutlined /></template>
      </AntButton>
    </template>
    <AntAlert v-if="loadError" type="warning" show-icon :message="loadError" class="order-drawer-warning">
      <template #action>
        <AntButton v-if="request" type="link" size="small" @click="loadOrder(request)">{{ t('common.tryAgain') }}</AntButton>
      </template>
    </AntAlert>
    <AntSpin :spinning="loading">
      <div v-if="order" class="order-drawer-content">
        <AdminRefundDialog v-if="mode === 'refund'" ref="refundForm" :order="order" :user-balance="userBalance"
          :submitting="busy === 'refund'" :require-force="requireForce" :warning="refundWarning"
          @confirm="performAction('refund', $event)" />
        <template v-else>
          <AntAlert v-if="mode" :type="mode === 'cancel' ? 'warning' : 'info'" show-icon
            :message="t(mode === 'cancel' ? 'payment.admin.orderConfirmCancelHint' : 'payment.admin.orderConfirmFulfillHint')" />
          <AdminOrderDetail :order="order" :logs="logs" :timezone="timezone"
            :scoped-user-id="scopedUserId" :locked="Boolean(busy)" @filter-user="emit('filterUser', $event)">
            <template v-if="!mode && available === 'refund'" #paymentActions>
              <AntButton danger :disabled="!ready || Boolean(busy)" @click="beginAction('refund')">
                {{ t(orderActionKey(order, 'refund')) }}
              </AntButton>
            </template>
          </AdminOrderDetail>
          <EasyPayReview v-if="!mode && ready && !busy && order.first_recharge && order.provider_key === 'easypay' &&
            (order.status === 'PENDING' || order.status === 'REFUND_PENDING')" :key="order.id + order.status"
            :order="order" :logs="logs" @updated="emit('updated'); request && loadOrder(request)" />
        </template>
      </div>
      <div v-else-if="loading" class="order-drawer-loading" />
    </AntSpin>

    <template v-if="mode || footerAction || canViewSubscription" #footer>
      <div class="order-drawer-footer">
        <template v-if="mode">
          <AntButton :disabled="Boolean(busy)" @click="leaveAction">{{ t('payment.admin.orderBackDetail') }}</AntButton>
          <AntButton v-if="mode === 'refund'" type="primary" danger html-type="submit" form="admin-order-refund"
            :disabled="!ready || !refundForm?.canSubmit" :loading="busy === 'refund'">
            {{ t('payment.admin.confirmRefund') }}
          </AntButton>
          <AntButton v-else type="primary" :danger="mode === 'cancel'" :disabled="!ready" :loading="busy === mode"
            @click="performAction(mode)">{{ t(mode === 'cancel' ? 'payment.admin.orderConfirmCancel' : 'payment.admin.orderConfirmFulfill') }}</AntButton>
        </template>
        <template v-else>
          <RouterLink v-if="order && canViewSubscription && !busy"
            class="order-subscription-link"
            :to="{ name: 'AdminSubscriptions', query: { user_id: String(order.user_id), tab: order.full_refund_only ? undefined : 'legacy' } }">
            {{ t('payment.admin.orderViewSubscription') }}
          </RouterLink>
          <AntButton v-if="order && footerAction" :type="footerAction === 'cancel' ? 'default' : 'primary'"
            :danger="footerAction === 'cancel'" :disabled="!ready || Boolean(busy)"
            :loading="busy === footerAction" @click="beginAction(footerAction)">
            <template v-if="footerAction === 'queryRefund'" #icon><SyncOutlined /></template>
            {{ t(orderActionKey(order, footerAction)) }}
          </AntButton>
        </template>
      </div>
    </template>
  </AntDrawer>
</template>

<style scoped>
.order-drawer-heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; }
.order-drawer-title { margin: 0; font: inherit; }
.order-drawer-id { color: var(--ikun-muted); font-variant-numeric: tabular-nums; }
.order-drawer-close, .order-drawer-close :deep(.anticon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.order-drawer-warning { margin-bottom: 14px; }
.order-drawer-content { display: grid; gap: 14px; min-width: 0; }
.order-drawer-loading { min-height: 110px; }
.order-drawer-footer { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 8px; }
.order-drawer-footer .ant-btn, .order-drawer-footer :deep(.anticon), .order-drawer-footer :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.order-subscription-link { margin-inline-end: auto; color: var(--ikun-accent, #1677ff); }
.order-subscription-link:hover { text-decoration: underline; }
</style>
