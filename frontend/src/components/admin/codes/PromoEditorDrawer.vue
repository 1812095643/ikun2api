<script setup lang="ts">
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { CopyOutlined, LinkOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntRadio from 'ant-design-vue/es/radio'
import dayjs, { type Dayjs } from 'dayjs'
import { useI18n } from 'vue-i18n'
import promoAPI from '@/api/admin/promo'
import { useClipboard } from '@/composables/useClipboard'
import type { PromoCode } from '@/types'
import { newBusinessOperationKey } from '@/utils/business'
import { formatCurrency, getBrowserTimeZone } from '@/utils/format'
import CodeDrawer from './CodeDrawer.vue'
import CodeText from './CodeText.vue'
import { errorMessage, promoRegisterLink, promoUsage } from './codePresentation'

const props = defineProps<{ open: boolean; code?: PromoCode }>()
const emit = defineEmits<{ close: []; closed: []; saved: [created: boolean] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const form = reactive({
  code: props.code?.code ?? '',
  count: 1 as number | null,
  bonus: (props.code?.bonus_amount ?? 1) as number | null,
  maxUses: (props.code?.max_uses ?? 0) as number | null,
  expiry: props.code?.expires_at ? dayjs(props.code.expires_at) : undefined as Dayjs | undefined,
  notes: props.code?.notes ?? '',
  status: props.code?.status ?? 'active',
})
const busy = ref(false)
const problem = ref('')
const created = shallowRef<PromoCode[]>()
const firstCreated = computed(() => created.value?.[0])
const count = computed(() => form.code.trim() ? 1 : form.count)
const resultText = computed(() => created.value?.map(code => code.code).join('\n') ?? '')
const timeZone = getBrowserTimeZone()
let batchAttempt: { body: string; key: string } | undefined

watch(form, () => { problem.value = '' })

async function save() {
  if (busy.value) return
  const code = form.code.trim()
  if (props.code && !code) {
    problem.value = t('admin.codes.promoCodeRequired')
    return
  }
  const quantity = count.value
  if (!props.code && (quantity == null || !Number.isInteger(quantity) || quantity < 1 || quantity > 100)) {
    problem.value = t('admin.codes.countRange')
    return
  }
  if (form.bonus == null || !Number.isFinite(form.bonus) || (props.code ? form.bonus < 0 : form.bonus < 0.01)) {
    problem.value = t(props.code ? 'admin.codes.nonNegativeBonus' : 'admin.codes.positiveBonus')
    return
  }
  if (form.maxUses != null && (!Number.isSafeInteger(form.maxUses) || form.maxUses < 0)) {
    problem.value = t('admin.codes.validUseLimit')
    return
  }
  if (form.expiry && (!form.expiry.isValid() || (!props.code && !form.expiry.isAfter(dayjs())))) {
    problem.value = t('admin.codes.expiryFuture')
    return
  }

  const payload = { bonus_amount: form.bonus, max_uses: form.maxUses ?? 0, notes: form.notes }
  busy.value = true
  problem.value = ''
  try {
    if (props.code) {
      await promoAPI.update(props.code.id, { ...payload, code, status: form.status, expires_at: form.expiry?.unix() ?? 0 })
    } else if (quantity && quantity > 1) {
      const request = { ...payload, count: quantity, expires_at: form.expiry?.unix() }
      const body = JSON.stringify(request)
      if (batchAttempt?.body !== body) batchAttempt = { body, key: newBusinessOperationKey() }
      created.value = await promoAPI.createBatch(request, batchAttempt.key)
    } else {
      created.value = [await promoAPI.create({ ...payload, code: code || undefined, expires_at: form.expiry?.unix() })]
    }
    emit('saved', Boolean(created.value))
  } catch (error) {
    problem.value = errorMessage(error, t(props.code ? 'admin.promo.failedToUpdate' : 'admin.promo.failedToCreate'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <CodeDrawer :open="open" :title="t(created ? 'admin.codes.promoReady' : code ? 'admin.promo.editCode' : 'admin.promo.createCode')"
    :busy="busy" :dismissible="Boolean(created)" @close="emit('close')" @closed="emit('closed')">
    <div v-if="created && firstCreated" class="code-panel-flow">
      <AntAlert type="success" show-icon
        :message="created.length > 1 ? t('admin.codes.promoBatchCreated', { count: created.length }) : t('admin.codes.promoReadyHint')" />
      <div class="code-detail">
        <CodeText v-if="created.length === 1" :value="firstCreated.code" />
        <dl class="code-detail-grid">
          <div><dt>{{ t('admin.codes.registrationBonus') }}</dt><dd>{{ formatCurrency(firstCreated.bonus_amount) }}</dd></div>
          <div><dt>{{ t('admin.codes.useCount') }}</dt><dd>{{ promoUsage(firstCreated) }}</dd></div>
        </dl>
      </div>
      <AntInput.TextArea v-if="created.length > 1" class="code-result-text" :value="resultText" readonly
        :auto-size="{ minRows: 3, maxRows: 10 }" :aria-label="t('admin.promo.code')" />
    </div>
    <AntForm v-else id="promo-code-form" class="code-form" layout="vertical" :disabled="busy" @submit="save">
      <div :class="{ 'code-form-grid code-form-grid--code-count': !code }">
        <AntForm.Item :label="t('admin.promo.code')" html-for="promo-code" :required="Boolean(code)">
          <AntInput id="promo-code" v-model:value="form.code" :maxlength="32" :spellcheck="false"
            autocomplete="off" :placeholder="code ? undefined : t('admin.promo.autoGenerate')" />
        </AntForm.Item>
        <AntForm.Item v-if="!code" :label="t('admin.redeem.count')" html-for="promo-count" :extra="t('admin.codes.promoCountHint')">
          <AntInputNumber id="promo-count" :value="count ?? undefined" :disabled="Boolean(form.code.trim())"
            :min="1" :max="100" :precision="0" @update:value="form.count = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
      </div>
      <div class="code-form-grid">
        <AntForm.Item :label="t('admin.promo.bonusAmount')" html-for="promo-bonus" required>
          <AntInputNumber id="promo-bonus" :value="form.bonus ?? undefined" :step="0.01" :min="code ? 0 : 0.01"
            @update:value="form.bonus = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
        <AntForm.Item :label="t('admin.promo.maxUses')" html-for="promo-limit" :extra="t('admin.promo.zeroUnlimited')">
          <AntInputNumber id="promo-limit" :value="form.maxUses ?? undefined" :min="0" :precision="0"
            @update:value="form.maxUses = typeof $event === 'number' ? $event : null" />
        </AntForm.Item>
      </div>
      <AntForm.Item v-if="code" :label="t('admin.promo.status')">
        <AntRadio.Group v-model:value="form.status" class="code-options" button-style="solid" :aria-label="t('admin.promo.status')">
          <AntRadio.Button value="active">{{ t('admin.promo.statusActive') }}</AntRadio.Button>
          <AntRadio.Button value="disabled">{{ t('admin.promo.statusDisabled') }}</AntRadio.Button>
        </AntRadio.Group>
      </AntForm.Item>
      <AntForm.Item :label="t('admin.promo.expiresAt')" html-for="promo-expiry"
        :extra="t('admin.codes.promoExpiryHint', { timezone: timeZone })">
        <AntDatePicker id="promo-expiry" v-model:value="form.expiry" :show-time="{ format: 'HH:mm' }" format="YYYY-MM-DD HH:mm"
          :disabled-date="!code ? (date: Dayjs) => date.isBefore(dayjs(), 'day') : undefined" :placeholder="t('admin.promo.neverExpires')" />
      </AntForm.Item>
      <AntForm.Item :label="t('admin.promo.notes')" html-for="promo-notes">
        <AntInput.TextArea id="promo-notes" v-model:value="form.notes" :rows="3" :placeholder="t('admin.promo.notesPlaceholder')" />
      </AntForm.Item>
      <AntAlert v-if="problem" type="warning" show-icon :message="problem" />
    </AntForm>
    <template #footer>
      <template v-if="created && firstCreated">
        <AntButton @click="emit('close')">{{ t('admin.codes.done') }}</AntButton>
        <AntButton v-if="created.length > 1" @click="copyToClipboard(resultText)">
          <template #icon><CopyOutlined aria-hidden="true" /></template>{{ t('admin.redeem.copyAll') }}
        </AntButton>
        <AntButton v-if="created.length > 1" type="primary" @click="copyToClipboard(created.map(promoRegisterLink).join('\n'))">
          <template #icon><LinkOutlined aria-hidden="true" /></template>{{ t('admin.codes.copyAllPromoLinks') }}
        </AntButton>
        <AntButton v-else type="primary" @click="copyToClipboard(promoRegisterLink(firstCreated), t('admin.promo.registerLinkCopied'))">
          <template #icon><LinkOutlined aria-hidden="true" /></template>{{ t('admin.promo.copyRegisterLink') }}
        </AntButton>
      </template>
      <template v-else>
        <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" html-type="submit" form="promo-code-form" :loading="busy">
          <template #icon><SaveOutlined v-if="code" aria-hidden="true" /><PlusOutlined v-else aria-hidden="true" /></template>
          {{ code ? t('common.save') : count && count > 1 ? t('admin.codes.promoCreateCount', { count }) : t('common.create') }}
        </AntButton>
      </template>
    </template>
  </CodeDrawer>
</template>
