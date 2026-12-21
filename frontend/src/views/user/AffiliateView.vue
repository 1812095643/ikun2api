<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntSpin from 'ant-design-vue/es/spin'
import AppLayout from '@/components/layout/AppLayout.vue'
import AffiliateInvitees from '@/components/user/affiliate/AffiliateInvitees.vue'
import AffiliateOverview from '@/components/user/affiliate/AffiliateOverview.vue'
import AffiliateSharePanel from '@/components/user/affiliate/AffiliateSharePanel.vue'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const loading = shallowRef(true)
const transferring = shallowRef(false)
const detail = shallowRef<UserAffiliateDetail | null>(null)

const rebateRate = computed(() => new Intl.NumberFormat(locale.value, {
  maximumFractionDigits: 2,
}).format(detail.value?.recharge_rates?.first_rebate_percent ?? detail.value?.first_recharge_offer?.first_rebate_percent ?? detail.value?.effective_rebate_rate_percent ?? 0))

async function loadAffiliateDetail(): Promise<void> {
  loading.value = true
  try {
    detail.value = await userAPI.getAffiliateDetail()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function transferQuota(): Promise<void> {
  const currentDetail = detail.value
  if (!currentDetail || currentDetail.aff_quota <= 0 || transferring.value || loading.value) return

  transferring.value = true
  try {
    const response = await userAPI.transferAffiliateQuota()
    // 转入成功后先清除已转额度，避免刷新失败时继续显示旧金额。
    detail.value = { ...currentDetail, aff_quota: 0 }
    appStore.showSuccess(t('affiliate.transfer.success', { amount: formatCurrency(response.transferred_quota) }))
    await Promise.all([
      loadAffiliateDetail(),
      authStore.refreshUser().catch(() => undefined),
    ])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    transferring.value = false
  }
}

function refreshAffiliate(): void {
  if (loading.value || transferring.value) return
  void loadAffiliateDetail()
}

onMounted(loadAffiliateDetail)
</script>

<template>
  <AppLayout>
    <div class="affiliate-page" :aria-busy="loading">
      <template v-if="detail">
        <AffiliateOverview :detail="detail" :rebate-rate="rebateRate" :transferring="transferring"
          :refreshing="loading" @transfer="transferQuota" />
        <AffiliateSharePanel :code="detail.aff_code" :rebate-rate="rebateRate" :has-frozen-quota="detail.aff_frozen_quota > 0"
          :offer="detail.first_recharge_offer" :rates="detail.recharge_rates" />
        <AffiliateInvitees :invitees="detail.invitees" :refreshing="loading" :transferring="transferring"
          @refresh="refreshAffiliate" />
      </template>

      <div v-else-if="loading" class="affiliate-state" role="status" :aria-label="t('common.loading')">
        <AntSpin />
      </div>
      <AntEmpty v-else class="affiliate-state" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('affiliate.loadFailed')">
        <AntButton @click="loadAffiliateDetail">
          <template #icon><ReloadOutlined aria-hidden="true" /></template>
          {{ t('common.refresh') }}
        </AntButton>
      </AntEmpty>
    </div>
  </AppLayout>
</template>

<style scoped>
.affiliate-page {
  --affiliate-panel-padding: clamp(14px, 2vw, 20px);
  --affiliate-guide-bg: color-mix(in srgb, var(--ikun-accent) 3%, var(--ikun-panel));
  --affiliate-guide-border: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-line));
  display: grid;
  width: 100%;
  min-width: 0;
  max-width: 1160px;
  gap: 16px;
  margin-inline: auto;
  color: var(--ikun-text);
  font-family: var(--ikun-font-ui);
}

:global(html.dark .affiliate-page) {
  --affiliate-guide-bg: color-mix(in srgb, var(--ikun-accent) 5%, var(--ikun-panel));
  --affiliate-guide-border: color-mix(in srgb, var(--ikun-accent) 13%, var(--ikun-line));
}

.affiliate-page :deep(.affiliate-surface) {
  min-width: 0;
  border: 1px solid var(--ikun-card-border);
  border-radius: var(--ikun-radius);
  background: var(--ikun-panel);
  box-shadow: var(--ikun-card-shadow);
}

.affiliate-page :deep(.affiliate-section-head) {
  display: flex;
  min-height: 48px;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px var(--affiliate-panel-padding);
}

.affiliate-page :deep(.affiliate-section-head h2) {
  margin: 0;
  font-size: 16px;
  font-weight: 500;
  line-height: 1.4;
}

.affiliate-state {
  display: grid;
  min-height: 160px;
  place-content: center;
  justify-items: center;
  margin: 0;
}
</style>
