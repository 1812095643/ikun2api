<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import antZh from 'ant-design-vue/es/locale/zh_CN'
import antEn from 'ant-design-vue/es/locale/en_US'
import AntSegmented from 'ant-design-vue/es/segmented'
import AppLayout from '@/components/layout/AppLayout.vue'
import BillingOrdersPanel from '@/components/invoices/BillingOrdersPanel.vue'
import InvoiceWorkspace from '@/components/invoices/InvoiceWorkspace.vue'

type BillingTab = 'orders' | 'invoices' | 'headers'
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const tab = computed<BillingTab>(() => {
  if (route.query.tab === 'headers') return 'headers'
  if (route.query.tab === 'invoices' || route.query.request || route.query.fee_order) return 'invoices'
  return 'orders'
})
const visited = shallowRef(new Set<BillingTab>([tab.value]))
const tabs = computed(() => [
  { value: 'orders', label: t('nav.myOrders') },
  { value: 'invoices', label: t('invoices.title') },
  { value: 'headers', label: t('invoices.titles') },
])

watch(tab, value => { visited.value = new Set([...visited.value, value]) })

function switchTab(value: string | number) {
  if (value === tab.value || !tabs.value.some(item => item.value === value)) return
  void router.replace({ query: { tab: value === 'orders' ? undefined : String(value) } })
}

function openInvoice(id: number) {
  void router.replace({ query: { tab: 'invoices', request: String(id) } })
}
</script>

<template>
  <AppLayout>
    <div class="ikun-billing-history">
      <AntConfigProvider :locale="locale.startsWith('zh') ? antZh : antEn" :auto-insert-space-in-button="false">
        <BillingOrdersPanel v-if="visited.has('orders')" v-show="tab === 'orders'" :active="tab === 'orders'" @invoice="openInvoice">
          <template #navigation>
            <AntSegmented class="ikun-page-switcher" :value="tab" :options="tabs" :aria-label="t('nav.billingManagement')" @change="switchTab" />
          </template>
        </BillingOrdersPanel>
        <InvoiceWorkspace v-if="visited.has('invoices') || visited.has('headers')" v-show="tab !== 'orders'" :active="tab !== 'orders'"
          :section="tab === 'headers' ? 'headers' : 'requests'">
          <template #navigation>
            <AntSegmented class="ikun-page-switcher" :value="tab" :options="tabs" :aria-label="t('nav.billingManagement')" @change="switchTab" />
          </template>
        </InvoiceWorkspace>
      </AntConfigProvider>
    </div>
  </AppLayout>
</template>

<style scoped>
.ikun-billing-history { width: 100%; min-width: 0; max-width: 1440px; margin-inline: auto; container-type: inline-size; color: var(--ikun-text); font-family: var(--ikun-font-ui); }
</style>
