<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AdminUser } from '@/types'
import { newBusinessOperationKey } from '@/utils/business'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'

const props = defineProps<{ show: boolean, user: AdminUser | null, operation: 'add' | 'subtract'; embedded?: boolean }>()
const emit = defineEmits(['close', 'success', 'busy']); const { t } = useI18n(); const appStore = useAppStore()

const operationKey = ref(newBusinessOperationKey())
const submitting = ref(false); const form = reactive({ amount: 0, notes: '', gift: false, onAccount: false })
watch(() => [form.amount, form.notes, form.gift, form.onAccount], () => { operationKey.value = newBusinessOperationKey() })
watch(() => form.onAccount, value => { if (value) form.gift = false })
watch(() => form.gift, value => { if (value) form.onAccount = false })
watch(() => props.show, (v) => { if(v) { form.amount = 0; form.notes = ''; form.gift = false; form.onAccount = false; operationKey.value = newBusinessOperationKey() } })

// 格式化余额：显示完整精度，去除尾部多余的0
const formatBalance = (value: number) => {
  if (value === 0) return '0.00'
  // 最多保留8位小数，去除尾部的0
  const formatted = value.toFixed(8).replace(/\.?0+$/, '')
  // 确保至少有2位小数
  const parts = formatted.split('.')
  if (parts.length === 1) return formatted + '.00'
  if (parts[1].length === 1) return formatted + '0'
  return formatted
}

// 填入全部余额
const fillAllBalance = () => {
  if (props.user) {
    form.amount = props.user.balance
  }
}

const calculateNewBalance = () => {
  if (!props.user) return 0
  const result = props.operation === 'add' ? props.user.balance + form.amount : props.user.balance - form.amount
  // 避免浮点数精度问题导致的 -0.00 显示
  return Math.abs(result) < 1e-10 ? 0 : result
}
const handleBalanceSubmit = async () => {
  if (!props.user || submitting.value) return
  if (!Number.isFinite(form.amount) || form.amount <= 0) {
    appStore.showError(t('admin.users.amountRequired'))
    return
  }
  // 退款时验证金额不超过实际余额
  if (props.operation === 'subtract' && form.amount > props.user.balance) {
    appStore.showError(t('admin.users.insufficientBalance'))
    return
  }
  submitting.value = true
  emit('busy', true)
  try {
    const updated = await adminAPI.users.updateBalance(props.user.id, form.amount, props.operation, form.notes, form.gift, form.onAccount ? { operationKey: operationKey.value } : undefined)
    appStore.showSuccess(t('common.success')); emit('success', updated); emit('close')
  } catch (e: any) {
    console.error('Failed to update balance:', e)
    appStore.showError(extractApiErrorMessage(e, t('common.error')))
  } finally { submitting.value = false; emit('busy', false) }
}
</script>

<template>
  <component :is="embedded ? 'section' : BusinessDrawer" :open="show" :title="operation === 'add' ? t('admin.users.deposit') : t('admin.users.withdraw')"
    :width="480" :busy="submitting" @close="$emit('close')">
    <form v-if="user" id="balance-form" class="balance-form" @submit.prevent="handleBalanceSubmit">
      <div v-if="!embedded" class="balance-user">
        <span>{{ user.email }}</span>
        <span>{{ t('admin.users.currentBalance') }} ${{ formatBalance(user.balance) }}</span>
      </div>
      <div>
        <label for="balance-amount">{{ operation === 'add' ? t('admin.users.depositAmount') : t('admin.users.withdrawAmount') }}</label>
        <div class="flex gap-2">
          <AntInputNumber id="balance-amount" :value="form.amount || undefined" prefix="$" class="min-w-0 flex-1"
            :controls="false" :disabled="submitting" @update:value="form.amount = Number($event ?? 0)" />
          <AntButton v-if="operation === 'subtract'" :disabled="submitting" @click="fillAllBalance">{{ t('admin.users.withdrawAll') }}</AntButton>
        </div>
      </div>
      <div>
        <label for="balance-notes">{{ t('admin.users.notes') }}</label>
        <AntInput.TextArea id="balance-notes" v-model:value="form.notes" :rows="3" :disabled="submitting" />
      </div>
      <template v-if="operation === 'add'">
        <AntCheckbox v-model:checked="form.gift" :disabled="submitting">{{ t('business.giftBalance') }}</AntCheckbox>
        <AntCheckbox v-model:checked="form.onAccount" :disabled="submitting" data-test="on-account-toggle">
          {{ t('business.onAccount') }} <span class="hint">{{ t('business.onAccountHint') }}</span>
        </AntCheckbox>
      </template>
      <div v-if="form.amount > 0" class="balance-preview">
        <span>{{ t('admin.users.newBalance') }}</span><span>${{ formatBalance(calculateNewBalance()) }}</span>
      </div>
      <div v-if="embedded" class="inline-actions">
        <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" :loading="submitting" :danger="operation === 'subtract'" :disabled="!form.amount || form.amount <= 0">{{ t(operation === 'add' ? 'admin.users.confirmDeposit' : 'admin.users.confirmWithdraw') }}</AntButton>
      </div>
    </form>
    <template v-if="!embedded" #footer>
      <AntButton :disabled="submitting" @click="$emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton html-type="submit" form="balance-form" type="primary" :danger="operation === 'subtract'"
        :loading="submitting" :disabled="!user || !form.amount || form.amount < 0">{{ t('common.confirm') }}</AntButton>
    </template>
  </component>
</template>
<style scoped>
.inline-actions { display:flex; justify-content:flex-end; gap:8px; }
.balance-form { display: grid; gap: 18px; }
.balance-form label[for] { display: block; margin-bottom: 6px; }
.balance-form .ant-checkbox-wrapper { margin-inline: 0; }
.balance-user { display: grid; gap: 4px; padding-bottom: 16px; border-bottom: 1px solid var(--ikun-line); overflow-wrap: anywhere; }
.balance-user span + span, .hint { color: var(--ikun-muted); }
.balance-preview { display: flex; justify-content: space-between; gap: 8px; color: var(--ikun-accent); font-variant-numeric: tabular-nums; }
</style>
