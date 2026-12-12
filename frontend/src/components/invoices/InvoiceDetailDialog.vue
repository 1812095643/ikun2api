<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import { invoiceClipboardText } from './invoiceClipboard'
import { invoiceSourceNumbers } from './invoiceFunding'
import InvoicePaper from './InvoicePaper.vue'
import InvoiceReviewForm from './InvoiceReviewForm.vue'
import InvoiceFeePayment from './InvoiceFeePayment.vue'
import { formatPaymentAmount } from '@/components/payment/currency'
import { invoiceAmount } from '@/types/invoices'
import type { InvoiceApproval, InvoiceRequest, InvoiceTemplate } from '@/types/invoices'

const props = defineProps<{ invoice: InvoiceRequest; admin: boolean; template?: InvoiceTemplate; onlinePayment?: boolean; busy: boolean; error: string }>()
const emit = defineEmits<{
  close: []; refresh: []; confirm: []; revise: [note: string, email: string, amount: string]; resend: []; pay: []; payBalance: [usd: string]; upload: [];
  review: [form: InvoiceApproval]; reject: [note: string]
}>()
const { copyToClipboard } = useClipboard()
const { t, locale } = useI18n()
const view = ref<'review'|'reject'|'comment'|'confirm'|'resend'>()
const note = ref('')
const email = ref('')
const revisedAmount = ref('')
const invoice = computed(() => props.invoice)
const sourceNumbers = computed(() => invoiceSourceNumbers(invoice.value))
const canReview = computed(() => ['pending_review', 'awaiting_confirmation', 'needs_revision'].includes(invoice.value.status))
const canResend = computed(() => invoice.value.status === 'completed' && invoice.value.sent_at && !invoice.value.resend_requested_at &&
  invoice.value.attachment_expires_at && Date.parse(invoice.value.attachment_expires_at) > Date.now())
const hasFooter = computed(() => {
  if (view.value) return view.value === 'confirm' || view.value === 'resend'
  return props.admin
    ? canReview.value || ['awaiting_issue', 'delivery_failed'].includes(invoice.value.status)
    : invoice.value.status === 'awaiting_confirmation' || !!canResend.value
})
const expired = computed(() => invoice.value.attachment_expires_at && Date.parse(invoice.value.attachment_expires_at) <= Date.now())
const money = computed(() => formatPaymentAmount(
  invoice.value.platform_pays && !props.admin ? 0 : Number(invoice.value.fee), invoice.value.fee_currency, locale.value,
))

function date(value: string) {
  return new Date(value).toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'short' })
}
function open(next: typeof view.value) {
  note.value = ''
  email.value = ''
  revisedAmount.value = ''
  view.value = next
}
</script>

<template>
  <WorkspaceDialog :open="true" drawer :title="t('invoices.reference', { id: invoice.id })" :busy="busy"
    class="invoice-detail-dialog" :class="{ 'invoice-has-footer': hasFooter }" @update:open="emit('close')">
    <div class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <AntTag :color="invoice.status === 'awaiting_payment' ? 'warning' : 'processing'">{{ t('invoices.status.' + invoice.status) }}</AntTag>
        <div class="ml-auto flex flex-wrap gap-2">
          <AntButton v-if="admin" @click="copyToClipboard(invoiceClipboardText(invoice, t))">{{ t('invoices.copyInfo') }}</AntButton>
          <AntButton :disabled="busy || !!view" @click="emit('refresh')">{{ t('invoices.refresh') }}</AntButton>
        </div>
      </div>
      <div class="invoice-detail-grid">
        <div class="min-w-0 space-y-3">
          <InvoiceReviewForm v-if="view === 'review' && template" :invoice="invoice" :template="template" :busy="busy"
            @submit="emit('review', $event)" @close="open(undefined)" />
          <InvoicePaper v-else-if="invoice.preview" :preview="invoice.preview" :version="invoice.version" />
          <dl v-else class="invoice-detail-card grid gap-4 p-4 sm:grid-cols-2">
            <div><dt>{{ t('invoices.name') }}</dt><dd class="break-words font-medium">{{ invoice.header.name }}</dd></div>
            <div v-if="invoice.header.tax_id"><dt>{{ t('invoices.taxId') }}</dt><dd class="break-all font-mono">{{ invoice.header.tax_id }}</dd></div>
            <div><dt>{{ t('invoices.requestedAmount') }}</dt><dd class="mt-1 font-mono">{{ invoiceAmount(invoice.requested_amount, invoice.currency) }}</dd></div>
          </dl>
          <form v-if="view === 'comment' || view === 'reject'" class="invoice-detail-card space-y-3 p-4"
            @submit.prevent="view === 'comment' ? emit('revise', note, email, revisedAmount) : emit('reject', note)">
            <label class="block"><span class="input-label">{{ t(view === 'comment' ? 'invoices.comment' : 'invoices.rejectReason') }}</span>
              <textarea v-model.trim="note" class="input" rows="3" maxlength="1000" required />
            </label>
            <template v-if="view === 'comment'">
              <label class="block"><span class="input-label">{{ t('invoices.newEmail') }}</span>
                <input v-model.trim="email" class="input" type="email" maxlength="254" />
              </label>
              <label class="block"><span class="input-label">{{ t('invoices.newAmount') }} · {{ invoice.currency }}</span>
                <input v-model.trim="revisedAmount" class="input font-mono" inputmode="decimal" pattern="[0-9]{1,12}(\.[0-9]{1,3})?" maxlength="16" />
              </label>
            </template>
            <div class="flex justify-end gap-2">
              <AntButton :disabled="busy" @click="open(undefined)">{{ t('common.cancel') }}</AntButton>
              <AntButton html-type="submit" type="primary" :disabled="busy">{{ t(view === 'comment' ? 'invoices.sendComment' : 'invoices.reject') }}</AntButton>
            </div>
          </form>
          <p v-if="invoice.status === 'awaiting_issue'" class="rounded-lg bg-primary-500/10 px-3 py-2 text-sm">{{ t('invoices.issueHint') }}</p>
          <p v-if="admin && invoice.status === 'awaiting_payment'" class="rounded-lg bg-amber-500/10 px-3 py-2 text-sm">{{ t('invoices.payWaiting') }}</p>
          <InvoiceFeePayment v-if="!admin && invoice.status === 'awaiting_payment'"
            :fee="invoice.fee" :currency="invoice.fee_currency" :usd="invoice.balance_payment_usd"
            :order-id="invoice.payment_order_id" :online-enabled="!!onlinePayment" :busy="busy"
            @online="emit('pay')" @debit="emit('payBalance', $event)" />
          <p v-if="invoice.status === 'awaiting_delivery'" class="rounded-lg bg-primary-500/10 px-3 py-2 text-sm">{{ t('invoices.sendingHint') }}</p>
          <p v-if="invoice.status === 'delivery_failed'" class="rounded-lg bg-amber-500/10 px-3 py-2 text-sm">{{ t('invoices.sendFailed') }}</p>
        </div>

        <aside class="min-w-0 space-y-4">
          <dl class="invoice-detail-card space-y-3 p-3">
            <div v-if="admin"><dt>{{ t('invoices.applicant') }}</dt><dd class="break-words font-semibold">{{ invoice.applicant?.username || invoice.applicant?.email }} <small class="invoice-detail-muted font-mono">#{{ invoice.user_id }}</small></dd><dd class="invoice-detail-muted break-all text-xs">{{ invoice.applicant?.email }}</dd></div>
            <template v-if="admin && invoice.applicant"><div><dt>{{ t('invoices.userNote') }}</dt><dd class="break-words text-sm">{{ invoice.applicant.notes || '—' }}</dd></div><div><dt>{{ t('invoices.paidRecharges') }}</dt><dd v-if="!Object.keys(invoice.applicant.paid_recharges ?? {}).length" class="font-mono">0</dd><dd v-for="(value, code) in invoice.applicant.paid_recharges" :key="code" class="font-mono">{{ code }} {{ value }}</dd></div><div><dt>{{ t('invoices.recharged') }}</dt><dd class="font-mono">USD {{ invoice.applicant.total_recharged.toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}</dd></div></template>
            <div v-if="sourceNumbers.length"><dt>{{ t('invoices.sourceOrder') }}</dt><dd class="break-words tabular-nums">{{ sourceNumbers.join(', ') }}</dd></div>
            <div><dt>{{ t('invoices.email') }}</dt><dd class="break-all text-sm font-medium">{{ invoice.header.email }}</dd></div>
            <div v-if="invoice.preview" class="invoice-detail-rule pt-3">
              <dt>{{ t('invoices.fee') }} · {{ t(invoice.platform_pays ? 'invoices.platform' : 'invoices.customer') }}</dt>
              <dd class="font-mono text-base font-semibold">{{ money }}</dd>
            </div>
            <div v-if="invoice.balance_paid_usd"><dt>{{ t('invoices.balancePaid') }}</dt><dd class="font-mono">{{ invoiceAmount(invoice.balance_paid_usd, 'USD') }}</dd></div>
            <div v-if="invoice.payment_order_id"><dt>{{ t('invoices.payOrder') }}</dt><dd class="font-mono">#{{ invoice.payment_order_id }}</dd></div>
            <div v-if="invoice.number"><dt>{{ t('invoices.billNumber') }}</dt><dd class="break-all font-mono text-sm">{{ invoice.number }}</dd></div>
            <div v-if="invoice.sent_at"><dt>{{ t('invoices.sentAt') }}</dt><dd class="text-sm">{{ date(invoice.sent_at) }}</dd></div>
            <div v-if="invoice.attachment_expires_at && !expired"><dt>{{ t('invoices.attachmentUntil') }}</dt><dd class="text-sm">{{ date(invoice.attachment_expires_at) }}</dd></div>
          </dl>
          <p v-if="invoice.status === 'completed' && expired" class="invoice-detail-muted text-xs">{{ t('invoices.expired') }}</p>
          <p v-if="invoice.resend_requested_at" class="invoice-detail-muted text-xs">{{ t(invoice.resent_at ? 'invoices.resent' : invoice.mail_failed ? 'invoices.resendFailed' : 'invoices.resendQueued') }}</p>
          <section>
            <h3 class="mb-2 text-sm font-semibold">{{ t('invoices.timeline') }}</h3>
            <ol>
              <li v-for="(event, index) in invoice.events" :key="index" class="invoice-detail-rule py-2">
                <p class="text-sm">{{ t('invoices.events.' + event.kind) }}</p>
                <time :datetime="event.created_at" class="invoice-detail-muted text-xs">{{ date(event.created_at) }}</time>
                <p v-if="event.note" class="invoice-detail-muted mt-1 whitespace-pre-wrap break-words text-sm">{{ event.note }}</p>
              </li>
            </ol>
          </section>
        </aside>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    </div>
    <template #footer>
      <template v-if="view === 'confirm' || view === 'resend'">
        <p class="mr-auto self-center text-sm">{{ t(view === 'confirm' ? 'invoices.confirmBody' : 'invoices.resendHint') }}</p>
        <AntButton :disabled="busy" @click="open(undefined)">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :disabled="busy" @click="view === 'confirm' ? emit('confirm') : emit('resend')">{{ t(view === 'confirm' ? 'invoices.confirmPreview' : 'invoices.resend') }}</AntButton>
      </template>
      <template v-else-if="!view">
        <template v-if="admin">
          <AntButton v-if="canReview" :disabled="busy" @click="open('reject')">{{ t('invoices.reject') }}</AntButton>
          <AntButton v-if="canReview" type="primary" :disabled="busy || !template" @click="open('review')">{{ t(invoice.preview ? 'invoices.revisePreview' : 'invoices.review') }}</AntButton>
          <AntButton v-if="invoice.status === 'awaiting_issue' || invoice.status === 'delivery_failed'" type="primary" :disabled="busy" @click="emit('upload')">{{ t(invoice.status === 'delivery_failed' ? 'invoices.reupload' : 'invoices.upload') }}</AntButton>
        </template>
        <template v-else>
          <template v-if="invoice.status === 'awaiting_confirmation'">
            <AntButton :disabled="busy" @click="open('comment')">{{ t('invoices.addComment') }}</AntButton>
            <AntButton type="primary" :disabled="busy" @click="open('confirm')">{{ t('invoices.confirm') }}</AntButton>
          </template>
          <AntButton v-else-if="canResend" :disabled="busy" @click="open('resend')">{{ t('invoices.resend') }}</AntButton>
        </template>
      </template>
    </template>
  </WorkspaceDialog>
</template>

<style scoped>
:global(.invoice-detail-dialog.workspace-dialog.workspace-dialog-drawer[open]) {
  --ws-surface: var(--ikun-panel, Canvas);
  --ws-soft: var(--ikun-nav-hover);
  --ws-line: var(--ikun-line);
  --ws-text: var(--ikun-text, CanvasText);
  --ws-primary: var(--ikun-accent);
  --invoice-detail-soft: color-mix(in srgb, var(--ws-text) 3%, var(--ws-surface));
  width: min(69rem, 100%);
  border-radius: 0;
  background: var(--ws-surface);
  color: var(--ws-text);
  box-shadow: -12px 0 44px rgb(0 0 0 / .18);
  font-family: var(--ikun-font-ui);
}
:global(.invoice-detail-dialog.workspace-dialog::backdrop) { background: rgb(0 0 0 / .45); backdrop-filter: none; }
.invoice-detail-dialog :deep(.workspace-dialog-header) { align-items: center; }
.invoice-detail-dialog :deep(.workspace-dialog-header .ws-icon-btn) {
  border-color: transparent;
  border-radius: 6px;
  background: transparent;
  color: var(--ikun-muted);
}
.invoice-detail-dialog :deep(.workspace-dialog-header .ws-icon-btn:hover:not(:disabled)) {
  background: var(--ws-soft);
  color: var(--ws-text);
}
.invoice-detail-dialog :deep(.workspace-dialog-footer) { display: none; }
.invoice-detail-dialog.invoice-has-footer :deep(.workspace-dialog-footer) {
  position: sticky;
  bottom: 0;
  z-index: 1;
  display: flex;
  flex-wrap: wrap;
  padding-block: .75rem;
  border-block-start: 1px solid var(--ws-line);
  background: var(--ws-surface);
}
.invoice-detail-dialog :deep(.input) {
  border-color: var(--ws-line);
  border-radius: 6px;
  background: var(--ikun-canvas);
  color: var(--ws-text);
}
.invoice-detail-dialog :deep(.input:focus) { border-color: var(--ws-primary); box-shadow: 0 0 0 2px color-mix(in srgb, var(--ws-primary) 25%, transparent); }
.invoice-detail-dialog :deep(.input-label) { color: var(--ikun-muted); }
.invoice-detail-card {
  border: 1px solid var(--ws-line);
  border-radius: var(--ikun-radius);
  background: var(--invoice-detail-soft);
}
.invoice-detail-card dt, .invoice-detail-muted { color: var(--ikun-muted); }
.invoice-detail-card dt { font-size: 12px; }
.invoice-detail-rule { border-block-start: 1px solid var(--ws-line); }
.invoice-detail-grid { display: grid; gap: 1rem; }
@media (min-width: 960px) { .invoice-detail-grid { grid-template-columns: minmax(0, 1fr) clamp(13.5rem, 25%, 16rem); } }
</style>
