<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { BatchUpdateUserLimitsRequest } from '@/api/admin/users'
import { useAppStore } from '@/stores/app'

import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import UserConfirm from './UserConfirm.vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntAlert from 'ant-design-vue/es/alert'

const pending = ref<BatchUpdateUserLimitsRequest>()
const confirmation = ref('')
const props = defineProps<{
  show: boolean
  selectedIds: number[]
}>()

const emit = defineEmits<{
  close: []
  success: [affected: number]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const enableConcurrency = ref(false)
const enableRPMLimit = ref(false)
const concurrencyValue = ref<string | number>('')
const rpmLimitValue = ref<string | number>('')
const submitting = ref(false)
const MAX_BATCH_USER_IDS = 500

const parseLimit = (value: string | number): number | null | undefined => {
  const trimmed = String(value).trim()
  if (!trimmed) return undefined
  const parsed = Number(trimmed)
  if (!Number.isInteger(parsed) || parsed < 0) return null
  return parsed
}

const parsedConcurrency = computed(() =>
  enableConcurrency.value ? parseLimit(concurrencyValue.value) : undefined
)
const parsedRPMLimit = computed(() =>
  enableRPMLimit.value ? parseLimit(rpmLimitValue.value) : undefined
)
const hasInvalidValue = computed(() =>
  parsedConcurrency.value === null || parsedRPMLimit.value === null
)
const hasUpdate = computed(() =>
  (parsedConcurrency.value !== undefined && parsedConcurrency.value !== null)
  || (parsedRPMLimit.value !== undefined && parsedRPMLimit.value !== null)
)
const selectionTooLarge = computed(() => props.selectedIds.length > MAX_BATCH_USER_IDS)
const canSubmit = computed(() =>
  props.selectedIds.length > 0
  && !selectionTooLarge.value
  && hasUpdate.value
  && !hasInvalidValue.value
  && !submitting.value
)

const reset = () => {
  enableConcurrency.value = false
  enableRPMLimit.value = false
  concurrencyValue.value = ''
  rpmLimitValue.value = ''
  submitting.value = false
}

watch(
  () => props.show,
  (show) => {
    pending.value = undefined
    if (show) reset()
  }
)

const handleSubmit = async () => {
  if (!canSubmit.value || pending.value) return

  const request: BatchUpdateUserLimitsRequest = {
    user_ids: [...props.selectedIds],
    all: false
  }
  const fields: string[] = []
  if (parsedConcurrency.value !== undefined && parsedConcurrency.value !== null) {
    request.concurrency = parsedConcurrency.value
    fields.push(
      t('admin.users.bulkLimits.concurrencyValue', { value: parsedConcurrency.value })
    )
  }
  if (parsedRPMLimit.value !== undefined && parsedRPMLimit.value !== null) {
    request.rpm_limit = parsedRPMLimit.value
    fields.push(
      parsedRPMLimit.value === 0
        ? t('admin.users.bulkLimits.rpmUnlimitedValue')
        : t('admin.users.bulkLimits.rpmValue', { value: parsedRPMLimit.value })
    )
  }

  confirmation.value = t('admin.users.bulkLimits.confirm', { count: request.user_ids.length, fields: fields.join(', ') })
  pending.value = request
}

async function confirmChange() {
  const request = pending.value
  if (!request || submitting.value) return
  pending.value = undefined
  submitting.value = true
  try {
    const result = await adminAPI.users.batchUpdateLimits(request)
    appStore.showSuccess(
      t('admin.users.bulkLimits.success', { count: result.affected })
    )
    emit('success', result.affected)
    emit('close')
  } catch (error: any) {
    appStore.showError(
      extractApiErrorMessage(error, t('admin.users.bulkLimits.failed'))
    )
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BusinessDrawer :open="show" :width="520" :title="t('admin.users.bulkLimits.title')" :busy="submitting" @close="emit('close')">
    <form id="bulk-user-limits" @submit.prevent="handleSubmit">
      <div>{{ t('admin.users.bulkLimits.selectedCount', { count: selectedIds.length }) }}</div>
      <div class="limit-row">
        <AntCheckbox v-model:checked="enableConcurrency" data-test="enable-concurrency" :disabled="submitting">{{ t('admin.users.columns.concurrency') }}</AntCheckbox>
        <AntInput v-model:value="concurrencyValue" data-test="concurrency-input" :disabled="!enableConcurrency || submitting" type="number" min="0" step="1" :aria-label="t('admin.users.columns.concurrency')" />
      </div>
      <div class="limit-row">
        <AntCheckbox v-model:checked="enableRPMLimit" data-test="enable-rpm-limit" :disabled="submitting">{{ t('admin.users.form.rpmLimit') }}</AntCheckbox>
        <AntInput v-model:value="rpmLimitValue" data-test="rpm-limit-input" :disabled="!enableRPMLimit || submitting" type="number" min="0" step="1" :aria-label="t('admin.users.form.rpmLimit')" />
      </div>
      <small v-if="parsedRPMLimit === 0 || parsedConcurrency === 0">{{ t('admin.users.bulkLimits.unlimited') }}</small>
      <AntAlert v-if="hasInvalidValue" type="warning" :message="t('admin.users.bulkLimits.nonNegativeInteger')" />
      <AntAlert v-if="selectionTooLarge" type="warning" :message="t('admin.users.bulkLimits.selectionLimit', { max: MAX_BATCH_USER_IDS, limit: MAX_BATCH_USER_IDS })" />
    </form>
    <template #footer>
      <AntButton :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="bulk-user-limits" data-test="submit" :disabled="!canSubmit" :loading="submitting">{{ t('admin.users.bulkLimits.apply') }}</AntButton>
    </template>
  </BusinessDrawer>
  <UserConfirm :show="!!pending" :title="t('admin.users.bulkLimits.title')" :message="confirmation" @cancel="pending = undefined" @confirm="confirmChange" />
</template>
<style scoped>
form { display:grid; gap:16px; }
.limit-row { display:grid; grid-template-columns:minmax(0,1fr) 36%; align-items:center; gap:12px; padding-top:16px; border-top:1px solid var(--ikun-line); }
small { color:var(--ikun-muted); }
</style>
