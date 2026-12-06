<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import { invoiceClipboardText } from './invoiceClipboard'
import InvoicePaper from './InvoicePaper.vue'
import InvoiceReviewForm from './InvoiceReviewForm.vue'
import InvoiceBalancePay from './InvoiceBalancePay.vue'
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
const canReview = computed(() => ['pending_review', 'awaiting_confirmation', 'needs_revision'].includes(invoice.value.status))
const hasFooter = computed(() => view.value
  || (props.admin ? canReview.value || ['awaiting_issue', 'delivery_failed'].includes(invoice.value.status)
    : invoice.value.status === 'awaiting_confirmation' || (props.onlinePayment && invoice.value.status === 'awaiting_payment') || canResend.value))
const canResend = computed(() => invoice.value.status === 'completed' && invoice.value.sent_at && !invoice.value.resend_requested_at &&
  invoice.value.attachment_expires_at && Date.parse(invoice.value.attachment_expires_at) > Date.now())
const expired = computed(() => invoice.value.attachment_expires_at && Date.parse(invoice.value.attachment_expires_at) <= Date.now())
const money = computed(() => invoiceAmount(invoice.value.platform_pays ? '0.00' : invoice.value.fee, invoice.value.fee_currency))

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
        <span class="rounded-md bg-primary-500/10 px-2.5 py-1 text-sm font-semibold text-primary-700 dark:text-primary-300">{{ t('invoices.status.' + invoice.status) }}</span>
        <div class="ml-auto flex flex-wrap gap-2"><button v-if="admin" type="button" class="btn btn-secondary btn-sm" @click="copyToClipboard(invoiceClipboardText(invoice, t))">{{ t('invoices.copyInfo') }}</button>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !!view" @click="emit('refresh')">{{ t('invoices.refresh') }}</button></div>
      </div>
      <div class="invoice-detail-grid">
        <div class="min-w-0 space-y-3">
          <InvoiceReviewForm v-if="view === 'review' && template" :invoice="invoice" :template="template" :busy="busy"
            @submit="emit('review', $event)" @close="open(undefined)" />
          <InvoicePaper v-else-if="invoice.preview" :preview="invoice.preview" :version="invoice.version" />
          <dl v-else class="grid gap-4 rounded-xl border border-gray-200 p-4 dark:border-dark-600 sm:grid-cols-2">
            <div><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.name') }}</dt><dd class="break-words font-medium">{{ invoice.header.name }}</dd></div>
            <div v-if="invoice.header.tax_id"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.taxId') }}</dt><dd class="break-all font-mono">{{ invoice.header.tax_id }}</dd></div>
            <div><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.requestedAmount') }}</dt><dd class="mt-1 font-mono">{{ invoiceAmount(invoice.requested_amount, invoice.currency) }}</dd></div>
          </dl>
          <form v-if="view === 'comment' || view === 'reject'" class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600"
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
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="open(undefined)">{{ t('common.cancel') }}</button>
              <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">{{ t(view === 'comment' ? 'invoices.sendComment' : 'invoices.reject') }}</button>
            </div>
          </form>
          <p v-if="invoice.status === 'awaiting_issue'" class="rounded-lg bg-primary-500/10 px-3 py-2 text-sm">{{ t('invoices.issueHint') }}</p>
          <p v-if="invoice.status === 'awaiting_payment'" class="rounded-lg bg-amber-500/10 px-3 py-2 text-sm">{{ t('invoices.payWaiting') }}</p>
          <p v-if="invoice.status === 'awaiting_delivery'" class="rounded-lg bg-primary-500/10 px-3 py-2 text-sm">{{ t('invoices.sendingHint') }}</p>
          <p v-if="invoice.status === 'delivery_failed'" class="rounded-lg bg-amber-500/10 px-3 py-2 text-sm">{{ t('invoices.sendFailed') }}</p>
        </div>

        <aside class="min-w-0 space-y-4">
          <dl class="space-y-3 rounded-xl border border-gray-200 p-3 dark:border-dark-600">
            <div v-if="admin"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.applicant') }}</dt><dd class="break-words font-semibold">{{ invoice.applicant?.username || invoice.applicant?.email }} <small class="font-mono text-gray-500">#{{ invoice.user_id }}</small></dd><dd class="break-all text-xs text-gray-500">{{ invoice.applicant?.email }}</dd></div>
            <template v-if="admin && invoice.applicant"><div><dt class="text-xs text-gray-500">{{ t('invoices.userNote') }}</dt><dd class="break-words text-sm">{{ invoice.applicant.notes || '—' }}</dd></div><div><dt class="text-xs text-gray-500">{{ t('invoices.paidRecharges') }}</dt><dd v-if="!Object.keys(invoice.applicant.paid_recharges ?? {}).length" class="font-mono">0</dd><dd v-for="(value, code) in invoice.applicant.paid_recharges" :key="code" class="font-mono">{{ code }} {{ value }}</dd></div><div><dt class="text-xs text-gray-500">{{ t('invoices.recharged') }}</dt><dd class="font-mono">USD {{ invoice.applicant.total_recharged.toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }}</dd></div></template>
            <div v-if="invoice.source_order_ids?.length || invoice.source_order_id"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.sourceOrder') }}</dt><dd class="font-mono">{{ (invoice.source_order_ids?.length ? invoice.source_order_ids : [invoice.source_order_id]).map(id => '#' + id).join(', ') }}</dd></div>
            <div><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.email') }}</dt><dd class="break-all text-sm font-medium">{{ invoice.header.email }}</dd></div>
            <div v-if="invoice.preview" class="border-t border-gray-200 pt-3 dark:border-dark-600">
              <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.fee') }} · {{ t(invoice.platform_pays ? 'invoices.platform' : 'invoices.customer') }}</dt>
              <dd class="font-mono text-base font-semibold">{{ money }}</dd>
            </div>
            <div v-if="invoice.balance_paid_usd"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.balancePaid') }}</dt><dd class="font-mono">{{ invoiceAmount(invoice.balance_paid_usd, 'USD') }}</dd></div>
            <div v-if="invoice.payment_order_id"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.payOrder') }}</dt><dd class="font-mono">#{{ invoice.payment_order_id }}</dd></div>
            <div v-if="invoice.number"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.billNumber') }}</dt><dd class="break-all font-mono text-sm">{{ invoice.number }}</dd></div>
            <div v-if="invoice.sent_at"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.sentAt') }}</dt><dd class="text-sm">{{ date(invoice.sent_at) }}</dd></div>
            <div v-if="invoice.attachment_expires_at && !expired"><dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.attachmentUntil') }}</dt><dd class="text-sm">{{ date(invoice.attachment_expires_at) }}</dd></div>
          </dl>
          <p v-if="invoice.status === 'completed' && expired" class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.expired') }}</p>
          <p v-if="invoice.resend_requested_at" class="text-xs text-gray-500 dark:text-gray-400">{{ t(invoice.resent_at ? 'invoices.resent' : invoice.mail_failed ? 'invoices.resendFailed' : 'invoices.resendQueued') }}</p>
          <section>
            <h3 class="mb-2 text-sm font-semibold">{{ t('invoices.timeline') }}</h3>
            <ol class="divide-y divide-gray-100 border-t border-gray-100 dark:divide-dark-700 dark:border-dark-700">
              <li v-for="(event, index) in invoice.events" :key="index" class="py-2">
                <p class="text-sm">{{ t('invoices.events.' + event.kind) }}</p>
                <time :datetime="event.created_at" class="text-xs text-gray-500 dark:text-gray-400">{{ date(event.created_at) }}</time>
                <p v-if="event.note" class="mt-1 whitespace-pre-wrap break-words text-sm text-gray-600 dark:text-gray-300">{{ event.note }}</p>
              </li>
            </ol>
          </section>
        </aside>
      </div>
      <InvoiceBalancePay v-if="!admin && invoice.status === 'awaiting_payment' && invoice.balance_payment_usd"
        :usd="invoice.balance_payment_usd" :busy="busy" @pay="emit('payBalance', $event)" />
      <p v-if="!admin && invoice.status === 'awaiting_payment' && !invoice.balance_payment_usd && !onlinePayment" class="text-sm text-gray-500 dark:text-gray-400">
        {{ t('invoices.paymentUnavailable') }}
      </p>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    </div>
    <template #footer>
      <template v-if="view === 'confirm' || view === 'resend'">
        <p class="mr-auto self-center text-sm">{{ t(view === 'confirm' ? 'invoices.confirmBody' : 'invoices.resendHint') }}</p>
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="open(undefined)">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="busy" @click="view === 'confirm' ? emit('confirm') : emit('resend')">{{ t(view === 'confirm' ? 'invoices.confirmPreview' : 'invoices.resend') }}</button>
      </template>
      <template v-else-if="!view">
        <template v-if="admin">
          <button v-if="canReview" type="button" class="btn btn-secondary" :disabled="busy" @click="open('reject')">{{ t('invoices.reject') }}</button>
          <button v-if="canReview" type="button" class="btn btn-primary" :disabled="busy || !template" @click="open('review')">{{ t(invoice.preview ? 'invoices.revisePreview' : 'invoices.review') }}</button>
          <button v-if="invoice.status === 'awaiting_issue' || invoice.status === 'delivery_failed'" type="button" class="btn btn-primary" :disabled="busy" @click="emit('upload')">{{ t(invoice.status === 'delivery_failed' ? 'invoices.reupload' : 'invoices.upload') }}</button>
        </template>
        <template v-else>
          <template v-if="invoice.status === 'awaiting_confirmation'">
            <button type="button" class="btn btn-secondary" :disabled="busy" @click="open('comment')">{{ t('invoices.addComment') }}</button>
            <button type="button" class="btn btn-primary" :disabled="busy" @click="open('confirm')">{{ t('invoices.confirm') }}</button>
          </template>
          <button v-else-if="invoice.status === 'awaiting_payment' && onlinePayment" type="button" class="btn btn-primary" :disabled="busy" @click="emit('pay')">{{ t('invoices.pay') }}</button>
          <button v-else-if="canResend" type="button" class="btn btn-secondary" :disabled="busy" @click="open('resend')">{{ t('invoices.resend') }}</button>
        </template>
      </template>
    </template>
  </WorkspaceDialog>
</template>

<style scoped>
:global(.invoice-detail-dialog.workspace-dialog.workspace-dialog-drawer[open]) { width: min(69rem, 100%); }
:global(.invoice-has-footer .workspace-dialog-footer) { position: sticky; bottom: 0; z-index: 1; background: var(--ws-surface, Canvas); border-top: 1px solid var(--ws-line); padding-block: .75rem; }
.invoice-detail-grid { display: grid; gap: 1rem; }
@media (min-width: 960px) { .invoice-detail-grid { grid-template-columns: minmax(0, 1fr) clamp(13.5rem, 25%, 16rem); } }
</style>
