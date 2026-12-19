<script lang="ts">
import type { Group } from '@/types'

export interface TeamField {
  id: string
  label: string
  type?: 'text' | 'textarea' | 'number' | 'email' | 'password' | 'checkbox' | 'select' | 'date' | 'choice' | 'group'
  initial?: string | number | boolean
  choices?: { value: string | number; label: string }[]
  required?: boolean
  min?: number
  max?: number
  maxLength?: number
  step?: string
  wide?: boolean
  advanced?: boolean
  when?: { field: string; value: string | number | boolean }
  placeholder?: string
  hint?: string
  unit?: string
  inputMode?: 'numeric' | 'decimal'
  autocomplete?: string
  pattern?: string
  groups?: Group[]
  currentGroup?: Group
}

export type TeamForm = Record<string, string | number | boolean>

export interface TeamAction {
  title: string
  message?: string
  fields?: TeamField[]
  danger?: boolean
  verify?: boolean
  submitLabel?: string
  submit: (form: TeamForm) => Promise<void>
}
</script>

<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntCollapse, { CollapsePanel as AntCollapsePanel } from 'ant-design-vue/es/collapse'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSelect from 'ant-design-vue/es/select'
import { totpAPI } from '@/api/totp'
import { isStepUpCancelled } from '@/composables/useStepUp'
import { teamErrorText } from '@/utils/teamFormat'
import TeamFormField from './TeamFormField.vue'
import '@/styles/teams-page.css'

const props = defineProps<{ action: TeamAction; zIndex?: number; lockMask?: boolean }>()
const emit = defineEmits<{ close: []; completed: [] }>()
const { t } = useI18n()
const id = useId()
const busy = shallowRef(false)
const error = shallowRef('')
const verification = shallowRef<'loading' | 'password' | 'code' | 'choice'>(props.action.verify ? 'loading' : 'password')
const selectedMethod = shallowRef<'password' | 'code'>('password')
const form = reactive<TeamForm>(Object.fromEntries((props.action.fields ?? []).map(field => [field.id, field.initial ?? (field.type === 'checkbox' ? false : '')])))
const fields = computed(() => (props.action.fields ?? []).filter(field => !field.when || form[field.when.field] === field.when.value))
const primary = computed(() => fields.value.filter(field => !field.advanced))
const advanced = computed(() => fields.value.filter(field => field.advanced))
const factor = computed<TeamField>(() => (verification.value === 'code' || (verification.value === 'choice' && selectedMethod.value === 'code'))
  ? { id: 'code', label: t('teams.ui.totpCode'), required: true, inputMode: 'numeric', autocomplete: 'one-time-code', pattern: '[0-9]{6}', maxLength: 6, wide: true }
  : { id: 'password', label: t('teams.ui.password'), type: 'password', required: true, autocomplete: 'current-password', maxLength: 128, wide: true })
const anyFields = computed(() => !!props.action.fields?.length || !!props.action.verify)
onMounted(async () => {
  if (!props.action.verify) return
  try { verification.value = (await totpAPI.getStatus()).enabled ? 'code' : 'password' }
  catch { verification.value = 'choice' }
})
function switchMethod() {
  form.code = ''
  form.password = ''
}
async function submit() {
  if (busy.value || verification.value === 'loading' || !validate()) return
  busy.value = true
  error.value = ''
  try {
    await props.action.submit({ ...form })
    emit('completed')
  } catch (e) {
    if (!isStepUpCancelled(e)) error.value = teamErrorText(e, t)
  } finally {
    busy.value = false
  }
}
function validate() {
  const activeFields = [...fields.value, ...(props.action.verify ? [factor.value] : [])]
  for (const field of activeFields) {
    const value = form[field.id]
    if (field.required && !String(value ?? '').trim()) {
      error.value = t('teams.ui.fieldRequired', { name: field.label })
      return false
    }
    if (field.type === 'number' && value !== '' && value != null) {
      const amount = Number(value)
      if (!Number.isFinite(amount) || (!field.step && !Number.isInteger(amount))
        || (field.min != null && amount < field.min) || (field.max != null && amount > field.max)) {
        error.value = t('teams.ui.fieldInvalid', { name: field.label })
        return false
      }
    }
    if (field.pattern && value && !new RegExp('^(?:' + field.pattern + ')$').test(String(value))) {
      error.value = t('teams.ui.fieldInvalid', { name: field.label })
      return false
    }
  }
  return true
}
</script>

<template>
  <AntDrawer open placement="right" :width="anyFields ? 'min(100%, 520px)' : 'min(100%, 420px)'" :title="action.title"
    :closable="!busy" :keyboard="!busy" :mask-closable="!busy && !lockMask" :z-index="zIndex" root-class-name="team-drawer"
    @close="!busy && emit('close')">
    <form :id="id" class="team-action-form" @submit.prevent="submit">
      <p v-if="action.message" class="team-form-message">{{ action.message }}</p>
      <div v-if="primary.length" class="team-form-grid">
        <TeamFormField v-for="field in primary" :key="field.id" v-model="form[field.id]" :field="field" :disabled="busy" />
      </div>
      <AntCollapse v-if="advanced.length" ghost class="team-form-advanced">
        <AntCollapsePanel key="advanced" :header="t('teams.ui.advanced')">
          <div class="team-form-grid">
            <TeamFormField v-for="field in advanced" :key="field.id" v-model="form[field.id]" :field="field" :disabled="busy" />
          </div>
        </AntCollapsePanel>
      </AntCollapse>
      <div v-if="action.verify" class="team-form-verification">
        <p v-if="verification === 'loading'" class="team-caption" role="status">{{ t('common.loading') }}</p>
        <template v-else>
          <div v-if="verification === 'choice'" class="team-form-field">
            <label :for="id + '-verification'" class="team-form-label">{{ t('teams.ui.verification') }}</label>
            <AntSelect :id="id + '-verification'" v-model:value="selectedMethod" :disabled="busy" :options="[
              { value: 'password', label: t('teams.ui.password') },
              { value: 'code', label: t('teams.ui.totpCode') },
            ]" @change="switchMethod" />
          </div>
          <TeamFormField :key="factor.id" v-model="form[factor.id]" :field="factor" :disabled="busy" />
        </template>
      </div>
      <AntAlert v-if="error" type="warning" show-icon :message="error" role="alert" />
    </form>
    <template #footer><div class="flex justify-end gap-2">
        <AntButton :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</AntButton>
        <AntButton type="primary" :danger="action.danger" :loading="busy"
          :disabled="verification === 'loading'" html-type="submit" :form="id">
          {{ busy ? t('common.submitting') : action.submitLabel || t('common.confirm') }}
        </AntButton>
      </div></template>
  </AntDrawer>
</template>
