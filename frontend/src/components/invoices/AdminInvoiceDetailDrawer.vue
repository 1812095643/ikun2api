<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDescriptions, { DescriptionsItem as AntDescriptionsItem } from 'ant-design-vue/es/descriptions'
import { Textarea as AntTextarea } from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'
import AntTag from 'ant-design-vue/es/tag'
import AntTimeline, { TimelineItem as AntTimelineItem } from 'ant-design-vue/es/timeline'
import type { InvoiceApproval, InvoiceRequest, InvoiceStatus, InvoiceTemplate } from '@/types/invoices'
import { useClipboard } from '@/composables/useClipboard'
import InvoiceAdminDrawer from './InvoiceAdminDrawer.vue'
import InvoiceDisplayAmount from './InvoiceDisplayAmount.vue'
import InvoicePaper from './InvoicePaper.vue'
import InvoiceReviewForm from './InvoiceReviewForm.vue'
import InvoiceUploadForm from './InvoiceUploadDialog.vue'
import { canReviewInvoice, invoiceDate, invoiceNextAction, invoiceStatusColor, type InvoiceAction } from './adminInvoiceUi'
import { invoiceClipboardText } from './invoiceClipboard'

const props = defineProps<{
  id: number; invoice?: InvoiceRequest; initialAction?: InvoiceAction; template?: InvoiceTemplate
  busy: boolean; loading: boolean; error: string; templateLoading: boolean; templateError: string
}>()
const emit = defineEmits<{
  close: []; refresh: []; reloadTemplate: []; review: [input: InvoiceApproval]; reject: [note: string]
  remove: []; upload: [number: string, file: File]
}>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const mode = ref<InvoiceAction>()
const rejectNote = ref('')
const uploadForm = ref<InstanceType<typeof InvoiceUploadForm>>()
watch(() => props.invoice, invoice => {
  mode.value = invoice && props.initialAction === invoiceNextAction(invoice.status) ? props.initialAction : undefined
  rejectNote.value = ''
}, { immediate: true })
const actionTitle = computed(() => {
  if (mode.value === 'review') return t(props.invoice?.preview ? 'invoices.revisePreview' : 'invoices.review')
  if (mode.value === 'upload') return t(props.invoice?.status === 'delivery_failed' ? 'invoices.reupload' : 'invoices.uploadShort')
  if (mode.value === 'reject') return t('invoices.reject')
  if (mode.value === 'delete') return t('invoices.deleteRequest')
  return t('invoices.detailTitle')
})
const sourceOrders = computed(() => {
  const invoice = props.invoice
  if (!invoice) return []
  return invoice.source_order_ids?.length ? invoice.source_order_ids : invoice.source_order_id ? [invoice.source_order_id] : []
})
const expired = computed(() => props.invoice?.attachment_expires_at &&
  Date.parse(props.invoice.attachment_expires_at) <= Date.now())
const notes: Partial<Record<InvoiceStatus, { key: string; type: 'info' | 'warning' }>> = {
  awaiting_payment: { key: 'payWaiting', type: 'info' },
  awaiting_issue: { key: 'issueHint', type: 'info' },
  awaiting_delivery: { key: 'sendingHint', type: 'info' },
  delivery_failed: { key: 'sendFailed', type: 'warning' },
}
const statusNote = computed(() => props.invoice ? notes[props.invoice.status] : undefined)

function openAction(action?: InvoiceAction) {
  if (props.busy || props.loading) return
  rejectNote.value = ''
  mode.value = action
}
function submitReject() {
  if (!props.busy && rejectNote.value.trim()) emit('reject', rejectNote.value.trim())
}
</script>

<template>
  <InvoiceAdminDrawer :title="actionTitle" :reference="id" :busy="busy" width="min(100%, 960px)" @close="emit('close')">
    <AntAlert v-if="error" class="invoice-detail-error" show-icon type="warning" :message="error">
      <template #action>
        <AntButton type="link" size="small" :disabled="busy" @click="emit('refresh')">{{ t('invoices.refresh') }}</AntButton>
      </template>
    </AntAlert>
    <AntSpin :spinning="loading">
      <template v-if="invoice">
        <div class="invoice-detail-top">
          <div class="invoice-detail-summary">
            <AntTag :color="invoiceStatusColor(invoice.status)">{{ t('invoices.status.' + invoice.status) }}</AntTag>
            <InvoiceDisplayAmount v-if="mode !== 'review'" :amount="invoice.requested_amount" :currency="invoice.currency" />
            <span class="invoice-detail-name">{{ invoice.preview?.header.name || invoice.header.name }}</span>
          </div>
          <div v-if="!mode" class="invoice-detail-actions">
            <AntButton size="small" type="text" :disabled="busy || loading" @click="emit('refresh')">
              <template #icon><ReloadOutlined /></template>{{ t('common.refresh') }}
            </AntButton>
            <AntButton size="small" :disabled="busy" @click="copyToClipboard(invoiceClipboardText(invoice, t))">
              <template #icon><CopyOutlined /></template>{{ t('invoices.copyInfo') }}
            </AntButton>
            <template v-if="canReviewInvoice(invoice.status)">
              <AntButton size="small" :disabled="busy || loading" @click="openAction('reject')">{{ t('invoices.reject') }}</AntButton>
              <AntButton size="small" type="primary" :disabled="busy || loading" @click="openAction('review')">
                {{ t(invoice.preview ? 'invoices.revisePreview' : 'invoices.reviewShort') }}
              </AntButton>
            </template>
            <AntButton v-else-if="invoiceNextAction(invoice.status) === 'upload'" type="primary" size="small"
              :disabled="busy || loading" @click="openAction('upload')">
              {{ t(invoice.status === 'delivery_failed' ? 'invoices.replaceAttachment' : 'invoices.uploadShort') }}
            </AntButton>
            <AntButton v-else-if="invoice.status === 'rejected'" danger size="small" :disabled="busy || loading" @click="openAction('delete')">
              {{ t('invoices.deleteRequest') }}
            </AntButton>
          </div>
        </div>

        <div v-if="mode" class="invoice-detail-form">
          <template v-if="mode === 'review'">
            <InvoiceReviewForm v-if="template && invoice.review_amounts" :invoice="invoice" :template="template"
              :amounts="invoice.review_amounts" :busy="busy" @submit="emit('review', $event)" />
            <AntSpin v-else-if="templateLoading" class="invoice-detail-loading" />
            <AntAlert v-else type="warning" show-icon :message="templateError || t('invoices.loadFailed')">
              <template #action><AntButton type="link" size="small" @click="template ? emit('refresh') : emit('reloadTemplate')">{{ t('common.tryAgain') }}</AntButton></template>
            </AntAlert>
          </template>
          <InvoiceUploadForm v-else-if="mode === 'upload'" ref="uploadForm" :number="invoice.number" :email="invoice.header.email" :busy="busy"
            @submit="(number, file) => emit('upload', number, file)" />
          <form v-else-if="mode === 'reject'" id="admin-invoice-reject" @submit.prevent="submitReject">
            <label class="invoice-reject-field">
              <span>{{ t('invoices.rejectReason') }}</span>
              <AntTextarea v-model:value="rejectNote" :rows="4" :maxlength="1000" :disabled="busy" required />
            </label>
          </form>
          <AntAlert v-else type="warning" show-icon :message="t('invoices.deleteHint')" />
        </div>

        <template v-else>
          <AntAlert v-if="statusNote" class="invoice-state-note" show-icon :type="statusNote.type" :message="t('invoices.' + statusNote.key)" />
          <div class="admin-invoice-detail-grid">
            <div class="invoice-main-detail">
              <InvoicePaper v-if="invoice.preview" :preview="invoice.preview" :version="invoice.version" />
              <AntDescriptions v-else :title="t('invoices.buyer')" size="small" layout="vertical" :column="2" :colon="false">
                <AntDescriptionsItem :label="t('invoices.name')">
                  {{ invoice.header.name }} · {{ t(invoice.header.kind === 'personal' ? 'invoices.personal' : 'invoices.company') }}
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.header.tax_id" :label="t('invoices.taxId')">{{ invoice.header.tax_id }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.header.address" :label="t('invoices.address')">{{ invoice.header.address }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.header.phone" :label="t('invoices.phone')">{{ invoice.header.phone }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.header.bank" :label="t('invoices.bank')">{{ invoice.header.bank }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.header.bank_account" :label="t('invoices.bankAccount')">{{ invoice.header.bank_account }}</AntDescriptionsItem>
              </AntDescriptions>

              <AntDescriptions :title="t('invoices.fulfillmentInfo')" size="small" layout="vertical" :column="2" :colon="false">
                <AntDescriptionsItem :label="t('invoices.email')">{{ invoice.header.email || '—' }}</AntDescriptionsItem>
                <AntDescriptionsItem :label="t('invoices.created')">{{ invoiceDate(invoice.created_at, locale) }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="sourceOrders.length || invoice.source_redeem_ids?.length" :label="t('invoices.sourceOrder')" :span="2">
                  <div class="invoice-source-list">
                    <AntTag v-for="order in sourceOrders" :key="'order-' + order">
                      <RouterLink class="invoice-order-link" :to="{ name: 'AdminOrders', query: { order_id: String(order) } }">#{{ order }}</RouterLink>
                    </AntTag>
                    <AntTag v-for="entry in invoice.source_redeem_ids" :key="'recharge-' + entry">R-{{ entry }}</AntTag>
                  </div>
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.number" :label="t('invoices.billNumber')">{{ invoice.number }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.preview" :label="t('invoices.fee')">
                  <InvoiceDisplayAmount :amount="invoice.fee" :currency="invoice.fee_currency" />
                  <span class="invoice-muted"> · {{ t(invoice.platform_pays ? 'invoices.platform' : 'invoices.customer') }}</span>
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.balance_paid_usd" :label="t('invoices.balancePaid')">
                  <InvoiceDisplayAmount :amount="invoice.balance_paid_usd" currency="USD" />
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.payment_order_id" :label="t('invoices.payOrder')">
                  <RouterLink class="invoice-order-link" :to="{ name: 'AdminOrders', query: { order_id: String(invoice.payment_order_id) } }">
                    #{{ invoice.payment_order_id }}
                  </RouterLink>
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.sent_at" :label="t('invoices.sentAt')">{{ invoiceDate(invoice.sent_at, locale) }}</AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.attachment_expires_at && !expired" :label="t('invoices.attachmentUntil')">
                  {{ invoiceDate(invoice.attachment_expires_at, locale) }}
                </AntDescriptionsItem>
              </AntDescriptions>
              <p v-if="invoice.status === 'completed' && expired" class="invoice-muted">{{ t('invoices.expired') }}</p>
              <p v-if="invoice.resend_requested_at" class="invoice-muted">
                {{ t(invoice.resent_at ? 'invoices.resent' : invoice.mail_failed ? 'invoices.resendFailed' : 'invoices.resendQueued') }}
              </p>
            </div>

            <aside class="invoice-detail-aside">
              <AntDescriptions :title="t('invoices.applicant')" size="small" layout="vertical" :column="1" :colon="false">
                <AntDescriptionsItem :label="invoice.applicant?.username || '#' + invoice.user_id">
                  {{ invoice.applicant?.email || '#' + invoice.user_id }}
                </AntDescriptionsItem>
                <AntDescriptionsItem v-if="invoice.applicant?.notes" :label="t('invoices.userNote')">{{ invoice.applicant.notes }}</AntDescriptionsItem>
                <template v-if="invoice.applicant">
                  <AntDescriptionsItem :label="t('invoices.paidRecharges')">
                    <div class="invoice-applicant-currencies">
                      <InvoiceDisplayAmount v-for="(amount, currency) in invoice.applicant.paid_recharges" :key="currency" :amount="amount" :currency="String(currency)" />
                      <span v-if="!Object.keys(invoice.applicant.paid_recharges ?? {}).length">0</span>
                    </div>
                  </AntDescriptionsItem>
                  <AntDescriptionsItem :label="t('invoices.recharged')">
                    <InvoiceDisplayAmount :amount="invoice.applicant.total_recharged.toFixed(2)" currency="USD" />
                  </AntDescriptionsItem>
                </template>
              </AntDescriptions>

              <section v-if="invoice.events?.length" class="invoice-timeline">
                <h3>{{ t('invoices.timeline') }}</h3>
                <AntTimeline>
                  <AntTimelineItem v-for="(entry, index) in invoice.events" :key="index">
                    <div>{{ t('invoices.events.' + entry.kind, entry.kind) }}</div>
                    <time class="invoice-muted" :datetime="entry.created_at">{{ invoiceDate(entry.created_at, locale) }}</time>
                    <p v-if="entry.note" class="invoice-event-note">{{ entry.note }}</p>
                  </AntTimelineItem>
                </AntTimeline>
              </section>
            </aside>
          </div>
        </template>
      </template>
      <div v-else-if="loading" class="invoice-detail-loading" />
    </AntSpin>

    <template v-if="mode" #footer>
      <AntButton :disabled="busy" @click="openAction()">{{ t('invoices.backDetail') }}</AntButton>
      <AntButton v-if="mode === 'review'" type="primary" html-type="submit" form="admin-invoice-review"
        :disabled="!template || !invoice?.review_amounts || loading" :loading="busy">
        {{ actionTitle }}
      </AntButton>
      <AntButton v-else-if="mode === 'upload'" type="primary" html-type="submit" form="admin-invoice-upload"
        :disabled="!uploadForm?.canSubmit || loading" :loading="busy">
        {{ t(invoice?.status === 'delivery_failed' ? 'invoices.reupload' : 'invoices.upload') }}
      </AntButton>
      <AntButton v-else-if="mode === 'reject'" type="primary" danger html-type="submit" form="admin-invoice-reject"
        :disabled="!rejectNote.trim() || loading" :loading="busy">{{ t('invoices.reject') }}</AntButton>
      <AntButton v-else type="primary" danger :disabled="loading" :loading="busy" @click="emit('remove')">{{ t('common.delete') }}</AntButton>
    </template>
  </InvoiceAdminDrawer>
</template>

<style scoped>
.invoice-detail-top, .invoice-detail-summary, .invoice-detail-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.invoice-detail-top { justify-content: space-between; gap: 10px; padding-bottom: 13px; border-bottom: 1px solid var(--ikun-line); }
.invoice-detail-summary .ant-tag, .invoice-source-list .ant-tag { margin-inline-end: 0; }
.invoice-detail-name { overflow-wrap: anywhere; }
.invoice-detail-actions { margin-inline-start: auto; }
.invoice-detail-actions .ant-btn, .invoice-detail-actions :deep(.anticon), .invoice-detail-actions :deep(.ant-btn-icon) {
  display: inline-flex; align-items: center; justify-content: center;
}
.invoice-detail-error { margin-bottom: 14px; }
.invoice-state-note, .invoice-detail-form, .admin-invoice-detail-grid { margin-top: 16px; }
.invoice-detail-loading { min-height: 100px; }
.admin-invoice-detail-grid { display: grid; gap: 20px; }
.invoice-main-detail, .invoice-detail-aside { display: grid; align-content: start; gap: 16px; min-width: 0; }
.admin-invoice-detail-grid :deep(.ant-descriptions-item-content) { overflow-wrap: anywhere; }
.admin-invoice-detail-grid :deep(.ant-descriptions-header) { margin-bottom: 8px; }
.invoice-order-link { color: var(--ikun-accent); }
.invoice-order-link:hover { text-decoration: underline; }
.invoice-source-list, .invoice-applicant-currencies { display: flex; flex-wrap: wrap; gap: 6px; }
.invoice-source-list { max-height: 8rem; overflow: auto; }
.invoice-muted { color: var(--ikun-muted); font-size: var(--ikun-text-caption, 12px); margin: 0; }
.invoice-timeline h3 { font-size: var(--ikun-nav-font-size, 15px); margin: 0 0 12px; }
.invoice-event-note { margin: 5px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; }
.invoice-reject-field { display: grid; gap: 6px; }
@media (min-width: 880px) {
  .admin-invoice-detail-grid { grid-template-columns: minmax(0, 1fr) minmax(210px, 27%); }
  .invoice-detail-aside { border-inline-start: 1px solid var(--ikun-line); padding-inline-start: 16px; }
}
@media (max-width: 640px) {
  .invoice-detail-actions { margin-inline-start: 0; }
}
</style>
