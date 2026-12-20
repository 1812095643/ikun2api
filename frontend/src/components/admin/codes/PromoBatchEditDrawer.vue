<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { SaveOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import dayjs, { type Dayjs } from 'dayjs'
import { useI18n } from 'vue-i18n'
import promoAPI, { type PromoBatchFields } from '@/api/admin/promo'
import { getBrowserTimeZone } from '@/utils/format'
import CodeDrawer from './CodeDrawer.vue'
import { errorMessage } from './codePresentation'

const props = defineProps<{ open: boolean; ids: number[] }>()
const emit = defineEmits<{ close: []; closed: []; saved: [updated: number] }>()
const { t } = useI18n()
const busy = ref(false)
const problem = ref('')
const enabled = reactive({ status: false, bonus: false, limit: false, expiry: false, notes: false })
const form = reactive({
  status: undefined as PromoBatchFields['status'],
  bonus: null as number | null,
  limit: null as number | null,
  expiryMode: 'never' as 'never' | 'custom',
  expiry: undefined as Dayjs | undefined,
  notes: '',
})
const timeZone = getBrowserTimeZone()
const hasUpdates = computed(() => Object.values(enabled).some(Boolean))
const statusOptions = computed(() => [
  { value: 'active', label: t('admin.promo.statusActive') },
  { value: 'disabled', label: t('admin.promo.statusDisabled') },
])
const expiryOptions = computed(() => [
  { value: 'never', label: t('admin.promo.neverExpires') },
  { value: 'custom', label: t('admin.redeem.customExpiry') },
])
watch([enabled, form], () => { problem.value = '' })

async function save() {
  if (busy.value || !hasUpdates.value) return
  const fields: PromoBatchFields = {}
  if (enabled.status) {
    if (!form.status) {
      problem.value = t('admin.codes.promoChooseStatus')
      return
    }
    fields.status = form.status
  }
  if (enabled.bonus) {
    if (form.bonus == null || !Number.isFinite(form.bonus) || form.bonus < 0) {
      problem.value = t('admin.codes.nonNegativeBonus')
      return
    }
    fields.bonus_amount = form.bonus
  }
  if (enabled.limit) {
    if (form.limit == null || !Number.isSafeInteger(form.limit) || form.limit < 0) {
      problem.value = t('admin.codes.validUseLimit')
      return
    }
    fields.max_uses = form.limit
  }
  if (enabled.expiry) {
    if (form.expiryMode === 'never') {
      fields.expires_at = 0
    } else if (form.expiry?.isValid() && form.expiry.isAfter(dayjs())) {
      fields.expires_at = form.expiry.unix()
    } else {
      problem.value = t('admin.codes.expiryFuture')
      return
    }
  }
  if (enabled.notes) fields.notes = form.notes

  busy.value = true
  problem.value = ''
  try {
    const result = await promoAPI.batchUpdate(props.ids, fields)
    emit('saved', result.updated)
  } catch (error) {
    problem.value = errorMessage(error, t('admin.codes.promoBatchFailed'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <CodeDrawer :open="open" :title="t('admin.codes.promoBatchTitle')" :busy="busy" @close="emit('close')" @closed="emit('closed')">
    <div class="code-panel-flow">
      <div class="code-batch-description">
        <span>{{ t('admin.codes.promoSelected', { count: ids.length }) }}</span>
        <span class="code-caption">{{ t('admin.codes.checkedFieldsOnly') }}</span>
      </div>
      <AntForm id="promo-batch-form" class="code-form code-patch-form" layout="vertical" :disabled="busy" @submit="save">
        <div class="code-patch-field">
          <AntCheckbox v-model:checked="enabled.status">{{ t('admin.promo.status') }}</AntCheckbox>
          <AntSelect v-if="enabled.status" v-model:value="form.status" :options="statusOptions"
            :aria-label="t('admin.promo.status')" :placeholder="t('admin.codes.promoChooseStatus')" />
        </div>
        <div class="code-patch-field">
          <AntCheckbox v-model:checked="enabled.bonus">{{ t('admin.promo.bonusAmount') }}</AntCheckbox>
          <AntInputNumber v-if="enabled.bonus" :value="form.bonus ?? undefined" :min="0" :step="0.01"
            :aria-label="t('admin.promo.bonusAmount')" @update:value="form.bonus = typeof $event === 'number' ? $event : null" />
        </div>
        <div class="code-patch-field">
          <AntCheckbox v-model:checked="enabled.limit">{{ t('admin.promo.maxUses') }}</AntCheckbox>
          <template v-if="enabled.limit">
            <AntInputNumber :value="form.limit ?? undefined" :min="0" :precision="0"
              :aria-label="t('admin.promo.maxUses')" @update:value="form.limit = typeof $event === 'number' ? $event : null" />
            <span class="code-caption">{{ t('admin.promo.zeroUnlimited') }}</span>
          </template>
        </div>
        <div class="code-patch-field">
          <AntCheckbox v-model:checked="enabled.expiry">{{ t('admin.promo.expiresAt') }}</AntCheckbox>
          <template v-if="enabled.expiry">
            <AntSelect v-model:value="form.expiryMode" :options="expiryOptions" :aria-label="t('admin.promo.expiresAt')" />
            <template v-if="form.expiryMode === 'custom'">
              <AntDatePicker v-model:value="form.expiry" :show-time="{ format: 'HH:mm' }" format="YYYY-MM-DD HH:mm"
                :disabled-date="(date: Dayjs) => date.isBefore(dayjs(), 'day')" :aria-label="t('admin.promo.expiresAt')" />
              <span class="code-caption">{{ t('admin.redeem.localTimeZoneHint', { timezone: timeZone }) }}</span>
            </template>
          </template>
        </div>
        <div class="code-patch-field">
          <AntCheckbox v-model:checked="enabled.notes">{{ t('admin.promo.notes') }}</AntCheckbox>
          <AntInput.TextArea v-if="enabled.notes" v-model:value="form.notes" :rows="3" :aria-label="t('admin.promo.notes')"
            :placeholder="t('admin.redeem.batchNotesPlaceholder')" />
        </div>
        <AntAlert v-if="problem" type="warning" show-icon :message="problem" />
      </AntForm>
    </div>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="promo-batch-form" :loading="busy" :disabled="!hasUpdates">
        <template #icon><SaveOutlined aria-hidden="true" /></template>{{ t('common.save') }}
      </AntButton>
    </template>
  </CodeDrawer>
</template>
