<script setup lang="ts">
import { computed, ref, shallowRef, toRef, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntEmpty from 'ant-design-vue/es/empty'
import AntInput from 'ant-design-vue/es/input'
import AntModal from 'ant-design-vue/es/modal'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import { DeleteOutlined, EditOutlined, EyeOutlined, PlusOutlined, ReloadOutlined, StopOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import AntPagination from 'ant-design-vue/es/pagination'
import { useMediaQuery } from '@vueuse/core'
import WarmupRuleDialog from './WarmupRuleDialog.vue'
import WarmupRunTable from './WarmupRunTable.vue'
import { useAccountWarmup } from '@/composables/useAccountWarmup'
import { accountWarmupAPI, type WarmupPreview, type WarmupRule } from '@/api/accountWarmup'
import { newBusinessOperationKey } from '@/utils/business'
import { formatDateTime } from '@/utils/format'

const props = withDefaults(defineProps<{ show: boolean; accountId?: number | null; embedded?: boolean }>(), { accountId: null })
const emit = defineEmits<{ close: [] }>()
const compact = useMediaQuery('(max-width: 640px)')
const tab = ref('rules')
const { state, runs, selected, page, pageSize, total, loading, loadingRuns, busy, error, runsError, load, loadRuns, action, save } =
  useAccountWarmup(toRef(props, 'accountId'), tab)
function refresh() {
  if (tab.value === 'runs') void loadRuns()
  else void load()
}
const editing = ref(false)
const draft = shallowRef<WarmupRule | null>(null)
const search = ref('')
const mode = ref('inherit')
const overrideRule = ref<number>()
const preview = shallowRef<WarmupPreview | null>(null)
const previewRule = shallowRef<WarmupRule | null>(null)
const deleteRule = shallowRef<WarmupRule | null>(null)
const runDetailOpen = ref(false)
const confirming = computed(() => editing.value || !!preview.value || !!deleteRule.value || runDetailOpen.value)
let requestID = ''
const currentAccount = computed(() => state.value.accounts.find(account => account.id === props.accountId))
const filteredAccounts = computed(() => state.value.accounts.filter(account =>
  (!props.accountId || account.id === props.accountId) && `${account.name} ${account.id}`.toLowerCase().includes(search.value.trim().toLowerCase()),
))
const canApplyOverride = computed(() => {
  if (loading.value || busy.value || error.value || !selected.value.length || selected.value.length > 500) return false
  if (mode.value === 'rule' && !state.value.rules.some(rule => rule.id === overrideRule.value)) return false
  if (!props.accountId) return true
  const account = currentAccount.value
  return !!account && (mode.value !== (account.override?.mode || 'inherit') ||
    (mode.value === 'rule' && overrideRule.value !== account.override?.rule_id))
})
const overrideOptions = computed(() => state.value.rules.map(rule => ({
  value: rule.id, label: rule.enabled ? rule.name : `${rule.name}（已暂停）`,
})))
// 单账号入口只维护该账号独享的规则。全局或被其他账号指定的规则仍在全局管理。
const visibleRules = computed(() => {
  if (!props.accountId) return state.value.rules
  if (!currentAccount.value) return []
  const shared = new Set(state.value.accounts
    .filter(item => item.id !== props.accountId && item.override?.mode === 'rule')
    .map(item => item.override.rule_id))
  return state.value.rules.filter(rule => !shared.has(rule.id) &&
    rule.config.account_ids?.length === 1 && rule.config.account_ids[0] === props.accountId)
})
const tabs = computed(() => [
  ...(props.accountId ? [
    { label: '账号策略', value: 'accounts' }, { label: '专属规则', value: 'rules' },
  ] : [
    { label: '热身规则', value: 'rules' }, { label: '账号策略', value: 'accounts' },
  ]),
  { label: '执行记录', value: 'runs' },
])
const accountColumns = [
  { key: 'name', label: '账号', width: 210 }, { key: 'status', label: '当前状态', width: 130 },
  { key: 'rule_name', label: '生效规则', width: 170 }, { key: 'override', label: '账号策略', width: 115 },
  { key: 'window_end', label: '已记录窗口', width: 170 },
]
const ruleColumns = [
  { key: 'name', label: '规则', width: 190 }, { key: 'schedule', label: '执行时间', width: 180 },
  { key: 'requests', label: '请求设置', width: 200 }, { key: 'enabled', label: '启用', width: 64 },
  { key: 'actions', label: '操作', width: 156 },
]
watch(() => [props.show, props.accountId] as const, ([show, accountId]) => {
  if (!show) return
  tab.value = accountId ? 'accounts' : 'rules'
  selected.value = accountId ? [accountId] : []
  mode.value = 'inherit'
  overrideRule.value = undefined
  search.value = ''
}, { immediate: true })
watch(currentAccount, account => {
  if (props.accountId) selected.value = account ? [account.id] : []
  mode.value = account?.override?.mode || 'inherit'
  overrideRule.value = account?.override?.rule_id ?? undefined
}, { immediate: true })
function edit(rule?: WarmupRule) {
  draft.value = rule ?? null
  editing.value = true
}
async function onSave(rule: WarmupRule) {
  if (await save(rule)) {
    editing.value = false
    draft.value = null
    tab.value = 'rules'
  }
}
async function showPreview(rule: WarmupRule) {
  await action(async () => {
    const result = await accountWarmupAPI.preview(rule.id)
    requestID = newBusinessOperationKey()
    previewRule.value = rule
    preview.value = result
  }, '', false)
}
async function run() {
  if (!previewRule.value || !canRun.value) return
  const id = previewRule.value.id
  if (await action(async () => {
    const result = await accountWarmupAPI.run(id, requestID)
    if (!result.queued) throw new Error('没有新增热身任务，请检查生效规则或已有队列。')
  }, '已加入串行热身队列', false)) {
    page.value = 1
    preview.value = null
    tab.value = 'runs'
  }
}
async function stopRound() {
  if (await action(accountWarmupAPI.cancel, '已取消热身队列', false) && tab.value === 'runs') await loadRuns()
}
async function applyOverride() {
  if (!canApplyOverride.value) return
  if (await action(() => accountWarmupAPI.overrides(selected.value.map(Number), mode.value, mode.value === 'rule' ? overrideRule.value ?? null : null))) {
    selected.value = props.accountId ? [props.accountId] : []
  }
}
async function remove() {
  if (deleteRule.value && await action(() => accountWarmupAPI.delete(deleteRule.value!.id), '规则已删除')) deleteRule.value = null
}
const canRun = computed(() => state.value.settings.enabled && previewRule.value?.enabled &&
  !!preview.value?.accounts.length && (!props.accountId || preview.value.accounts.every(account => account.id === props.accountId)))
const time = (value: string | null) => value ? formatDateTime(value) : '—'
defineExpose({ busy, confirming })
</script>

<template>
  <AccountDrawer :embedded="embedded" :show="show" title="自动热身" width="extra-wide" :busy="busy" :blocked="confirming" @close="emit('close')">
    <div class="warmup-panel">
      <div class="warmup-toolbar">
        <AntSegmented v-model:value="tab" :options="tabs" :disabled="busy || confirming" />
        <div class="warmup-toolbar-actions">
          <template v-if="!accountId"><label for="warmup-global-enabled">全局热身</label><AntSwitch id="warmup-global-enabled" :checked="state.settings.enabled" :disabled="loading || busy || !!error" @change="action(() => accountWarmupAPI.settings(Boolean($event)))" /></template>
          <AntTag v-else :color="state.settings.enabled ? 'success' : 'default'">{{ state.settings.enabled ? '全局已启用' : '全局未启用' }}</AntTag>
          <AntButton :loading="loading || loadingRuns" :disabled="busy" @click="refresh"><template #icon><ReloadOutlined /></template>刷新</AntButton>
          <AntButton v-if="!accountId" :disabled="busy || loading || !!error" @click="stopRound"><template #icon><StopOutlined /></template>停止本轮</AntButton>
          <AntButton v-if="accountId ? currentAccount && tab !== 'runs' : tab === 'rules'" type="primary" :disabled="loading || busy || !!error" @click="edit()"><template #icon><PlusOutlined /></template>{{ accountId ? '新建账号规则' : '新建规则' }}</AntButton>
        </div>
      </div>
      <p v-if="tab === 'rules'" class="warmup-caption">
        {{ accountId ? '这里只显示当前账号独享的规则。共享规则请在「全部账号」中管理。' : '仅限 Claude OAuth 主账号。执行前查询额度，遇到 429 或任一窗口用量超过 99% 时跳过，正常业务优先。' }}
      </p>
      <AntAlert v-if="tab === 'runs' ? runsError : error" type="error" show-icon :message="tab === 'runs' ? runsError : error" />
      <template v-if="tab === 'accounts' && accountId && currentAccount">
        <div class="warmup-policy-summary">
          <div><span>当前生效规则</span><p>{{ currentAccount.rule_name || '未匹配规则' }}</p></div>
          <div><span>账号状态</span><p>{{ currentAccount.rate_limited ? '429 限流，跳过' : currentAccount.status === 'active' && currentAccount.schedulable ? '可用' : '不可用，跳过' }}</p></div>
          <div><span>已记录窗口结束时间</span><p>{{ time(currentAccount.window_end) }}</p></div>
        </div>
      </template>
      <div v-if="tab === 'accounts'" class="warmup-account-toolbar">
        <AntInput v-if="!accountId" v-model:value="search" class="warmup-search" allow-clear placeholder="搜索账号或 ID" aria-label="搜索账号" />
        <span v-if="!accountId" class="warmup-result-count">{{ selected.length ? `已选 ${selected.length} 个账号` : `${filteredAccounts.length} 个账号` }}</span>
        <AntButton v-if="!accountId && selected.length" type="link" size="small" :disabled="busy" @click="selected = []">取消选择</AntButton>
        <template v-if="selected.length && (!accountId || currentAccount)">
          <span v-if="accountId">热身策略</span>
          <AntSelect v-model:value="mode" class="warmup-mode" :disabled="busy" aria-label="热身策略" :options="[{ value: 'inherit', label: '继承规则' }, { value: 'disabled', label: '排除热身' }, { value: 'rule', label: '指定规则' }]" />
          <AntSelect v-if="mode === 'rule'" v-model:value="overrideRule" class="warmup-rule-select" :disabled="busy" :options="overrideOptions" placeholder="选择规则" aria-label="指定热身规则" />
          <AntButton v-if="!accountId" type="primary" :loading="busy" :disabled="!canApplyOverride" @click="applyOverride">应用到 {{ selected.length }} 个账号</AntButton>
        </template>
        <span v-if="selected.length > 500" class="warmup-warning">每次最多修改 500 个账号</span>
      </div>
      <DataTable v-if="tab === 'rules'" :columns="ruleColumns" :data="visibleRules" :loading="loading" row-key="id" :expandable-actions="false" fluid>
        <template #cell-name="{ row }"><span>{{ row.name }}</span><p class="warmup-secondary">优先级 {{ row.priority }} · {{ row.config.account_ids?.length ? '指定账号' : row.config.group_ids?.length ? '指定分组' : '全局筛选' }}</p></template>
        <template #cell-schedule="{ row }"><div v-for="(window, index) in row.config.windows" :key="index" class="warmup-no-wrap">{{ window.start }}–{{ window.end }} · {{ window.rounds }} 轮</div><p class="warmup-secondary">{{ row.config.timezone }}{{ row.config.date ? ' · ' + row.config.date : '' }}</p></template>
        <template #cell-requests="{ row }"><span>{{ row.config.model }}</span><p class="warmup-secondary">每轮 {{ row.config.count }} 条 · 间隔 {{ row.config.message_gap }} 秒</p></template>
        <template #cell-enabled="{ row }"><AntSwitch :checked="row.enabled" :disabled="busy || loading" :aria-label="`${row.name} 启用`" @change="action(() => accountWarmupAPI.save({ ...row, enabled: Boolean($event) }))" /></template>
        <template #cell-actions="{ row }"><div class="warmup-row-actions">
          <AntButton size="small" type="link" :disabled="busy" @click="edit(row)"><EditOutlined /><span>编辑</span></AntButton>
          <AntButton size="small" type="text" :disabled="busy" @click="showPreview(row)"><EyeOutlined /><span>预览</span></AntButton>
          <AntButton size="small" type="text" danger :disabled="busy" @click="deleteRule = row"><DeleteOutlined /><span>删除</span></AntButton>
        </div></template>
        <template #empty><AntEmpty description="还没有热身规则" /></template>
      </DataTable>
      <template v-else-if="accountId && tab === 'accounts'">
        <AntEmpty v-if="!currentAccount && !loading && !error" description="此账号不在热身支持范围内" />
        <p v-else-if="currentAccount" class="warmup-caption">{{ mode === 'rule' ? '仅使用指定规则。规则暂停时不执行热身。' : mode === 'disabled' ? '此账号将不参与任何热身任务。' : '按账号、分组和套餐筛选条件匹配，采用优先级最高的启用规则。' }}</p>
      </template>
      <DataTable v-else-if="tab === 'accounts'" v-model:selected-keys="selected" :columns="accountColumns" :data="filteredAccounts" :loading="loading" row-key="id" selectable fluid>
        <template #cell-name="{ row }"><span>{{ row.name }}</span><p class="warmup-secondary">#{{ row.id }} · {{ row.plan || '未知套餐' }}</p></template>
        <template #cell-status="{ row }"><span :class="row.rate_limited ? 'warmup-warning' : ''">{{ row.rate_limited ? '429 限流，跳过' : row.status === 'active' && row.schedulable ? '可用' : '不可用，跳过' }}</span></template>
        <template #cell-rule_name="{ row }">{{ row.rule_name || '未匹配规则' }}</template>
        <template #cell-override="{ row }">{{ row.override?.mode === 'disabled' ? '已排除' : row.override?.mode === 'rule' ? '单独指定' : '继承规则' }}</template>
        <template #cell-window_end="{ row }"><span>{{ time(row.window_end) }}</span></template>
        <template #empty><AntEmpty description="没有符合条件的账号" /></template>
      </DataTable>
      <WarmupRunTable v-else :items="runs" :loading="loadingRuns" @detail-change="runDetailOpen = $event" />
      <div v-if="tab === 'runs' && total" class="warmup-records-page">
        <span class="warmup-count">共 {{ total }} 条</span>
        <AntPagination v-model:current="page" v-model:page-size="pageSize" :total="total" size="small" :disabled="loadingRuns || busy"
          :page-size-options="['10', '20', '50', '100']" :show-size-changer="!compact" :simple="compact" show-less-items />
      </div>
      <div v-else-if="tab === 'rules' && visibleRules.length" class="warmup-count">共 {{ visibleRules.length }} 条规则</div>
    </div>
    <WarmupRuleDialog v-if="editing" :show="editing" :rule="draft" :initial-account-id="accountId" :accounts="state.accounts" :timezone="state.timezone" :saving="busy" :models="state.models" :groups="state.groups" @close="editing = false; draft = null" @save="onSave" />
    <AccountDrawer :show="!!preview" title="热身执行预览" width="wide" nested :busy="busy" @close="preview = null">
      <div v-if="preview" class="warmup-preview">
        <h3>{{ previewRule?.name }}</h3>
        <AntAlert type="warning" show-icon :message="`匹配 ${preview.accounts.length} 个账号，最多 ${preview.max_requests} 次请求`" description="立即执行会发出真实请求并消耗账号额度，仍遵守总开关、账号策略及每日上限。" />
        <p>{{ preview.quota_check }}</p>
        <h4>匹配账号</h4>
        <div class="warmup-preview-accounts"><div v-for="account in preview.accounts" :key="account.id"><span>{{ account.name }}</span><AntTag v-if="account.rate_limited || !account.schedulable" color="warning">执行时跳过</AntTag></div><AntEmpty v-if="!preview.accounts.length" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" description="没有匹配的账号" /></div>
        <h4>接下来计划时间</h4>
        <div><p v-for="stamp in preview.next" :key="stamp">{{ time(stamp) }}</p><p v-if="!preview.next.length" class="warmup-secondary">未来 8 天无执行计划。</p></div>
      </div>
      <template #footer><AntButton :disabled="busy" @click="preview = null">关闭</AntButton><AntButton type="primary" :loading="busy" :disabled="!canRun" @click="run">确认立即执行</AntButton></template>
    </AccountDrawer>
    <AntModal :open="!!deleteRule" title="删除热身规则" :confirm-loading="busy" :closable="!busy" :keyboard="!busy" :mask-closable="false" :cancel-button-props="{ disabled: busy }" :ok-button-props="{ danger: true }" ok-text="确认删除" cancel-text="取消" @cancel="deleteRule = null" @ok="remove"><p>确认删除 {{ deleteRule?.name }}？待执行任务将取消，已有记录保留。</p></AntModal>
    <template #footer>
      <AntButton :disabled="busy || confirming" @click="emit('close')">关闭</AntButton>
      <AntButton v-if="accountId && tab === 'accounts' && currentAccount" type="primary" :loading="busy" :disabled="!canApplyOverride" @click="applyOverride">保存账号策略</AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.warmup-panel { display: flex; min-width: 0; flex-direction: column; gap: 14px; }
.warmup-caption { font-size: 13px; color: var(--ikun-muted); line-height: 1.6; }
.warmup-policy-summary { display: grid; grid-template-columns: 1.35fr 1fr 1fr; gap: 16px; padding-block: 12px 20px; border-bottom: 1px solid var(--ikun-line); }
.warmup-policy-summary span { font-size: 13px; color: var(--ikun-muted); }
.warmup-policy-summary p { margin-top: 6px; font-size: 15px; }
.warmup-toolbar, .warmup-toolbar-actions, .warmup-account-toolbar, .warmup-row-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.warmup-toolbar { justify-content: space-between; gap: 14px; }
.warmup-toolbar-actions { margin-inline-start: auto; }
.warmup-account-toolbar { min-height: 40px; }
.warmup-search { width: min(280px, 100%); flex: 1 1 160px; max-width: 280px; }
.warmup-mode { width: 148px; }
.warmup-rule-select { width: 200px; }
.warmup-result-count, .warmup-secondary, .warmup-count { color: var(--ikun-muted); font-size: 13px; }
.warmup-secondary { margin-top: 5px; line-height: 1.5; }
.warmup-warning { color: #d97706; }
.warmup-no-wrap { white-space: nowrap; }
.warmup-row-actions { flex-wrap: nowrap; gap: 2px; }
.warmup-row-actions .ant-btn { flex-direction: column; gap: 2px; min-width: 40px; padding: 4px; font-size: 13px; line-height: 18px; }
.warmup-row-actions .ant-btn :deep(.anticon) { font-size: 16px; margin: 0; }
.warmup-count { padding-block: 4px; }
.warmup-records-page { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
.warmup-panel :deep(.table-wrapper) { flex: none; max-height: max(220px, calc(100dvh - 365px)); }
.warmup-panel :deep(.ant-table-cell-fix-right) { white-space: nowrap; }
.warmup-panel :deep(.ant-btn-link), .warmup-panel :deep(.ant-btn-text) { border-color: transparent; box-shadow: none; }
.warmup-preview { display: grid; gap: 18px; }
.warmup-preview h3, .warmup-preview h4 { margin: 0; font-size: 15px; font-weight: 500; }
.warmup-preview-accounts > div { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 10px 0; border-bottom: 1px solid var(--ikun-line); }
@media (max-width: 720px) {
  .warmup-policy-summary { grid-template-columns: 1fr 1fr; }
  .warmup-policy-summary > :first-child { grid-column: 1 / -1; }
  .warmup-toolbar { align-items: flex-start; flex-direction: column; }
  .warmup-toolbar-actions { margin-inline-start: 0; }
  .warmup-search { flex: 1; }
}
</style>
