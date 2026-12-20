<script setup lang="ts">
import { reactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs, { type Dayjs } from 'dayjs'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import { Textarea as TextArea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import { useAppStore } from '@/stores/app'
import { universalSubscriptionsAPI, universalError, type UniversalSubscription } from '@/api/universalSubscriptions'

const props = defineProps<{ row: UniversalSubscription }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const tr = (key: string) => t('admin.subscriptions.workspace.' + key)
const app = useAppStore()
const busy = shallowRef(false)
const error = shallowRef('')
const expires = shallowRef<Dayjs | undefined>(dayjs(props.row.expires_at))
const reason = shallowRef('')
const form = reactive({
  total_credit_usd: props.row.total_credit_usd ?? undefined,
  daily_limit_usd: props.row.daily_limit_usd ?? undefined,
  weekly_limit_usd: props.row.weekly_limit_usd ?? undefined,
  monthly_limit_usd: props.row.monthly_limit_usd ?? undefined,
})
const fields = [
  { key: 'total_credit_usd', label: 'totalCredit' }, { key: 'daily_limit_usd', label: 'daily' },
  { key: 'weekly_limit_usd', label: 'weekly' }, { key: 'monthly_limit_usd', label: 'monthly' },
] as const

async function save() {
  if (!reason.value.trim() || busy.value) return
  if (!expires.value?.isValid() || form.total_credit_usd == null || form.total_credit_usd <= 0) {
    error.value = tr('checkAdjustment')
    return
  }
  busy.value = true
  error.value = ''
  try {
    await universalSubscriptionsAPI.adjust(props.row, {
      total_credit_usd: form.total_credit_usd, daily_limit_usd: form.daily_limit_usd ?? 0,
      weekly_limit_usd: form.weekly_limit_usd ?? 0, monthly_limit_usd: form.monthly_limit_usd ?? 0,
      expires_at: expires.value.toISOString(), reason: reason.value.trim(),
    })
    app.showSuccess(tr('adjusted'))
    emit('saved')
    emit('close')
  } catch (err) {
    error.value = universalError(err, tr('tryAgain'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BusinessDrawer open :title="t('admin.subscriptions.adjustSubscription')" :busy="busy" :width="540" @close="emit('close')">
    <form id="subscription-adjust" class="subscription-form" @submit.prevent="save">
      <div>
        <span class="subscription-primary">{{ row.name }}</span>
        <span class="subscription-meta">{{ row.user_email || row.user_name || '#' + row.user_id }}</span>
      </div>
      <div class="subscription-form-grid">
        <label v-for="field in fields" :key="field.key" :for="'adjust-' + field.key">
          <span>{{ tr(field.label) }} <small class="subscription-meta">USD</small></span>
          <AntInputNumber :id="'adjust-' + field.key" v-model:value="form[field.key]" :disabled="busy"
            :min="field.key === 'total_credit_usd' ? 0.00000001 : 0" :step="0.01" :placeholder="field.key === 'total_credit_usd' ? undefined : tr('noLimit')" />
        </label>
        <label class="subscription-form-span" for="adjust-expiry">
          <span>{{ tr('localExpiry') }}</span>
          <AntDatePicker id="adjust-expiry" v-model:value="expires" format="YYYY-MM-DD HH:mm:ss" show-time :disabled="busy" />
        </label>
      </div>
      <label class="subscription-field" for="adjust-reason">
        <span>{{ tr('reason') }}</span>
        <TextArea id="adjust-reason" v-model:value="reason" :rows="2" :maxlength="4000" :disabled="busy" />
      </label>
      <p class="subscription-meta">{{ tr('adjustHint') }}</p>
      <AntAlert v-if="error" type="error" show-icon :message="error" />
    </form>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="subscription-adjust" :loading="busy" :disabled="!reason.trim()">{{ t('common.save') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
