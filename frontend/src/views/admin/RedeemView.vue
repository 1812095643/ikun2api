<script setup lang="ts">
import { computed } from 'vue'
import AntCard from 'ant-design-vue/es/card'
import AntTabs from 'ant-design-vue/es/tabs'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import PromoCodesTab from '@/components/admin/codes/PromoCodesTab.vue'
import RedeemCodesTab from '@/components/admin/codes/RedeemCodesTab.vue'
import AppLayout from '@/components/layout/AppLayout.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const activeTab = computed(() => route.query.tab === 'promo' ? 'promo' : 'redeem')

function chooseTab(tab: string | number) {
  if (tab !== 'redeem' && tab !== 'promo') return
  void router.replace({ query: { ...route.query, tab: tab === 'promo' ? 'promo' : undefined }, hash: route.hash })
}
</script>

<template>
  <AppLayout>
    <AntCard class="admin-code-page" :body-style="{ padding: 0 }">
      <AntTabs class="code-tabs" :active-key="activeTab" :animated="false" @change="chooseTab">
        <AntTabs.TabPane key="redeem" :tab="t('nav.redeemCodes')"><RedeemCodesTab /></AntTabs.TabPane>
        <AntTabs.TabPane key="promo" :tab="t('nav.promoCodes')"><PromoCodesTab /></AntTabs.TabPane>
      </AntTabs>
    </AntCard>
  </AppLayout>
</template>

<style src="@/styles/admin-codes.css"></style>
