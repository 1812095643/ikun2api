<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { GiftOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import { Textarea as TextArea } from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import SubscriptionUserSelect from './SubscriptionUserSelect.vue'
import { useAppStore } from '@/stores/app'
import { newBusinessOperationKey } from '@/utils/business'
import { universalSubscriptionsAPI, universalError, subscriptionMoney, type UniversalSubscription } from '@/api/universalSubscriptions'
import type { SubscriptionPlan } from '@/types/payment'

const props = defineProps<{ initialUserId?: number; initialPlanId?: number; plans: SubscriptionPlan[]; plansLoading?: boolean; plansError?: string }>()
const emit = defineEmits<{ close: []; saved: [subscription: UniversalSubscription]; retryPlans: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const userId = shallowRef(props.initialUserId)
const planId = shallowRef(props.initialPlanId)
const notes = shallowRef('')
const error = shallowRef('')
const busy = shallowRef(false)
const operationId = newBusinessOperationKey()
const selectedPlan = computed(() => props.plans.find(plan => plan.id === planId.value))
const options = computed(() => props.plans.map(plan => ({
  value: plan.id,
  label: plan.name + (plan.for_sale ? '' : ' · ' + tr('unlisted')),
})))

watch(() => props.plans, plans => {
  if (!plans.length) return
  if (!plans.some(plan => plan.id === planId.value)) planId.value = plans.length === 1 ? plans[0].id : undefined
}, { immediate: true })

async function save() {
  if (!userId.value || !selectedPlan.value || busy.value || props.plansLoading || props.plansError) return
  busy.value = true
  error.value = ''
  try {
    const result = await universalSubscriptionsAPI.grant({ user_id: userId.value, plan_id: selectedPlan.value.id, operation_id: operationId, notes: notes.value.trim() })
    app.showSuccess(t('admin.subscriptions.workspace.granted', { name: result.name }))
    emit('saved', result)
  } catch (err) {
    error.value = universalError(err, tr('tryAgain'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BusinessDrawer open :title="tr('grant')" :busy="busy" :width="500" @close="emit('close')">
    <form id="universal-grant" class="subscription-form" @submit.prevent="save">
      <label class="subscription-field" for="grant-user">
        <span>{{ t('admin.subscriptions.columns.user') }}</span>
        <SubscriptionUserSelect v-model:value="userId" input-id="grant-user" :disabled="busy" />
      </label>
      <label class="subscription-field" for="grant-plan">
        <span>{{ tr('plan') }}</span>
        <AntSelect id="grant-plan" v-model:value="planId" :options="options" :placeholder="tr('selectPlan')" :loading="plansLoading"
          :disabled="busy || !!plansError" show-search option-filter-prop="label" />
      </label>
      <AntAlert v-if="plansError" type="error" :message="plansError" show-icon>
        <template #action><AntButton size="small" :loading="plansLoading" @click="emit('retryPlans')">{{ t('common.refresh') }}</AntButton></template>
      </AntAlert>
      <AntAlert v-else-if="!plansLoading && !plans.length" type="warning" :message="tr('grantNeedsPlan')" show-icon />
      <div v-if="selectedPlan" class="subscription-inline subscription-meta">
        <span>{{ t('admin.subscriptions.workspace.days', { count: selectedPlan.validity_days }) }}</span>
        <span>·</span><span>{{ tr('totalCredit') }} {{ subscriptionMoney(selectedPlan.total_credit_usd) }} USD</span>
      </div>
      <label class="subscription-field" for="grant-notes">
        <span>{{ tr('grantNotes') }}</span>
        <TextArea id="grant-notes" v-model:value="notes" :rows="2" :maxlength="4000" :disabled="busy" />
      </label>
      <AntAlert type="info" show-icon :message="tr('grantHint')" />
      <AntAlert v-if="error" type="error" show-icon :message="error" />
    </form>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="universal-grant" :loading="busy"
        :disabled="!userId || !selectedPlan || plansLoading || !!plansError">
        <template #icon><GiftOutlined /></template>{{ tr('confirmGrant') }}
      </AntButton>
    </template>
  </BusinessDrawer>
</template>
