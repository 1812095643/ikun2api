<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import AntCard from 'ant-design-vue/es/card'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AppLayout from '@/components/layout/AppLayout.vue'
import ArchivedSubscriptions from '@/components/admin/subscription/ArchivedSubscriptions.vue'
import UniversalSubscriptionsManager from '@/components/admin/subscription/UniversalSubscriptionsManager.vue'
import UniversalSubscriptionGrantDialog from '@/components/admin/subscription/UniversalSubscriptionGrantDialog.vue'
import AdminPaymentPlansView from './orders/AdminPaymentPlansView.vue'
import { adminPaymentAPI } from '@/api/admin/payment'
import { universalError, type UniversalSubscription, type UniversalSubscriptionFilters } from '@/api/universalSubscriptions'
import type { SubscriptionPlan } from '@/types/payment'

type Tab = 'users' | 'plans' | 'legacy'
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const statuses: UniversalSubscription['status'][] = ['active', 'scheduled', 'expired', 'suspended', 'revoked']
const tabs = computed(() => [
  { key: 'users', label: t('admin.subscriptions.workspace.users') },
  { key: 'plans', label: t('nav.paymentPlans') },
  { key: 'legacy', label: t('admin.subscriptions.workspace.archive') },
])
const tab = computed<Tab>(() => route.query.tab === 'plans' || route.query.tab === 'legacy' ? route.query.tab : 'users')
const grantContext = ref<{ userId?: number; planId?: number }>()
const plans = ref<SubscriptionPlan[]>([])
const plansLoading = ref(false)
const plansError = ref('')
const listRevision = ref(0)
let plansGeneration = 0

function readId(value: unknown) {
  if (typeof value !== 'string' || !/^\d+$/.test(value)) return undefined
  const id = Number(value)
  return Number.isSafeInteger(id) && id > 0 ? id : undefined
}

const filters = computed<UniversalSubscriptionFilters>(() => ({
  user_id: readId(route.query.user_id),
  plan_id: readId(route.query.plan_id),
  status: statuses.find(status => status === route.query.status),
}))

function chooseTab(key: string | number) {
  if (key !== 'users' && key !== 'plans' && key !== 'legacy') return
  void router.push({ query: { ...route.query, tab: key === 'users' ? undefined : key } })
}

function updateFilters(next: UniversalSubscriptionFilters) {
  void router.replace({ query: {
    ...route.query,
    user_id: next.user_id == null ? undefined : String(next.user_id),
    plan_id: next.plan_id == null ? undefined : String(next.plan_id),
    status: next.status,
  } })
}

function viewPlanSubscriptions(planId: number) {
  void router.push({ query: { ...route.query, tab: undefined, user_id: undefined, plan_id: String(planId), status: undefined } })
}

function openGrant(planId = filters.value.plan_id, userId = filters.value.user_id) {
  grantContext.value = { userId, planId }
}

async function afterGrant(result: UniversalSubscription) {
  grantContext.value = undefined
  const sameList = tab.value === 'users' && filters.value.user_id === result.user_id && !filters.value.plan_id && !filters.value.status
  const query: LocationQueryRaw = {
    ...route.query, tab: undefined, user_id: String(result.user_id), plan_id: undefined, status: undefined,
  }
  await router.push({ query })
  if (sameList) listRevision.value++
}

async function loadPlans() {
  const generation = ++plansGeneration
  plansLoading.value = true
  plansError.value = ''
  try {
    const { data } = await adminPaymentAPI.getPlans()
    if (generation !== plansGeneration) return
    plans.value = (data ?? []).map(plan => ({
      ...plan,
      features: Array.isArray(plan.features) ? plan.features : String(plan.features ?? '').split('\n').map(value => value.trim()).filter(Boolean),
    }))
  } catch (err) {
    if (generation === plansGeneration) plansError.value = universalError(err, t('admin.subscriptions.workspace.plansUnavailable'))
  } finally {
    if (generation === plansGeneration) plansLoading.value = false
  }
}

onMounted(loadPlans)
</script>

<template>
  <AppLayout>
    <AntCard class="subscription-workspace" :body-style="{ padding: 0 }">
      <AntTabs :active-key="tab" destroy-inactive-tab-pane @change="chooseTab">
        <AntTabPane v-for="item in tabs" :key="item.key" :tab="item.label">
          <UniversalSubscriptionsManager
            v-if="item.key === 'users'"
            :filters="filters" :plans="plans" :plans-loading="plansLoading" :revision="listRevision"
            @filters="updateFilters" @grant="openGrant()"
          />
          <AdminPaymentPlansView
            v-else-if="item.key === 'plans'"
            :plans="plans" :loading="plansLoading" :error="plansError"
            @refresh="loadPlans" @grant="openGrant($event)" @subscriptions="viewPlanSubscriptions"
          />
          <ArchivedSubscriptions
            v-else :user-id="filters.user_id"
            @user="updateFilters({ ...filters, user_id: $event })"
          />
        </AntTabPane>
      </AntTabs>
    </AntCard>
    <UniversalSubscriptionGrantDialog
      v-if="grantContext"
      :initial-user-id="grantContext.userId" :initial-plan-id="grantContext.planId"
      :plans="plans" :plans-loading="plansLoading" :plans-error="plansError"
      @close="grantContext = undefined" @saved="afterGrant" @retry-plans="loadPlans"
    />
  </AppLayout>
</template>

<style src="./admin-subscriptions.css"></style>
