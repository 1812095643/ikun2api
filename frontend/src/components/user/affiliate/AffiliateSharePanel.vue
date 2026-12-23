<script setup lang="ts">
import { computed, shallowRef, useId } from 'vue'
import { CheckOutlined, CopyOutlined, GiftOutlined, LinkOutlined, QrcodeOutlined, WalletOutlined } from '@ant-design/icons-vue'
import { useTimeoutFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { Compact as AntSpaceCompact } from 'ant-design-vue/es/space'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import AffiliatePosterDrawer from './AffiliatePosterDrawer.vue'
import type { FirstRechargeOffer, RechargeRates } from '@/types/payment'
import { businessMoney } from '@/utils/business'

const props = defineProps<{ code: string; rebateRate: string; hasFrozenQuota: boolean; offer?: FirstRechargeOffer; rates?: RechargeRates }>()
const rewards = computed(() => props.rates ?? props.offer)
const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const fieldId = useId()
const posterOpen = shallowRef(false)
const copiedAction = shallowRef<'link' | 'code' | 'promo'>()
const { start: resetCopyFeedback } = useTimeoutFn(() => {
  copiedAction.value = undefined
}, 1500, { immediate: false })

const inviteLink = computed(() => {
  if (!props.code) return ''
  const path = `/register?aff=${encodeURIComponent(props.code)}`
  return typeof window === 'undefined' ? path : window.location.origin + path
})

const offerText = computed(() => props.offer ? t('affiliate.firstRecharge.headline', {
  rate: props.offer.pay_percent / 10, saving: 100 - props.offer.pay_percent,
}) + ' · ' + (props.offer.max_discount_usd > 0 ? t('affiliate.firstRecharge.cap', { amount: businessMoney(props.offer.max_discount_usd) }) : t('affiliate.firstRecharge.uncapped')) : '')

const promotionText = computed(() => {
  if (!inviteLink.value) return ''
  const template = appStore.cachedPublicSettings?.affiliate_promo_template
  if (template?.trim()) {
    const values = { site: appStore.siteName, link: inviteLink.value, code: props.code }
    return template.replace(/\{(site|link|code)\}/g, (_token, key: keyof typeof values) => values[key])
  }
  return [
    t('affiliate.promoIntro', { site: appStore.siteName }),
    ...(offerText.value ? [offerText.value] : []),
    inviteLink.value,
    t('affiliate.promoCode', { code: props.code }),
  ].join('\n')
})

async function copyShare(action: 'link' | 'code' | 'promo') {
  const entries = {
    link: { text: inviteLink.value, feedback: 'affiliate.linkCopied' },
    code: { text: props.code, feedback: 'affiliate.codeCopied' },
    promo: { text: promotionText.value, feedback: 'affiliate.promoCopied' },
  }
  const { text, feedback } = entries[action]
  if (text && await copyToClipboard(text, t(feedback))) {
    copiedAction.value = action
    resetCopyFeedback()
  }
}
</script>

<template>
  <section class="affiliate-surface affiliate-share" :aria-labelledby="fieldId + '-title'">
    <header class="affiliate-section-head">
      <h2 :id="fieldId + '-title'">{{ t('affiliate.shareTitle') }}</h2>
    </header>
    <div class="affiliate-share-grid">
      <div class="affiliate-copy-fields">
        <div class="affiliate-copy-field">
          <label :for="fieldId + '-link'">{{ t('affiliate.inviteLink') }}</label>
          <AntSpaceCompact block class="affiliate-link-group">
            <AntInput :id="fieldId + '-link'" :value="inviteLink" :title="inviteLink" readonly />
            <AntButton type="primary" class="affiliate-copy-button" :class="{ 'is-copied': copiedAction === 'link' }"
              :disabled="!inviteLink" data-test="affiliate-copy-link" @click="copyShare('link')">
              <template #icon><component :is="copiedAction === 'link' ? CheckOutlined : CopyOutlined" aria-hidden="true" /></template>
              {{ t('affiliate.copyLink') }}
            </AntButton>
          </AntSpaceCompact>
        </div>
        <div class="affiliate-copy-field">
          <span :id="fieldId + '-code-label'" class="affiliate-field-label">{{ t('affiliate.yourCode') }}</span>
          <div class="affiliate-code-actions" role="group" :aria-labelledby="fieldId + '-code-label'">
            <code class="affiliate-code font-mono">{{ code || '—' }}</code>
            <AntButton type="text" class="affiliate-copy-button" :class="{ 'is-copied': copiedAction === 'code' }"
              :disabled="!code" data-test="affiliate-copy-code" @click="copyShare('code')">
              <template #icon><component :is="copiedAction === 'code' ? CheckOutlined : CopyOutlined" aria-hidden="true" /></template>
              {{ t('affiliate.copyCode') }}
            </AntButton>
            <div class="affiliate-share-actions">
              <AntButton class="affiliate-copy-button" :disabled="!inviteLink" @click="posterOpen = true">
                <template #icon><QrcodeOutlined aria-hidden="true" /></template>{{ t('affiliate.poster.title') }}
              </AntButton>
              <AntButton class="affiliate-copy-button" :class="{ 'is-copied': copiedAction === 'promo' }"
                :disabled="!inviteLink" data-test="affiliate-copy-promo" @click="copyShare('promo')">
                <template #icon><component :is="copiedAction === 'promo' ? CheckOutlined : CopyOutlined" aria-hidden="true" /></template>
                {{ t('affiliate.copyPromo') }}
              </AntButton>
            </div>
          </div>
        </div>
      </div>
      <div class="affiliate-howto">
        <h3>{{ t('affiliate.tips.title') }}</h3>
        <ol role="list">
          <li><LinkOutlined aria-hidden="true" /><span>{{ t('affiliate.tips.line1') }}</span></li>
          <li v-if="rewards"><GiftOutlined aria-hidden="true" /><span>
            <template v-if="offer"><strong>{{ offerText }}</strong> · </template>
            {{ t('affiliate.firstRecharge.inviterReward', { rate: rewards.first_rebate_percent }) }}
          </span></li>
          <li v-if="rewards"><GiftOutlined aria-hidden="true" /><span>{{ rewards.repeat_rebate_percent > 0
            ? t('affiliate.firstRecharge.followup', { rate: rewards.repeat_rebate_percent })
            : t('affiliate.firstRecharge.noFollowup') }}</span></li>
          <li v-else>
            <GiftOutlined aria-hidden="true" />
            <i18n-t keypath="affiliate.tips.line2" tag="span" scope="global">
              <template #rate><strong>{{ rebateRate }}%</strong></template>
            </i18n-t>
          </li>
          <li><WalletOutlined aria-hidden="true" /><span>{{ t('affiliate.tips.line3') }}</span></li>
        </ol>
        <p v-if="hasFrozenQuota">{{ t('affiliate.tips.line4') }}</p>
      </div>
    </div>
    <AffiliatePosterDrawer v-if="posterOpen" :code="code" :url="inviteLink" :offer="offer" @close="posterOpen = false" />
  </section>
</template>

<style scoped>
.affiliate-share {
  container-type: inline-size;
}
.affiliate-share-actions { display: flex; flex-wrap: wrap; gap: 8px; }

.affiliate-share-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.65fr) minmax(0, 1fr);
  gap: 16px;
  padding: 0 var(--affiliate-panel-padding) var(--affiliate-panel-padding);
}

.affiliate-copy-fields, .affiliate-copy-field { display: grid; min-width: 0; }
.affiliate-copy-fields { align-content: space-between; gap: 12px; }
.affiliate-copy-field { gap: 6px; }
.affiliate-copy-field > label, .affiliate-field-label { color: var(--ikun-muted); font-size: 13px; }
.affiliate-code-actions {
  display: flex;
  min-width: 0;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.affiliate-link-group { width: 100%; min-width: 0; }
.affiliate-link-group :deep(.ant-input) { min-width: 0; text-overflow: ellipsis; }
.affiliate-code {
  max-width: 100%;
  padding: 5px 10px;
  border: 1px dashed var(--affiliate-guide-border);
  border-radius: 6px;
  background: var(--affiliate-guide-bg);
  color: var(--ikun-text);
  font-size: 13px;
  font-weight: 600;
  letter-spacing: .035em;
  line-height: 20px;
  overflow-wrap: anywhere;
  user-select: all;
}

.affiliate-copy-button.ant-btn { display: inline-flex; flex: none; align-items: center; justify-content: center; gap: 6px; }
.affiliate-copy-button :deep(.anticon) { display: inline-flex; align-items: center; }
.affiliate-copy-button :deep(.anticon + span) { margin-inline-start: 0; }
.affiliate-copy-button.is-copied :deep(.anticon) { color: var(--ikun-balance-text); }
.affiliate-copy-button.ant-btn-primary.is-copied {
  border-color: var(--ikun-balance-border);
  background: var(--ikun-balance-bg);
  color: var(--ikun-balance-text);
}

.affiliate-howto {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--affiliate-guide-border);
  border-radius: 6px;
  background: var(--affiliate-guide-bg);
  color: var(--ikun-muted);
  font-size: 13px;
  line-height: 1.55;
}
.affiliate-howto h3 { margin: 0 0 6px; color: var(--ikun-text); font-size: 13px; font-weight: 500; }
.affiliate-howto ol { display: grid; gap: 4px; margin: 0; padding: 0; list-style: none; }
.affiliate-howto li { display: flex; align-items: baseline; gap: 8px; }
.affiliate-howto :deep(.anticon) { flex: none; color: var(--ikun-accent); }
.affiliate-howto strong { color: var(--ikun-accent); font-weight: 650; }
.affiliate-howto li > span { min-width: 0; overflow-wrap: anywhere; }
.affiliate-howto p { margin: 8px 0 0; }

@container (width < 960px) {
  .affiliate-code-actions .affiliate-copy-button { padding-inline: 10px; }
}

@container (width < 800px) {
  .affiliate-share-grid { grid-template-columns: minmax(0, 1fr); gap: 14px; }
}

@container (width < 560px) {
  .affiliate-share-actions { width: 100%; }
  .affiliate-share-actions .affiliate-copy-button { flex: 1 0 auto; }
  .affiliate-copy-button.ant-btn { padding-inline: 8px; }
}
</style>
