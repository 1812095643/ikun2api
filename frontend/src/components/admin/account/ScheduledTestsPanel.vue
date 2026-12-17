<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { QuestionCircleOutlined } from '@ant-design/icons-vue'
import ConfirmDialog from '@/components/admin/account/AccountConfirmDialog.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'

const props = defineProps<{ accountId: number }>()
const { t } = useI18n()
const app = useAppStore()
const plans = ref<ScheduledTestPlan[]>([])
const loading = ref(false)
const loadFailed = ref(false)
const choices = ref<{ label: string; value: string }[]>([])
const loadingModels = ref(false)
const modelError = ref(false)
const busy = ref(false)
const deleting = ref<ScheduledTestPlan | null>(null)
const confirming = computed(() => !!deleting.value)
const results = ref<ScheduledTestResult[]>([])
const expanded = ref<number | null>(null)
const loadingResults = ref(false)
const resultError = ref(false)
let resultVersion = 0

type Draft = Pick<ScheduledTestPlan, 'model_id' | 'cron_expression' | 'max_results' | 'enabled' | 'auto_recover'>
const draft = ref<Draft | null>(null)
const editingId = ref<number | null>(null)
const editing = computed(() => !!draft.value)
const canSave = computed(() => !!draft.value?.model_id && !!draft.value.cron_expression.trim()
  && Number.isInteger(draft.value.max_results) && draft.value.max_results > 0)
const cronPresets = computed(() => [
  { cron: '*/30 * * * *', label: t('admin.accounts.planHalfHour') },
  { cron: '0 * * * *', label: t('admin.accounts.planHourly') },
  { cron: '0 0 * * *', label: t('admin.accounts.planDaily') },
])
const cronHelp = ['cronTooltipTitle', 'cronTooltipMeaning', 'cronTooltipExampleEvery30Min', 'cronTooltipExampleHourly', 'cronTooltipExampleDaily', 'cronTooltipExampleWeekly', 'cronTooltipRange']
const retentionHelp = ['maxResultsTooltipTitle', 'maxResultsTooltipMeaning', 'maxResultsTooltipBody', 'maxResultsTooltipExample', 'maxResultsTooltipRange']

async function loadPlans() {
  loading.value = true
  loadFailed.value = false
  try {
    plans.value = await adminAPI.scheduledTests.listByAccount(props.accountId)
    if (!plans.value.length) openEditor()
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function loadModels() {
  if (loadingModels.value) return
  loadingModels.value = true
  modelError.value = false
  try {
    const models = await adminAPI.accounts.getAvailableModels(props.accountId)
    choices.value = models.map(model => ({ value: model.id, label: model.display_name || model.id }))
    if (draft.value && !draft.value.model_id && choices.value.length === 1) draft.value.model_id = choices.value[0].value
  } catch {
    modelError.value = true
  } finally {
    loadingModels.value = false
  }
}

function openEditor(plan?: ScheduledTestPlan) {
  editingId.value = plan?.id ?? null
  draft.value = {
    model_id: plan?.model_id ?? (choices.value.length === 1 ? choices.value[0].value : ''),
    cron_expression: plan?.cron_expression ?? '',
    max_results: plan?.max_results ?? 100,
    enabled: plan?.enabled ?? true,
    auto_recover: plan?.auto_recover ?? false,
  }
  if (!choices.value.length) void loadModels()
}
function cancelEdit() {
  draft.value = null
  editingId.value = null
}
function reportError(err: unknown) {
  app.showError(extractApiErrorMessage(err, t('admin.scheduledTests.operationFailed')))
}
async function save() {
  if (!draft.value || !canSave.value || busy.value) return
  busy.value = true
  const data = { ...draft.value, cron_expression: draft.value.cron_expression.trim() }
  try {
    if (editingId.value != null) {
      const updated = await adminAPI.scheduledTests.update(editingId.value, data)
      plans.value = plans.value.map(item => item.id === updated.id ? updated : item)
      app.showSuccess(t('admin.scheduledTests.updateSuccess'))
    } else {
      const created = await adminAPI.scheduledTests.create({ ...data, account_id: props.accountId })
      plans.value.unshift(created)
      app.showSuccess(t('admin.scheduledTests.createSuccess'))
    }
    cancelEdit()
  } catch (err) {
    reportError(err)
  } finally {
    busy.value = false
  }
}
async function togglePlan(plan: ScheduledTestPlan) {
  if (busy.value) return
  busy.value = true
  try {
    const updated = await adminAPI.scheduledTests.update(plan.id, { enabled: !plan.enabled })
    plans.value = plans.value.map(item => item.id === plan.id ? updated : item)
    app.showSuccess(t('admin.scheduledTests.updateSuccess'))
  } catch (err) {
    reportError(err)
  } finally {
    busy.value = false
  }
}
async function deletePlan() {
  if (!deleting.value || busy.value) return
  busy.value = true
  const id = deleting.value.id
  try {
    await adminAPI.scheduledTests.delete(id)
    plans.value = plans.value.filter(item => item.id !== id)
    if (expanded.value === id) expanded.value = null
    app.showSuccess(t('admin.scheduledTests.deleteSuccess'))
  } catch (err) {
    reportError(err)
  } finally {
    deleting.value = null
    busy.value = false
  }
}
async function showResults(id: number | null) {
  const version = ++resultVersion
  expanded.value = id
  results.value = []
  if (id == null) return
  loadingResults.value = true
  resultError.value = false
  try {
    const items = await adminAPI.scheduledTests.listResults(id, 20)
    if (version === resultVersion) results.value = items
  } catch {
    if (version === resultVersion) resultError.value = true
  } finally {
    if (version === resultVersion) loadingResults.value = false
  }
}

onMounted(loadPlans)
defineExpose({ busy, confirming, editing, canSave, save, openEditor, cancelEdit, loading, loadFailed })
</script>

<template>
  <AntSpin v-if="loading" class="test-loading" />
  <AntAlert v-else-if="loadFailed" type="error" show-icon :message="t('admin.accounts.planLoadFailed')">
    <template #action><AntButton size="small" @click="loadPlans">{{ t('common.tryAgain') }}</AntButton></template>
  </AntAlert>
  <section v-else-if="draft" class="test-editor">
    <h3>{{ t(editingId == null ? 'admin.scheduledTests.addPlan' : 'admin.scheduledTests.editPlan') }}</h3>
    <div class="test-field">
      <label for="scheduled-model">{{ t('admin.accounts.testModel') }}</label>
      <AntSelect id="scheduled-model" :value="draft.model_id || undefined" :options="choices" :disabled="busy || loadingModels"
        :loading="loadingModels" :placeholder="t('admin.scheduledTests.model')" show-search option-filter-prop="label"
        @update:value="draft.model_id = String($event)" />
      <AntAlert v-if="!loadingModels && !choices.length" show-icon :type="modelError ? 'error' : 'warning'"
        :message="t(modelError ? 'admin.accounts.testModelsUnavailable' : 'admin.accounts.testModelsEmpty')">
        <template #action><AntButton size="small" type="link" @click="loadModels">{{ t('common.tryAgain') }}</AntButton></template>
      </AntAlert>
    </div>
    <div class="test-field">
      <span>{{ t('admin.scheduledTests.frequency') }}</span>
      <div class="test-presets">
        <AntButton v-for="preset in cronPresets" :key="preset.cron" :disabled="busy" :aria-pressed="draft.cron_expression === preset.cron"
          @click="draft.cron_expression = preset.cron">{{ preset.label }}</AntButton>
      </div>
      <div class="test-cron">
        <label for="scheduled-cron">{{ t('admin.scheduledTests.cronExpression') }}
          <AntTooltip placement="topLeft">
            <template #title><p v-for="key in cronHelp" :key="key">{{ t(`admin.scheduledTests.${key}`) }}</p></template>
            <QuestionCircleOutlined tabindex="0" />
          </AntTooltip>
        </label>
        <AntInput id="scheduled-cron" v-model:value="draft.cron_expression" :disabled="busy" placeholder="*/30 * * * *" />
      </div>
    </div>
    <div class="test-settings">
      <div class="test-setting">
        <div>
          <label for="scheduled-retention">{{ t('admin.scheduledTests.maxResults') }}
            <AntTooltip placement="topLeft">
              <template #title><p v-for="key in retentionHelp" :key="key">{{ t(`admin.scheduledTests.${key}`) }}</p></template>
              <QuestionCircleOutlined tabindex="0" />
            </AntTooltip>
          </label>
          <p>{{ t('admin.scheduledTests.retention') }}</p>
        </div>
        <AntInputNumber id="scheduled-retention" v-model:value="draft.max_results" :precision="0" :min="1" :disabled="busy" />
      </div>
      <div class="test-setting">
        <div>
          <label for="scheduled-recover">{{ t('admin.scheduledTests.autoRecover') }}</label>
          <p>{{ t('admin.scheduledTests.autoRecoverHelp') }}</p>
        </div>
        <AntSwitch id="scheduled-recover" v-model:checked="draft.auto_recover" :disabled="busy" />
      </div>
      <div class="test-setting">
        <label for="scheduled-enabled">{{ t('admin.scheduledTests.enabled') }}</label>
        <AntSwitch id="scheduled-enabled" v-model:checked="draft.enabled" :disabled="busy" />
      </div>
    </div>
  </section>
  <AntEmpty v-else-if="!plans.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.scheduledTests.noPlans')" />
  <section v-else class="test-plans">
    <h3>{{ t('admin.scheduledTests.planCount', { count: plans.length }) }}</h3>
    <article v-for="plan in plans" :key="plan.id" class="test-plan">
      <div class="plan-header">
        <div class="plan-identity">
          <strong>{{ plan.model_id }}</strong>
          <AntTag v-if="plan.auto_recover" color="success">{{ t('admin.scheduledTests.autoRecover') }}</AntTag>
        </div>
        <AntSwitch :checked="plan.enabled" :disabled="busy" :aria-label="`${plan.model_id} ${t('admin.scheduledTests.enabled')}`" @change="togglePlan(plan)" />
      </div>
      <div class="plan-timing">
        <div><span>{{ t('admin.scheduledTests.cronExpression') }}</span>{{ plan.cron_expression }}</div>
        <div><span>{{ t('admin.scheduledTests.lastRun') }}</span>{{ plan.last_run_at ? formatDateTime(plan.last_run_at) : '—' }}</div>
        <div><span>{{ t('admin.scheduledTests.nextRun') }}</span>{{ plan.next_run_at && plan.enabled ? formatDateTime(plan.next_run_at) : '—' }}</div>
      </div>
      <div class="plan-actions">
        <AntButton type="link" size="small" :aria-expanded="expanded === plan.id" @click="showResults(expanded === plan.id ? null : plan.id)">
          {{ t('admin.scheduledTests.results') }}
          <span class="plan-chevron" :class="{ open: expanded === plan.id }" />
        </AntButton>
        <AntButton type="link" size="small" :disabled="busy" @click="openEditor(plan)">{{ t('common.edit') }}</AntButton>
        <AntButton type="text" size="small" danger :disabled="busy" @click="deleting = plan">{{ t('common.delete') }}</AntButton>
      </div>
      <div v-if="expanded === plan.id" class="test-results">
        <AntSpin v-if="loadingResults" size="small" class="test-loading" />
        <AntAlert v-else-if="resultError" type="warning" show-icon :message="t('admin.scheduledTests.resultsUnavailable')">
          <template #action><AntButton size="small" @click="showResults(plan.id)">{{ t('common.tryAgain') }}</AntButton></template>
        </AntAlert>
        <AntEmpty v-else-if="!results.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" :description="t('admin.scheduledTests.noResults')" />
        <template v-else>
          <div v-for="result in results" :key="result.id" class="test-result">
            <div class="result-meta">
              <AntTag :color="result.status === 'success' ? 'success' : result.status === 'running' ? 'processing' : 'error'">
                {{ t(result.status === 'success' ? 'admin.scheduledTests.success' : result.status === 'running' ? 'admin.scheduledTests.running' : 'admin.scheduledTests.failed') }}
              </AntTag>
              <time>{{ formatDateTime(result.started_at) }}</time>
              <span v-if="result.latency_ms > 0">{{ result.latency_ms }} ms</span>
            </div>
            <details v-if="result.error_message || result.response_text">
              <summary>{{ t(result.error_message ? 'admin.scheduledTests.errorMessage' : 'admin.scheduledTests.responseText') }}</summary>
              <pre>{{ result.error_message || result.response_text }}</pre>
            </details>
          </div>
        </template>
      </div>
    </article>
  </section>
  <ConfirmDialog :show="!!deleting" :title="t('admin.scheduledTests.deletePlan')"
    :message="`${deleting?.model_id || ''} · ${deleting?.cron_expression || ''}\n${t('admin.scheduledTests.confirmDelete')}`"
    :confirm-text="t('common.delete')" danger @confirm="deletePlan" @cancel="deleting = null" />
</template>

<style scoped>
.test-loading { display: block; padding: 42px 0; }
.test-editor { display: grid; grid-template-columns: minmax(0, 1fr); gap: 24px; }
.test-editor h3, .test-plans h3 { margin: 0; font-size: 16px; font-weight: 550; }
.test-field { display: grid; gap: 10px; grid-template-columns: minmax(0, 1fr); font-weight: 500; }
.test-field :deep(.ant-select), .test-field :deep(.ant-input) { font-weight: 400; }
.test-presets { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
.test-presets .ant-btn { padding-block: 7px; padding-inline: 6px; }
.test-presets .ant-btn[aria-pressed=true] { color: var(--ikun-accent); border-color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 8%, var(--ikun-panel)); }
.test-cron { display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; gap: 16px; margin-top: 4px; }
.test-cron label, .test-setting label { display: inline-flex; align-items: center; gap: 6px; }
.test-editor .anticon { color: var(--ikun-muted); cursor: help; }
.test-setting, .plan-header, .plan-identity, .plan-actions, .result-meta { display: flex; align-items: center; gap: 12px; }
.test-setting, .plan-header { justify-content: space-between; }
.test-setting { border-top: 1px solid var(--ikun-line); padding-block: 18px; }
.test-setting p { color: var(--ikun-muted); font-size: 13px; margin: 4px 0 0; line-height: 1.6; }
.test-setting .ant-input-number { width: 120px; flex: none; }
.test-plan { padding-block: 20px; }
.test-plan + .test-plan { border-top: 1px solid var(--ikun-line); }
.plan-identity, .result-meta { flex-wrap: wrap; gap: 6px 12px; }
.plan-identity strong { font-weight: 550; }
.plan-timing { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 14px 0; font-variant-numeric: tabular-nums; }
.plan-timing span { display: block; margin-bottom: 3px; color: var(--ikun-muted); font-size: 13px; }
.plan-actions { gap: 8px; margin-inline: -5px; }
.plan-actions > :first-child { margin-inline-end: auto; }
.plan-chevron { width: 6px; height: 6px; border: solid currentColor; border-width: 0 1px 1px 0; transform: translateY(-1px) rotate(45deg); }
.plan-chevron.open { transform: translateY(1px) rotate(-135deg); }
.test-results { margin-top: 12px; padding: 2px 14px; background: var(--ikun-nav-hover); border-radius: 6px; }
.test-result { padding-block: 12px; }
.test-result + .test-result { border-top: 1px solid var(--ikun-line); }
.result-meta { font-size: 13px; font-variant-numeric: tabular-nums; }
.result-meta .ant-tag { margin: 0; }
.test-result summary { margin-top: 6px; cursor: pointer; color: var(--ikun-accent); }
.test-result pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 180px; overflow: auto; margin-top: 6px; font-size: 13px; }
@media (max-width: 540px) {
  .test-presets { gap: 6px; }
  .test-presets .ant-btn { padding-inline: 3px; }
  .test-cron { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  .test-setting .ant-input-number { width: 92px; }
  .plan-timing { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .plan-timing > :first-child { grid-column: 1 / -1; }
}
</style>
