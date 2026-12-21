<template>
  <div class="settings-subpanel space-y-3" :class="{ 'settings-provider-disabled': !enabled }"
    :title="!enabled ? t('admin.settings.payment.typeDisabled') + ' — ' + t('admin.settings.payment.enableTypesFirst') : undefined">
    <div class="settings-card-heading">
      <div class="settings-control-row">
        <Icon name="server" size="sm" aria-hidden="true" />
        <span class="font-medium">{{ provider.name }}</span>
        <AntTag class="m-0">{{ keyLabel }}</AntTag>
        <span v-if="modeLabel" class="settings-muted text-xs">{{ modeLabel }}</span>
      </div>
      <div class="settings-card-actions">
        <AntButton type="text" size="small" :disabled="!enabled" @click="emit('edit')">
          <template #icon><Icon name="edit" size="sm" /></template>{{ t('common.edit') }}
        </AntButton>
        <AntButton type="text" size="small" :disabled="!enabled" danger @click="emit('delete')">
          <template #icon><Icon name="trash" size="sm" /></template>{{ t('common.delete') }}
        </AntButton>
      </div>
    </div>

    <div class="settings-control-row settings-provider-options">
      <label class="settings-switch-label" :for="'provider-list-enabled-' + provider.id">
        <AntSwitch :id="'provider-list-enabled-' + provider.id" size="small" :checked="provider.enabled" :disabled="!enabled"
          @change="emit('toggleField', 'enabled')" />{{ t('common.enabled') }}
      </label>
      <label class="settings-switch-label" :for="'provider-list-refund-' + provider.id">
        <AntSwitch :id="'provider-list-refund-' + provider.id" size="small" :checked="provider.refund_enabled" :disabled="!enabled"
          @change="emit('toggleField', 'refund_enabled')" />{{ t('admin.settings.payment.refundEnabled') }}
      </label>
      <label v-if="provider.refund_enabled" class="settings-switch-label" :for="'provider-list-refund-user-' + provider.id">
        <AntSwitch :id="'provider-list-refund-user-' + provider.id" size="small" :checked="provider.allow_user_refund" :disabled="!enabled"
          @change="emit('toggleField', 'allow_user_refund')" />{{ t('admin.settings.payment.allowUserRefund') }}
      </label>
    </div>
    <div v-if="enabled && availableTypes.length" class="settings-control-row" role="group" :aria-label="t('admin.settings.payment.supportedTypes')">
      <AntButton v-for="pt in availableTypes" :key="pt.value" size="small"
        :type="isSelected(pt.value) ? 'primary' : 'default'" :aria-pressed="isSelected(pt.value)" @click="emit('toggleType', pt.value)">
        {{ pt.label }}
      </AntButton>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import AntButton from 'ant-design-vue/es/button'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import type { ProviderInstance } from '@/types/payment'
import type { TypeOption } from './providerConfig'
import { PAYMENT_MODE_QRCODE, PAYMENT_MODE_POPUP, PAYMENT_MODE_REDIRECT } from './providerConfig'

const PROVIDER_KEY_LABELS: Record<string, string> = {
  easypay: 'admin.settings.payment.providerEasypay',
  alipay: 'admin.settings.payment.providerAlipay',
  wxpay: 'admin.settings.payment.providerWxpay',
  stripe: 'admin.settings.payment.providerStripe',
  airwallex: 'admin.settings.payment.providerAirwallex',
}

const props = defineProps<{
  provider: ProviderInstance
  enabled: boolean
  availableTypes: TypeOption[]
}>()

const emit = defineEmits<{
  toggleField: [field: 'enabled' | 'refund_enabled' | 'allow_user_refund']
  toggleType: [type: string]
  edit: []
  delete: []
}>()

const { t } = useI18n()

const keyLabel = computed(() => t(PROVIDER_KEY_LABELS[props.provider.provider_key] || props.provider.provider_key))

const modeLabel = computed(() => {
  if (props.provider.payment_mode === PAYMENT_MODE_QRCODE) return t('admin.settings.payment.modeQRCode')
  if (props.provider.payment_mode === PAYMENT_MODE_POPUP) return t('admin.settings.payment.modePopup')
  if (props.provider.payment_mode === PAYMENT_MODE_REDIRECT) return t('admin.settings.payment.modeRedirect')
  return ''
})

function isSelected(type: string): boolean {
  return Array.isArray(props.provider.supported_types) && props.provider.supported_types.includes(type)
}
</script>
