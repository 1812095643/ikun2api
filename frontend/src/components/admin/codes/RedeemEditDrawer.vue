<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { SaveOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntForm from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import dayjs, { type Dayjs } from 'dayjs'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { BatchUpdateRedeemCodeFields, Group, RedeemCode } from '@/types'
import { formatDateTimeToMinute, getBrowserTimeZone } from '@/utils/format'
import CodeDrawer from './CodeDrawer.vue'
import CodeText from './CodeText.vue'
import { errorMessage, redeemValue } from './codePresentation'

const props = defineProps<{ open: boolean; codes: RedeemCode[]; single?: boolean }>()
const emit = defineEmits<{ close: []; closed: []; saved: [] }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const singleCode = props.single ? props.codes[0] : undefined
const notesOnly = computed(() => props.codes.some(code => code.status === 'used'))
const canChangeGroup = !singleCode || (singleCode.type === 'subscription' && !singleCode.subscription_name)
const busy = ref(false)
const problem = ref('')
const groups = ref<Group[]>()
const groupsLoading = ref(false)
const groupsFailed = ref(false)
const fields = reactive({ status: false, expiresAt: false, notes: false, group: false })
const initial = {
  status: singleCode ? (singleCode.status === 'unused' || singleCode.status === 'disabled' ? singleCode.status : undefined) : 'disabled' as const,
  expiry: singleCode?.expires_at ? 'custom' as const : 'clear' as const,
  expiresAt: singleCode?.expires_at ? dayjs(singleCode.expires_at) : undefined as Dayjs | undefined,
  notes: singleCode?.notes ?? '',
  groupId: singleCode?.group_id ?? 0,
}
const form = reactive({ ...initial })
const statusOptions = computed(() => (['unused', 'disabled'] as const).map(value => ({ value, label: t('admin.redeem.status.' + value) })))
const expiryOptions = computed(() => [
  { value: 'clear', label: t('admin.redeem.neverExpires') },
  { value: 'custom', label: t('admin.redeem.customExpiry') },
])
const groupOptions = computed(() => [
  { value: 0, label: t('admin.redeem.clearGroup') },
  ...(!groups.value && singleCode?.group_id && singleCode.group ? [{ value: singleCode.group_id, label: singleCode.group.name }] : []),
  ...(groups.value ?? []).filter(group => group.subscription_type === 'subscription').map(group => ({ value: group.id, label: group.name })),
])
const changes = computed(() => {
  const next = singleCode
    ? {
        notes: form.notes !== initial.notes,
        status: form.status !== undefined && form.status !== initial.status,
        group: canChangeGroup && form.groupId !== initial.groupId,
        expiresAt: form.expiry !== initial.expiry || (form.expiry === 'custom' && form.expiresAt?.valueOf() !== initial.expiresAt?.valueOf()),
      }
    : { ...fields }
  return notesOnly.value ? { ...next, status: false, expiresAt: false, group: false } : next
})
const hasUpdates = computed(() => Object.values(changes.value).some(Boolean))
const dateLabel = (date?: string | null) => formatDateTimeToMinute(date, locale.value)
const timeZone = getBrowserTimeZone()

async function loadGroups() {
  if (groupsLoading.value) return
  groupsLoading.value = true
  groupsFailed.value = false
  try {
    groups.value = await adminAPI.groups.getAll()
  } catch {
    groupsFailed.value = true
  } finally {
    groupsLoading.value = false
  }
}

watch(() => fields.group, enabled => { if (enabled && !groups.value) void loadGroups() })
watch([fields, form], () => { problem.value = '' })

async function save() {
  if (!hasUpdates.value || busy.value) return
  const patch: BatchUpdateRedeemCodeFields = {}
  if (changes.value.notes) patch.notes = form.notes
  if (changes.value.status) patch.status = form.status
  if (changes.value.group) patch.group_id = form.groupId || null
  if (changes.value.expiresAt) {
    if (form.expiry === 'clear') {
      patch.expires_at = null
    } else if (form.expiresAt?.isValid() && form.expiresAt.isAfter(dayjs())) {
      patch.expires_at = form.expiresAt.toISOString()
    } else {
      problem.value = t('admin.codes.expiryFuture')
      return
    }
  }
  busy.value = true
  problem.value = ''
  try {
    const result = await adminAPI.redeem.batchUpdate(props.codes.map(code => code.id), patch)
    appStore.showSuccess(t('admin.redeem.batchUpdateSuccess', { count: result.updated }))
    emit('saved')
  } catch (error) {
    problem.value = errorMessage(error, t('admin.redeem.failedToBatchUpdate'))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <CodeDrawer :open="open" :title="t(single ? 'admin.codes.editRedeem' : 'admin.redeem.batchUpdateTitle')" :busy="busy"
    @close="emit('close')" @closed="emit('closed')">
    <div class="code-panel-flow">
      <div v-if="singleCode" class="code-detail">
        <CodeText :value="singleCode.code" />
        <dl class="code-detail-grid">
          <div><dt>{{ t('admin.redeem.columns.type') }}</dt><dd>{{ t('admin.redeem.types.' + singleCode.type) }}</dd></div>
          <div>
            <dt>{{ t('admin.redeem.columns.value') }}</dt>
            <dd v-if="singleCode.type === 'subscription'">
              {{ singleCode.subscription_name || singleCode.group?.name || '—' }} · {{ singleCode.validity_days || 30 }} {{ t('admin.redeem.days') }}
            </dd>
            <dd v-else>{{ redeemValue(singleCode) }}</dd>
          </div>
          <div><dt>{{ t('admin.redeem.columns.status') }}</dt><dd>{{ t('admin.redeem.status.' + singleCode.status) }}</dd></div>
          <div><dt>{{ t('admin.redeem.columns.expiresAt') }}</dt><dd>{{ dateLabel(singleCode.expires_at) || t('admin.redeem.neverExpires') }}</dd></div>
          <div>
            <dt>{{ t('admin.redeem.columns.usedBy') }}</dt>
            <dd>{{ singleCode.user?.email || (singleCode.used_by == null ? '—' : t('admin.redeem.userPrefix', { id: singleCode.used_by })) }}</dd>
          </div>
          <div><dt>{{ t('admin.redeem.columns.usedAt') }}</dt><dd>{{ dateLabel(singleCode.used_at) || '—' }}</dd></div>
        </dl>
      </div>
      <div v-else class="code-batch-description">
        <span>{{ t('admin.redeem.selectedCount', { count: codes.length }) }}</span>
        <span class="code-caption">{{ t('admin.codes.checkedFieldsOnly') }}</span>
      </div>
      <AntAlert v-if="notesOnly" type="info" show-icon :message="t(singleCode ? 'admin.codes.usedSingleNotesOnly' : 'admin.codes.usedNotesOnly')" />
      <AntForm id="redeem-edit-form" class="code-form code-patch-form" :class="{ 'code-patch-form--single': singleCode }"
        data-test="batch-update-form" layout="vertical" :disabled="busy" @submit="save">
        <div v-if="!notesOnly" class="code-patch-field">
          <label v-if="singleCode" for="redeem-edit-status">{{ t('admin.redeem.batchFields.status') }}</label>
          <AntCheckbox v-else v-model:checked="fields.status" data-test="batch-field-status">{{ t('admin.redeem.batchFields.status') }}</AntCheckbox>
          <AntSelect v-if="singleCode || fields.status" id="redeem-edit-status" v-model:value="form.status" data-test="batch-status-select"
            :placeholder="singleCode ? t('admin.redeem.status.' + singleCode.status) : undefined"
            :aria-label="t('admin.redeem.batchFields.status')" :options="statusOptions" />
        </div>
        <div v-if="!notesOnly" class="code-patch-field">
          <label v-if="singleCode" for="redeem-edit-expiry">{{ t('admin.redeem.batchFields.expiresAt') }}</label>
          <AntCheckbox v-else v-model:checked="fields.expiresAt">{{ t('admin.redeem.batchFields.expiresAt') }}</AntCheckbox>
          <template v-if="singleCode || fields.expiresAt">
            <AntSelect id="redeem-edit-expiry" v-model:value="form.expiry" :aria-label="t('admin.redeem.batchFields.expiresAt')" :options="expiryOptions" />
            <AntDatePicker v-if="form.expiry === 'custom'" v-model:value="form.expiresAt" :show-time="{ format: 'HH:mm' }"
              format="YYYY-MM-DD HH:mm" :disabled-date="(date: Dayjs) => date.isBefore(dayjs(), 'day')"
              :aria-label="t('admin.redeem.batchFields.expiresAt')" />
            <span v-if="form.expiry === 'custom'" class="code-caption">{{ t('admin.redeem.localTimeZoneHint', { timezone: timeZone }) }}</span>
          </template>
        </div>
        <div class="code-patch-field">
          <label v-if="singleCode" for="redeem-edit-notes">{{ t('admin.redeem.batchFields.notes') }}</label>
          <AntCheckbox v-else v-model:checked="fields.notes" data-test="batch-field-notes">{{ t('admin.redeem.batchFields.notes') }}</AntCheckbox>
          <AntInput.TextArea v-if="singleCode || fields.notes" id="redeem-edit-notes" v-model:value="form.notes" data-test="batch-notes-input" :rows="3"
            :aria-label="t('admin.redeem.batchFields.notes')" :placeholder="t('admin.redeem.batchNotesPlaceholder')" />
        </div>
        <div v-if="!notesOnly && canChangeGroup" class="code-patch-field">
          <label v-if="singleCode" for="redeem-edit-group">{{ t('admin.redeem.batchFields.group') }}</label>
          <AntCheckbox v-else v-model:checked="fields.group">{{ t('admin.redeem.batchFields.group') }}</AntCheckbox>
          <template v-if="singleCode || fields.group">
            <AntSelect id="redeem-edit-group" v-model:value="form.groupId" show-search option-filter-prop="label" :loading="groupsLoading"
              :aria-label="t('admin.redeem.batchFields.group')" :options="groupOptions"
              @dropdown-visible-change="visible => { if (visible && !groups) loadGroups() }" />
            <AntButton v-if="groupsFailed" type="link" size="small" class="code-inline-link" @click="loadGroups">{{ t('admin.codes.loadGroupsRetry') }}</AntButton>
          </template>
        </div>
        <AntAlert v-if="problem" type="warning" show-icon :message="problem" />
      </AntForm>
    </div>
    <template #footer>
      <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="redeem-edit-form" :loading="busy" :disabled="!hasUpdates">
        <template #icon><SaveOutlined aria-hidden="true" /></template>{{ t('common.save') }}
      </AntButton>
    </template>
  </CodeDrawer>
</template>
