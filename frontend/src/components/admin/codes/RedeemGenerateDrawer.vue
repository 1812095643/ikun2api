<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { CopyOutlined, DownloadOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntRadio from 'ant-design-vue/es/radio'
import AntSelect from 'ant-design-vue/es/select'
import { saveAs } from 'file-saver'
import { useI18n } from 'vue-i18n'
import { redeemAPI } from '@/api/admin/redeem'
import { adminPaymentAPI } from '@/api/admin/payment'
import { universalSubscriptionsAPI } from '@/api/universalSubscriptions'
import { useClipboard } from '@/composables/useClipboard'
import type { RedeemCode, RedeemCodeType } from '@/types'
import type { SubscriptionPlan } from '@/types/payment'
import { formatCurrency } from '@/utils/format'
import CodeDrawer from './CodeDrawer.vue'
import { errorMessage } from './codePresentation'

defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; closed: []; generated: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const type = ref<RedeemCodeType>('balance')
const balance = ref<number | null>(10)
const concurrency = ref<number | null>(1)
const count = ref<number | null>(1)
const gift = ref(false)
const expiry = ref<number | 'custom'>(0)
const customDays = ref<number | null>(7)
const planId = ref<number>()
const plans = shallowRef<SubscriptionPlan[]>()
const loadingPlans = ref(false)
const plansFailed = ref(false)
const busy = ref(false)
const problem = ref('')
const generated = shallowRef<RedeemCode[]>()
const codesText = computed(() => generated.value?.map(code => code.code).join('\n') ?? '')
const typeOptions = ['balance', 'concurrency', 'subscription', 'invitation'] as const
const expiryOptions = [0, 1, 3, 7, 'custom'] as const
const planOptions = computed(() => plans.value?.map(plan => ({
  value: plan.id,
  label: `${plan.name} · ${formatCurrency(plan.total_credit_usd)} · ${plan.validity_days} ${t('admin.redeem.days')}`,
})) ?? [])

async function loadPlans() {
  if (loadingPlans.value) return
  loadingPlans.value = true
  plansFailed.value = false
  try {
    const { data } = await adminPaymentAPI.getPlans()
    plans.value = data.filter(plan => plan.plan_type === 'universal_credit')
  } catch {
    plansFailed.value = true
  } finally {
    loadingPlans.value = false
  }
}

watch(type, value => {
  problem.value = ''
  if (value === 'subscription' && !plans.value) void loadPlans()
})
watch([balance, concurrency, count, expiry, customDays, planId], () => { problem.value = '' })

async function generate() {
  if (busy.value) return
  const days = expiry.value === 'custom' ? customDays.value : expiry.value
  const amount = type.value === 'balance' ? balance.value : type.value === 'concurrency' ? concurrency.value : 0
  if (count.value == null || !Number.isInteger(count.value) || count.value < 1 || count.value > 100) {
    problem.value = t('admin.codes.countRange')
    return
  }
  if (days == null || !Number.isInteger(days) || days < (expiry.value === 'custom' ? 1 : 0) || days > 3650) {
    problem.value = t('admin.redeem.expiryDaysRequired')
    return
  }
  if (type.value === 'subscription' && !planId.value) {
    problem.value = t('admin.codes.choosePlan')
    return
  }
  if (amount == null || !Number.isFinite(amount) || (type.value === 'balance' && amount < 0.01) ||
    (type.value === 'concurrency' && (!Number.isInteger(amount) || amount < 1))) {
    problem.value = t(type.value === 'balance' ? 'admin.codes.positiveAmount' : 'admin.codes.positiveConcurrency')
    return
  }

  busy.value = true
  problem.value = ''
  try {
    generated.value = type.value === 'subscription' && planId.value
      ? await universalSubscriptionsAPI.generateCodes(planId.value, count.value, days)
      : await redeemAPI.generate(count.value, type.value, amount, undefined, undefined, days || undefined, type.value === 'balance' && gift.value)
    emit('generated')
  } catch (error) {
    problem.value = errorMessage(error, t('admin.redeem.failedToGenerate'))
  } finally {
    busy.value = false
  }
}

function download() {
  saveAs(new Blob([codesText.value], { type: 'text/plain;charset=utf-8' }), `redeem-codes-${new Date().toISOString().slice(0, 10)}.txt`)
}
</script>

<template>
  <CodeDrawer :open="open" :title="t(generated ? 'admin.redeem.generatedSuccessfully' : 'admin.redeem.generateCodes')"
    :busy="busy" :dismissible="Boolean(generated)" @close="emit('close')" @closed="emit('closed')">
    <div v-if="generated" class="code-panel-flow">
      <AntAlert type="success" show-icon :message="t('admin.redeem.codesCreated', { count: generated.length })" />
      <AntInput.TextArea class="code-result-text" :value="codesText" readonly :auto-size="{ minRows: 2, maxRows: 10 }"
        :aria-label="t('admin.redeem.columns.code')" />
    </div>
    <AntForm v-else id="redeem-generate-form" class="code-form" layout="vertical" :disabled="busy" @submit="generate">
      <AntForm.Item :label="t('admin.redeem.codeType')">
        <AntRadio.Group v-model:value="type" class="code-options" button-style="solid" :aria-label="t('admin.redeem.codeType')">
          <AntRadio.Button v-for="kind in typeOptions" :key="kind" :value="kind">{{ t('admin.redeem.types.' + kind) }}</AntRadio.Button>
        </AntRadio.Group>
      </AntForm.Item>
      <div class="code-form-grid" :class="{ 'code-form-grid--single': type === 'invitation' || type === 'subscription' }">
        <AntForm.Item v-if="type === 'balance'" :label="t('admin.redeem.amount')" html-for="redeem-balance" required>
          <AntInputNumber id="redeem-balance" :value="balance ?? undefined" :min="0.01" :step="0.01"
            @update:value="balance = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
        <AntForm.Item v-else-if="type === 'concurrency'" :label="t('admin.redeem.form.concurrencyHint')" html-for="redeem-concurrency" required>
          <AntInputNumber id="redeem-concurrency" :value="concurrency ?? undefined" :min="1" :precision="0"
            @update:value="concurrency = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
        <AntForm.Item v-if="type === 'subscription'" class="code-form-wide" :label="t('admin.codes.universalPlan')" html-for="redeem-plan" required>
          <AntSelect id="redeem-plan" v-model:value="planId" :options="planOptions" :loading="loadingPlans" show-search
            option-filter-prop="label" :placeholder="t('admin.codes.choosePlan')" />
          <template #extra>
            <AntButton v-if="plansFailed" type="link" size="small" class="code-inline-link" @click="loadPlans">
              {{ t('admin.codes.loadPlansRetry') }}
            </AntButton>
            <span v-else-if="plans && !plans.length">{{ t('admin.codes.noUniversalPlans') }}</span>
            <span v-else>{{ t('admin.codes.universalPlanHint') }}</span>
          </template>
        </AntForm.Item>
        <div v-if="type === 'invitation'" class="code-form-wide code-field-hint">{{ t('admin.redeem.invitationHint') }}</div>
        <AntForm.Item :label="t('admin.redeem.count')" html-for="redeem-count" required>
          <AntInputNumber id="redeem-count" :value="count ?? undefined" :min="1" :max="100" :precision="0"
            @update:value="count = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
      </div>
      <AntForm.Item v-if="type === 'balance'" class="code-gift-field">
        <AntCheckbox v-model:checked="gift">{{ t('admin.codes.giftCode') }}</AntCheckbox>
        <template #extra>{{ t('admin.codes.giftHint') }}</template>
      </AntForm.Item>
      <AntForm.Item :label="t('admin.redeem.codeExpiry')">
        <AntRadio.Group v-model:value="expiry" class="code-options" button-style="solid" :aria-label="t('admin.redeem.codeExpiry')">
          <AntRadio.Button v-for="option in expiryOptions" :key="option" :value="option">
            {{ option === 'custom' ? t('admin.redeem.customExpiry') : option ? t('admin.redeem.expiryPresetDays', { days: option }) : t('admin.redeem.neverExpires') }}
          </AntRadio.Button>
        </AntRadio.Group>
        <AntInputNumber v-if="expiry === 'custom'" :value="customDays ?? undefined" class="code-expiry-days" :min="1" :max="3650"
          :precision="0" :placeholder="t('admin.redeem.customExpiryDays')" :aria-label="t('admin.redeem.customExpiryDays')"
          @update:value="customDays = typeof $event === 'number' ? $event : null" />
      </AntForm.Item>
      <AntAlert v-if="problem" type="warning" show-icon :message="problem" />
    </AntForm>
    <template #footer>
      <template v-if="generated">
        <AntButton @click="download"><template #icon><DownloadOutlined aria-hidden="true" /></template>{{ t('admin.redeem.download') }}</AntButton>
        <AntButton type="primary" @click="copyToClipboard(codesText)">
          <template #icon><CopyOutlined aria-hidden="true" /></template>{{ t('admin.redeem.copyAll') }}
        </AntButton>
      </template>
      <template v-else>
        <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="redeem-generate-form" :loading="busy">
          <template #icon><PlusOutlined aria-hidden="true" /></template>{{ t('admin.redeem.generate') }}
        </AntButton>
      </template>
    </template>
  </CodeDrawer>
</template>
