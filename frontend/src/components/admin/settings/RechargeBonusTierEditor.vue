<template>
  <SettingsSectionCard data-testid="recharge-bonus-tier-editor" :title="t('admin.settings.payment.rechargeBonus.label')"
    :description="t('admin.settings.payment.rechargeBonus.hint')">
    <template #actions>
        <AntButton
          type="primary"
          size="small"
          class="shrink-0 settings-icon-button"
          :disabled="tiers.length >= MAX_RECHARGE_BONUS_TIERS"
          data-testid="recharge-bonus-tier-add"
          @click="addTier"
        >
          <template #icon><Icon name="plus" size="sm" /></template>
          {{ t('admin.settings.payment.rechargeBonus.addTier') }}
        </AntButton>
      </template>
    <div class="space-y-4">
      <!-- 模式：整条阶梯共用 -->
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.settings.payment.rechargeBonus.modeLabel') }}
        </span>
        <div
          class="settings-control-row"
          role="group"
        >
          <AntButton
            v-for="option in modeOptions"
            :key="option.value"
            size="small" :type="currentMode === option.value ? 'primary' : 'default'"
            :aria-pressed="currentMode === option.value"
            :data-testid="`recharge-bonus-mode-${option.value}`"
            @click="setMode(option.value)"
          >
            {{ option.label }}
          </AntButton>
        </div>
        <span class="text-xs text-gray-400 dark:text-gray-500">
          {{ currentMode === 'discount'
            ? t('admin.settings.payment.rechargeBonus.modeDiscountHint')
            : t('admin.settings.payment.rechargeBonus.modeBonusHint') }}
        </span>
      </div>

      <!-- 档位列表：紧凑表格 -->
      <AntEmpty v-if="tiers.length === 0" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.settings.payment.rechargeBonus.empty')" />
      <div v-else class="settings-tier-list">
        <div
          class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_2rem] items-center gap-3 px-3 py-2 text-xs font-medium settings-tier-labels"
        >
          <span>{{ t('admin.settings.payment.rechargeBonus.minAmountLabel') }}</span>
          <span>
            {{ currentMode === 'discount'
              ? t('admin.settings.payment.rechargeBonus.percentLabelDiscount')
              : t('admin.settings.payment.rechargeBonus.percentLabel') }}
          </span>
          <span></span>
        </div>
        <div class="divide-y divide-gray-100 dark:divide-dark-700">
          <div
            v-for="(tier, index) in tiers"
            :key="index"
            class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_2rem] items-center gap-3 px-3 py-2"
            data-testid="recharge-bonus-tier-row"
          >
            <AntInput
              :value="tier.min_amount ?? ''"
              type="number"
              step="0.01"
              min="0"
              placeholder="100"
              data-testid="recharge-bonus-tier-min-input"
              @input="onMinAmountInput(index, $event)"
            />
            <div class="relative">
              <AntInput
                :value="tier.bonus_percent ?? ''"
                type="number"
                step="0.01"
                min="0"
                :max="currentMode === 'discount' ? 99.99 : MAX_RECHARGE_BONUS_PERCENT"
                class="settings-tier-percent"
                placeholder="20"
                data-testid="recharge-bonus-tier-percent-input"
                @input="onPercentInput(index, $event)"
              />
              <span class="settings-muted settings-tier-unit">{{ currentMode === 'discount' ? '% OFF' : '%' }}</span>
            </div>
            <AntButton
              type="text"
              size="small"
              danger
              class="settings-icon-button"
              :title="t('admin.settings.payment.rechargeBonus.removeTier')"
              data-testid="recharge-bonus-tier-remove"
              @click="removeTier(index)"
            >
              <template #icon><Icon name="x" size="sm" /></template>
            </AntButton>
            <p
              v-if="rowError(index)"
              class="col-span-3 -mt-1 text-xs text-red-600 dark:text-red-400"
              data-testid="recharge-bonus-tier-error"
            >
              {{ t(`admin.settings.payment.rechargeBonus.${rowError(index)}`) }}
            </p>
            <p
              v-else-if="rowIncomplete(index)"
              class="col-span-3 -mt-1 text-xs text-gray-400 dark:text-gray-500"
              data-testid="recharge-bonus-tier-incomplete"
            >
              {{ t('admin.settings.payment.rechargeBonus.incompleteRow') }}
            </p>
          </div>
        </div>
      </div>

      <!-- 区间预览：单行内联 -->
      <p
        v-if="intervals.length > 0"
        class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-gray-400"
        data-testid="recharge-bonus-tier-preview"
      >
        <span class="font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.settings.payment.rechargeBonus.previewTitle') }}
        </span>
        <AntTag v-for="(interval, index) in intervals" :key="index">{{ intervalLabel(interval) }}</AntTag>
      </p>

      <!-- 活动文案 -->
      <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
        <label class="input-label">
          {{ t('admin.settings.payment.rechargeBonus.noticeLabel') }}
        </label>
        <AntTextarea
          :value="notice ?? ''"
          :rows="3"
          :placeholder="t('admin.settings.payment.rechargeBonus.noticePlaceholder')"
          data-testid="recharge-bonus-notice-input"
          @input="emit('update:notice', ($event.target as HTMLTextAreaElement).value)"
        ></AntTextarea>
        <p class="mt-1 text-xs text-gray-400">
          {{ t('admin.settings.payment.rechargeBonus.noticeHint') }}
        </p>
      </div>
    </div>
  </SettingsSectionCard>
</template>

<script setup lang="ts">
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTag from 'ant-design-vue/es/tag'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntTextarea from 'ant-design-vue/es/input/TextArea'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import Icon from '@/components/icons/Icon.vue'
import {
  MAX_RECHARGE_BONUS_PERCENT,
  MAX_RECHARGE_BONUS_TIERS,
  describeRechargeBonusIntervals,
  formatRechargeBonusNumber,
  getRechargeBonusTierDraftError,
  normalizeRechargeBonusMode,
  sanitizeRechargeBonusTiersForSubmit,
  type RechargeBonusInterval,
  type RechargeBonusMode,
  type RechargeBonusTierDraft,
} from '@/utils/rechargeBonus'

const { t } = useI18n()

const props = defineProps<{
  modelValue?: RechargeBonusTierDraft[] | null
  mode?: RechargeBonusMode | string | null
  notice?: string | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: RechargeBonusTierDraft[]): void
  (e: 'update:mode', value: RechargeBonusMode): void
  (e: 'update:notice', value: string): void
}>()

const tiers = computed(() => props.modelValue ?? [])
const currentMode = computed<RechargeBonusMode>(() => normalizeRechargeBonusMode(props.mode))

const modeOptions = computed<{ value: RechargeBonusMode; label: string }[]>(() => [
  { value: 'bonus', label: t('admin.settings.payment.rechargeBonus.modeBonus') },
  { value: 'discount', label: t('admin.settings.payment.rechargeBonus.modeDiscount') },
])

const intervals = computed(() => describeRechargeBonusIntervals(sanitizeRechargeBonusTiersForSubmit(tiers.value)))

function setMode(mode: RechargeBonusMode) {
  if (mode === currentMode.value) return
  emit('update:mode', mode)
}

function cloneTiers(): RechargeBonusTierDraft[] {
  return tiers.value.map((tier) => ({ min_amount: tier.min_amount, bonus_percent: tier.bonus_percent }))
}

function addTier() {
  if (tiers.value.length >= MAX_RECHARGE_BONUS_TIERS) return
  emit('update:modelValue', [...cloneTiers(), { min_amount: null, bonus_percent: null }])
}

function removeTier(index: number) {
  const next = cloneTiers()
  next.splice(index, 1)
  emit('update:modelValue', next)
}

function parseNumberInput(event: Event): number | null {
  const raw = (event.target as HTMLInputElement).value
  if (raw === '') return null
  const parsed = Number(raw)
  return Number.isFinite(parsed) ? parsed : null
}

function onMinAmountInput(index: number, event: Event) {
  const next = cloneTiers()
  next[index]!.min_amount = parseNumberInput(event)
  emit('update:modelValue', next)
}

function onPercentInput(index: number, event: Event) {
  const next = cloneTiers()
  next[index]!.bonus_percent = parseNumberInput(event)
  emit('update:modelValue', next)
}

function rowError(index: number) {
  return getRechargeBonusTierDraftError(tiers.value, index, currentMode.value)
}

function rowIncomplete(index: number): boolean {
  const tier = tiers.value[index]
  return !!tier && (tier.min_amount === null || tier.bonus_percent === null)
}

function intervalLabel(interval: RechargeBonusInterval): string {
  const from = formatRechargeBonusNumber(interval.from)
  const percent = formatRechargeBonusNumber(interval.percent)
  const discount = currentMode.value === 'discount'
  if (interval.to === null) {
    if (interval.percent <= 0) return t('admin.settings.payment.rechargeBonus.previewOpenNone', { from })
    return discount
      ? t('admin.settings.payment.rechargeBonus.previewOpenDiscount', { from, percent })
      : t('admin.settings.payment.rechargeBonus.previewOpen', { from, percent })
  }
  const to = formatRechargeBonusNumber(interval.to)
  if (interval.percent <= 0) return t('admin.settings.payment.rechargeBonus.previewRangeNone', { from, to })
  return discount
    ? t('admin.settings.payment.rechargeBonus.previewRangeDiscount', { from, to, percent })
    : t('admin.settings.payment.rechargeBonus.previewRange', { from, to, percent })
}
</script>
