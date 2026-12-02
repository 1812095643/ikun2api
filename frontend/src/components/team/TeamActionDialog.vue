<script lang="ts">
export interface TeamField {
  id: string
  label: string
  type?: 'text' | 'textarea' | 'number' | 'email' | 'password' | 'checkbox' | 'select' | 'date' | 'choice'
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
  unit?: string
  inputMode?: 'numeric' | 'decimal'
  autocomplete?: string
  pattern?: string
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
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { totpAPI } from '@/api/totp'
import { isStepUpCancelled } from '@/composables/useStepUp'
import { teamErrorText } from '@/utils/teamFormat'
import TeamFormField from './TeamFormField.vue'

const props = defineProps<{ action: TeamAction }>()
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
  if (busy.value || verification.value === 'loading') return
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
</script>

<template>
  <BaseDialog show :show-close-button="!busy" :close-on-escape="!busy" :title="action.title" :width="anyFields ? 'normal' : 'narrow'" @close="emit('close')">
    <form :id="id" class="space-y-4" @submit.prevent="submit">
      <p v-if="action.message" class="text-sm leading-relaxed text-gray-600 dark:text-dark-300">{{ action.message }}</p>
      <div v-if="primary.length" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <TeamFormField v-for="field in primary" :key="field.id" v-model="form[field.id]" :field="field" :disabled="busy" />
      </div>
      <details v-if="advanced.length" class="group border-y border-gray-100 dark:border-dark-700">
        <summary class="flex cursor-pointer list-none items-center gap-1.5 rounded px-1 py-2.5 text-sm font-medium text-gray-600 outline-offset-2 dark:text-dark-200">
          <Icon name="chevronRight" size="xs" class="group-open:rotate-90" />{{ t('teams.ui.advanced') }}
        </summary>
        <div class="grid grid-cols-1 gap-3 pb-3 sm:grid-cols-2">
          <TeamFormField v-for="field in advanced" :key="field.id" v-model="form[field.id]" :field="field" :disabled="busy" />
        </div>
      </details>
      <div v-if="action.verify" :class="{ 'border-t border-gray-100 pt-4 dark:border-dark-700': primary.length && !advanced.length }">
        <p v-if="verification === 'loading'" class="text-sm text-gray-500" role="status">{{ t('common.loading') }}</p>
        <template v-else>
          <label v-if="verification === 'choice'" class="mb-3 block text-sm font-medium">
            {{ t('teams.ui.verification') }}
            <select v-model="selectedMethod" class="input mt-1.5" @change="switchMethod">
              <option value="password">{{ t('teams.ui.password') }}</option><option value="code">{{ t('teams.ui.totpCode') }}</option>
            </select>
          </label>
          <TeamFormField :key="factor.id" v-model="form[factor.id]" :field="factor" :disabled="busy" />
        </template>
      </div>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
    </form>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" :form="id" class="btn" :class="action.danger ? 'btn-danger' : 'btn-primary'" :disabled="busy || verification === 'loading'">
          {{ busy ? t('common.submitting') : action.submitLabel || t('common.confirm') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<style scoped>
summary::-webkit-details-marker { display: none; }
</style>
