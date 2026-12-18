<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntAutoComplete from 'ant-design-vue/es/auto-complete'
import AntButton from 'ant-design-vue/es/button'
import { CheckboxGroup as AntCheckboxGroup } from 'ant-design-vue/es/checkbox'
import AntForm, { FormItem as AntFormItem } from 'ant-design-vue/es/form'
import AntInput from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import { CloseOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { defaultWarmupRule, type WarmupAccount, type WarmupRule } from '@/api/accountWarmup'

const props = defineProps<{
  show: boolean
  rule: WarmupRule | null
  accounts: WarmupAccount[]
  timezone: string
  saving: boolean
  models: { id: string; display_name: string }[]
  groups: { id: number; name: string }[]
  initialAccountId?: number | null
}>()
const emit = defineEmits<{ close: []; save: [rule: WarmupRule] }>()
const form = reactive(defaultWarmupRule(props.timezone))
const target = ref('all')
const planText = ref('')
const targets = [{ value: 'all', label: '全部符合条件账号' }, { value: 'groups', label: '指定分组' }, { value: 'accounts', label: '指定账号' }]
const days = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'].map((label, value) => ({ label, value }))
const zones = ['Asia/Shanghai', 'Asia/Singapore', 'Asia/Tokyo', 'America/New_York', 'America/Los_Angeles', 'Europe/London', 'UTC'].map(value => ({ value }))
const accountOptions = computed(() => props.accounts.map(account => ({ value: account.id, label: `${account.name} · #${account.id}` })))
const groupOptions = computed(() => [...new Set(props.accounts.flatMap(account => account.group_ids || []))].map(id => ({ value: id, label: props.groups.find(group => group.id === id)?.name || `分组 #${id}` })))
const plans = computed(() => planText.value.split(/[,，]/).map(value => value.trim().toLowerCase()).filter(Boolean))
const matched = computed(() => props.accounts.filter(account =>
  (!form.config.account_ids.length || form.config.account_ids.includes(account.id)) &&
  (!form.config.group_ids.length || account.group_ids?.some(id => form.config.group_ids.includes(id))) &&
  !form.config.exclude_ids.includes(account.id) &&
  (!form.config.search || account.name.toLowerCase().includes(form.config.search.trim().toLowerCase())) &&
  (!plans.value.length || plans.value.includes((account.plan || '').toLowerCase())),
))
const numericValid = computed(() => [
  [form.config.count, 1, 5], [form.config.message_gap, 5, 300], [form.config.account_gap, 5, 3600],
  [form.config.timeout, 5, 120], [form.config.daily_max, 1, 20], [form.config.idle_minutes, 0, 1440],
].every(([value, min, max]) => Number.isInteger(value) && value >= min && value <= max))
const valid = computed(() => Number.isInteger(form.priority) && plans.value.length <= 20 && !!form.name.trim() && !!form.config.timezone.trim() && form.config.model.startsWith('claude-') &&
  form.config.days.length > 0 && form.config.windows.length > 0 && numericValid.value &&
  form.config.windows.every(window => window.start && window.end && window.start !== window.end && Number.isInteger(window.rounds) && window.rounds >= 1 && window.rounds <= 6) &&
  (target.value !== 'accounts' || form.config.account_ids.length > 0) && (target.value !== 'groups' || form.config.group_ids.length > 0))
watch(() => props.show, show => {
  if (!show) return
  const rule = JSON.parse(JSON.stringify(props.rule || defaultWarmupRule(props.timezone))) as WarmupRule
  rule.config.account_ids ??= []
  rule.config.group_ids ??= []
  rule.config.exclude_ids ??= []
  rule.config.plans ??= []
  Object.assign(form, rule)
  if (props.initialAccountId) form.config.account_ids = [props.initialAccountId]
  target.value = form.config.account_ids.length ? 'accounts' : form.config.group_ids.length ? 'groups' : 'all'
  planText.value = form.config.plans.join(', ')
}, { immediate: true })
function setTarget(value: unknown) {
  target.value = String(value)
  form.config.account_ids = []
  form.config.group_ids = []
}
function submit() {
  if (!valid.value || props.saving) return
  form.name = form.name.trim()
  form.config.search = form.config.search.trim()
  form.config.timezone = form.config.timezone.trim()
  form.config.plans = planText.value.split(/[,，]/).map(value => value.trim()).filter(Boolean)
  emit('save', JSON.parse(JSON.stringify(form)))
}
</script>

<template>
  <AccountDrawer :show="show" :title="rule?.id ? '编辑热身规则' : '新建热身规则'" width="wide" nested :busy="saving" @close="emit('close')">
    <AntForm layout="vertical" class="warmup-editor" :disabled="saving" @finish="submit">
      <section>
        <h3>规则与账号范围</h3>
        <div class="warmup-fields">
          <AntFormItem label="规则名称" required><AntInput v-model:value="form.name" :maxlength="80" placeholder="例如：工作日凌晨热身" /></AntFormItem>
          <AntFormItem label="优先级" help="数字越大越优先，同账号只采用一条规则。"><AntInputNumber v-model:value="form.priority" :precision="0" /></AntFormItem>
        </div>
        <AntFormItem v-if="!initialAccountId" label="应用范围"><AntSegmented :value="target" :options="targets" @change="setTarget" /></AntFormItem>
        <AntFormItem v-if="target === 'accounts'" label="选择账号" required><AntSelect v-model:value="form.config.account_ids" :disabled="!!initialAccountId || saving" mode="multiple" :options="accountOptions" show-search option-filter-prop="label" placeholder="搜索名称或 ID，可多选" /></AntFormItem>
        <AntFormItem v-if="target === 'groups' || form.config.group_ids.length" label="选择分组" required><AntSelect v-model:value="form.config.group_ids" mode="multiple" :options="groupOptions" show-search option-filter-prop="label" placeholder="选择分组，可多选" /></AntFormItem>
        <div class="warmup-fields">
          <AntFormItem label="账号名称包含"><AntInput v-model:value="form.config.search" allow-clear placeholder="留空不限" /></AntFormItem>
          <AntFormItem label="套餐筛选"><AntInput v-model:value="planText" allow-clear placeholder="如 pro, max；留空不限" /></AntFormItem>
        </div>
        <AntFormItem v-if="form.config.exclude_ids.length" label="排除账号"><AntSelect v-model:value="form.config.exclude_ids" mode="multiple" :options="accountOptions" show-search option-filter-prop="label" /></AntFormItem>
        <p class="warmup-hint">仅支持 Claude OAuth 主账号。停用、429 或额度查询异常的账号会自动跳过。</p>
      </section>
      <section>
        <h3>执行时间</h3>
        <div class="warmup-fields">
          <AntFormItem label="执行时区" required><AntAutoComplete v-model:value="form.config.timezone" :options="zones" /></AntFormItem>
          <AntFormItem label="仅执行于"><AntInput v-model:value="form.config.date" type="date" /></AntFormItem>
        </div>
        <AntFormItem label="执行星期" required><AntCheckboxGroup v-model:value="form.config.days" :options="days" /></AntFormItem>
        <div class="warmup-window-labels"><span>开始时间</span><span>结束时间</span><span>轮数</span><span /></div>
        <div v-for="(window, index) in form.config.windows" :key="index" class="warmup-window">
          <AntInput v-model:value="window.start" type="time" :aria-label="`时段 ${index + 1} 开始时间`" />
          <AntInput v-model:value="window.end" type="time" :aria-label="`时段 ${index + 1} 结束时间`" />
          <AntInputNumber v-model:value="window.rounds" :min="1" :max="6" :precision="0" :aria-label="`时段 ${index + 1} 轮数`" />
          <AntButton type="text" danger :disabled="form.config.windows.length === 1 || saving" :aria-label="`移除时段 ${index + 1}`" @click="form.config.windows.splice(index, 1)"><template #icon><CloseOutlined /></template></AntButton>
        </div>
        <AntButton type="dashed" :disabled="form.config.windows.length >= 8 || saving" @click="form.config.windows.push({ start: '06:30', end: '07:30', rounds: 1 })"><template #icon><PlusOutlined /></template>添加时段</AntButton>
        <p class="warmup-hint">结束早于开始表示跨午夜。多轮均匀分布在时段内，错过的轮次不集中补跑。</p>
      </section>
      <section>
        <h3>请求与保护</h3>
        <AntFormItem label="模型" required><AntSelect :value="form.config.model || undefined" @update:value="form.config.model = String($event)" :options="models.map(model => ({ value: model.id, label: `${model.display_name} · ${model.id}` }))" show-search option-filter-prop="label" placeholder="选择 Claude 模型" /></AntFormItem>
        <div class="warmup-fields">
          <AntFormItem label="每轮请求次数"><AntInputNumber v-model:value="form.config.count" :min="1" :max="5" :precision="0" addon-after="次" /></AntFormItem>
          <AntFormItem label="消息间隔"><AntInputNumber v-model:value="form.config.message_gap" :min="5" :max="300" :precision="0" addon-after="秒" /></AntFormItem>
          <AntFormItem label="账号间隔"><AntInputNumber v-model:value="form.config.account_gap" :min="5" :max="3600" :precision="0" addon-after="秒" /></AntFormItem>
          <AntFormItem label="单次超时"><AntInputNumber v-model:value="form.config.timeout" :min="5" :max="120" :precision="0" addon-after="秒" /></AntFormItem>
          <AntFormItem label="每账号每日请求上限"><AntInputNumber v-model:value="form.config.daily_max" :min="1" :max="20" :precision="0" addon-after="次" /></AntFormItem>
          <AntFormItem label="最近使用后避让"><AntInputNumber v-model:value="form.config.idle_minutes" :min="0" :max="1440" :precision="0" addon-after="分钟" /></AntFormItem>
        </div>
        <div class="warmup-switch-row"><label for="warmup-skip-active">已有活跃五小时窗口时跳过</label><AntSwitch id="warmup-skip-active" v-model:checked="form.config.skip_active" /></div>
        <div v-if="form.id" class="warmup-switch-row"><label for="warmup-rule-enabled">启用此规则</label><AntSwitch id="warmup-rule-enabled" v-model:checked="form.enabled" /></div>
        <AntAlert type="info" show-icon :message="`匹配约 ${matched.length} 个账号，每轮最多 ${matched.length * form.config.count} 条请求`" description="执行前会主动查询额度。热身消耗账号额度，实际用量单独记录，正常业务优先。" />
      </section>
    </AntForm>
    <template #footer><AntButton :disabled="saving" @click="emit('close')">取消</AntButton><AntButton type="primary" :disabled="!valid" :loading="saving" @click="submit">{{ form.id ? '保存规则' : '保存为暂停规则' }}</AntButton></template>
  </AccountDrawer>
</template>

<style scoped>
.warmup-editor section + section { border-top: 1px solid var(--ikun-line); padding-top: 22px; margin-top: 22px; }
.warmup-editor h3 { font-size: 15px; margin: 0 0 18px; font-weight: 500; }
.warmup-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 18px; }
.warmup-editor :deep(.ant-form-item) { margin-bottom: 18px; }
.warmup-editor :deep(.ant-input-number), .warmup-editor :deep(.ant-input-number-group-wrapper), .warmup-editor :deep(.ant-select), .warmup-editor :deep(.ant-select-selector), .warmup-editor :deep(.ant-auto-complete) { width: 100%; }
.warmup-editor :deep(.ant-checkbox-group) { display: flex; flex-wrap: wrap; gap: 8px 16px; }
.warmup-window, .warmup-window-labels { display: grid; align-items: center; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(70px, .6fr) 32px; gap: 12px; margin-bottom: 10px; }
.warmup-window-labels { color: var(--ikun-muted); font-size: 13px; }
.warmup-hint { margin-top: 12px; color: var(--ikun-muted); font-size: 13px; line-height: 1.6; }
.warmup-switch-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 8px 0 18px; }
@media (max-width: 580px) {
  .warmup-fields { grid-template-columns: minmax(0, 1fr); }
  .warmup-editor :deep(.ant-segmented-item-label) { padding-inline: 6px; white-space: normal; height: auto; }
  .warmup-window :deep(.ant-input) { padding-inline: 4px; min-width: 0; }
  .warmup-window, .warmup-window-labels { gap: 6px; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 70px 28px; }
}
</style>
