<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput, { InputPassword } from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntTabs, { TabPane } from 'ant-design-vue/es/tabs'
import { ClearOutlined, CopyOutlined, DeleteOutlined, DownloadOutlined, KeyOutlined, ReloadOutlined, SearchOutlined, SettingOutlined, ThunderboltOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import AccountVaultPanel from '@/components/admin/account-vault/AccountVaultPanel.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import UsagePagination from '@/components/usage/UsagePagination.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import '@/styles/vault-page.css'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useStepUp } from '@/composables/useStepUp'
import ReloginAccounts from '@/components/workspace/relogin/ReloginAccounts.vue'
import ReloginHistory from '@/components/workspace/relogin/ReloginHistory.vue'
import ReloginImported from '@/components/workspace/relogin/ReloginImported.vue'
import ReloginSettingsForm from '@/components/workspace/relogin/ReloginSettingsForm.vue'
import ReloginSecretDialog from '@/components/workspace/relogin/ReloginSecretDialog.vue'
import { deleteAccount } from '@/api/admin/accounts'
import ReloginAuthorizationForm from '@/components/workspace/relogin/ReloginAuthorizationForm.vue'
import { useRelogin } from '@/composables/workspace/useRelogin'
import {
  reloginAPI, runLabels,
  type InvalidImported,
  type LoginRun,
  type LoginSecret,
  type ReloginAccount,
  type ReloginSettings
} from '@/api/relogin'
import { workspaceError, formatTime } from '@/api/workspace'
const props = defineProps<{ initialTab?: string }>()
const emit = defineEmits<{ change: [tab: string] }>()
function normalizeTab(tab: string) { return ['accounts', 'imported', 'history'].includes(tab) ? tab : 'vault' }
const {
  tab,
  accounts,
  imported,
  history,
  settings,
  options,
  loading,
  usageRefreshToken,
  busy,
  error,
  notice,
  search,
  status,
  importedQuery,
  importedPage,
  activeRuns,
  visibleAccounts,
  refresh,
  loadOptions,
  act
} = useRelogin(normalizeTab(props.initialTab || 'vault'))
const dialog = ref(''),
  loginAccount = ref<ReloginAccount | null>(null),
  selected = ref<string[]>([]),
  refreshToken = ref(''),
  invalid = ref<InvalidImported | null>(null),
  challenge = ref<LoginRun | null>(null),
  verifyCode = ref(''),
  phoneNumber = ref('')
const sourceOptions = [{ value: 'vault', label: '多平台资料' }, { value: 'imported', label: 'GPT 重登资料' }]
const vaultActive = computed(() => tab.value === 'vault' || tab.value === 'imported')
const source = ref(tab.value === 'imported' ? 'imported' : 'vault')
const unresolved = computed(() => accounts.value.filter(a => a.status === 'error').length)
const accountStates = computed(() => [
  { value: 'error', label: `需要处理 (${unresolved.value})` }, { value: 'active', label: '正常' }, { value: 'inactive', label: '已暂停' }
])
const historyStates = Object.entries(runLabels).map(([value,label]) => ({ value, label }))
const historySearch = ref(''), historyStatus = ref('')
const filteredRuns = computed(() => history.value.filter(run => (!historyStatus.value || historyStatus.value === run.status) &&
  (!historySearch.value.trim() || `${run.email} #${run.id}`.toLowerCase().includes(historySearch.value.trim().toLowerCase()))))
const page = ref(1), pageSize = ref(getPersistedPageSize())
const total = computed(() => tab.value === 'accounts' ? visibleAccounts.value.length : filteredRuns.value.length)
const startRow = computed(() => (page.value - 1) * pageSize.value)
watch([search, status, historySearch, historyStatus, pageSize], () => { page.value = 1 })
watch(total, value => { page.value = Math.max(1, Math.min(page.value, Math.ceil(value / pageSize.value))) })
watch(importedQuery, () => { selected.value = [] })
watch(() => props.initialTab, value => { if (value) tab.value = normalizeTab(value) })
watch(tab, value => {
  if (vaultActive.value) source.value = value
  selected.value = []
  page.value = 1
  emit('change', value)
})
function showHistory(email = '') {
  historySearch.value = email
  historyStatus.value = ''
  tab.value = 'history'
}
function changeTab(value: string) {
  error.value = notice.value = ''
  tab.value = value === 'vault' ? source.value : value
}
async function openSettings() {
  if (await loadOptions()) dialog.value = 'settings'
}
async function recoverAccounts() {
  let count = 0
  if (await act(async () => { count = (await reloginAPI.auto()).queued }, '已检查符合条件的账号。')) {
    notice.value = `已提交 ${count} 个符合条件的重登任务。`
  }
}
const dialogTitles: Record<string, string> = {
  login: '账号授权 · 仅支持 GPT', settings: '重登设置', rt: 'Refresh Token 导入', challenge: '完成额外验证',
  invalid: '清理未关联的 GPT 重登资料', delete: '删除 GPT 重登资料', 'delete-account': '删除渠道账号', clear: '清理授权记录', export: '导出授权凭据'
}
const stepUp = useStepUp()
const credentialRun = ref<LoginRun | null>(null), exportFormat = ref('sub2api')
const importProgress = ref('')
const viewedSecret = ref<LoginSecret | null>(null)
const deletingAccount = ref<ReloginAccount | null>(null)
const deleteEmails = ref<string[]>([])
const exportFormats = [
  ['sub2api', 'IKUN2api / Sub2API'], ['codex', 'Codex CLI'], ['cpa', 'CPA'],
  ['cockpit', 'Cockpit'], ['9router', '9Router'], ['axonhub', 'AxonHub'],
  ['codexmanager', 'Codex Manager'], ['session', 'Session'], ['portable', '通用 JSON'],
  ['raw', '原始结果'], ['refresh_token', 'Refresh Token']
]
function openExport(run: LoginRun) {
  credentialRun.value = run
  exportFormat.value = 'sub2api'
  dialog.value = 'export'
}
async function exportCredential(copy: boolean) {
  const run = credentialRun.value, format = exportFormat.value
  if (!run) return
  closeDialog()
  await act(async () => {
    const result = await stepUp.run(() => reloginAPI.exportRun(run.id, format))
    const text = typeof result.content === 'string' ? result.content : JSON.stringify(result.content, null, 2)
    if (copy) {
      await navigator.clipboard.writeText(text)
      return
    }
    const url = URL.createObjectURL(new Blob([text], { type: format === 'refresh_token' ? 'text/plain' : 'application/json' }))
    const link = document.createElement('a')
    link.href = url
    link.download = 'ikun-auth-' + run.id + (format === 'refresh_token' ? '.txt' : '.json')
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 10000)
  }, copy ? '凭据已复制，请妥善保存。' : '授权凭据已导出。')
}
function openLogin(account: ReloginAccount | null) {
  if (busy.value) return
  error.value = ''
  loginAccount.value = account
  dialog.value = 'login'
}
function closeDialog() {
  dialog.value = ''
  refreshToken.value = ''
  verifyCode.value = ''
  phoneNumber.value = ''
  challenge.value = null
  credentialRun.value = null
  loginAccount.value = null
  invalid.value = null
  deletingAccount.value = null
  deleteEmails.value = []
}
async function start(payload: LoginSecret & { account_id?: number; apply: boolean }) {
  if (await act(() => reloginAPI.start(payload), '授权任务已开始，可在授权记录中查看进度。')) {
    closeDialog()
    showHistory()
  }
}
async function startSaved(account: ReloginAccount) {
  await act(
    () =>
      reloginAPI.start({
        email: account.email,
        auth_mode: 'password_2fa',
        account_id: account.id,
        use_saved: true,
        apply: true
      }),
    '已使用保存的资料启动重登。'
  )
}
async function importSecrets(items: LoginSecret[], authorize: boolean, apply: boolean) {
  if (busy.value) return
  const accountId = loginAccount.value?.id
  let queued = 0
  const failures: string[] = []
  if (await act(async () => {
    await reloginAPI.import(items)
    if (!authorize) return
    // 保存成功后复用原有授权接口；只提交邮箱，从后端读取加密资料。
    for (const [index, item] of items.entries()) {
      importProgress.value = `正在提交第 ${index + 1} / ${items.length} 个授权任务…`
      try {
        await reloginAPI.start({ email: item.email, auth_mode: item.auth_mode,
          account_id: accountId, use_saved: true, apply })
        queued++
      } catch (e) {
        failures.push(`${item.email}：${workspaceError(e)}`)
      }
    }
  }, '登录资料已加密保存。')) {
    closeDialog()
    if (authorize) showHistory()
    else { importedQuery.value = ''; tab.value = 'imported' }
    if (authorize) {
      notice.value = `已保存 ${items.length} 条资料，已提交 ${queued} 个授权任务。`
      if (failures.length) error.value = `有 ${failures.length} 个任务未确认提交，请先核对授权记录。${failures.slice(0, 3).join('；')}`
    }
  }
  importProgress.value = ''
}
async function saveSettings(next: ReloginSettings) {
  if (await act(() => reloginAPI.saveSettings(next), '设置已保存。')) closeDialog()
}
async function importRT() {
  if (await act(() => reloginAPI.refreshToken(refreshToken.value), '凭据已验证并写回本站账号。'))
    closeDialog()
}
async function exportSelected() {
  await act(async () => {
    const items = await stepUp.run(() => reloginAPI.export(selected.value))
    const url = URL.createObjectURL(
      new Blob([JSON.stringify(items, null, 2)], { type: 'application/json' })
    )
    const link = document.createElement('a')
    link.href = url
    link.download = 'ikun-login-records.json'
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 10000)
  }, '所选资料已导出，请妥善保存。')
}
async function previewInvalid() {
  try {
    invalid.value = await reloginAPI.invalid()
    dialog.value = 'invalid'
  } catch (e) {
    error.value = workspaceError(e)
  }
}
async function deleteInvalid() {
  if (!invalid.value) return
  if (
    await act(
      () => reloginAPI.removeInvalid(invalid.value!.revision),
      '已清理不再关联本站账号的登录资料。'
    )
  ) {
    selected.value = []
    closeDialog()
  }
}
async function deleteSelected() {
  const emails = [...deleteEmails.value]
  if (!emails.length) return
  if (await act(() => reloginAPI.remove(emails), '所选登录资料已删除。')) {
    selected.value = []
    closeDialog()
  }
}
function confirmDeleteImported(emails: string[]) {
  if (busy.value || !emails.length) return
  deleteEmails.value = [...emails]
  dialog.value = 'delete'
}
function confirmDeleteAccount(account: ReloginAccount) {
  if (busy.value) return
  deletingAccount.value = account
  dialog.value = 'delete-account'
}
async function removeAccount() {
  const account = deletingAccount.value
  if (!account) return
  if (await act(() => deleteAccount(account.id), '渠道账号已删除，登录资料已保留。')) closeDialog()
}
async function showSecret(email: string, hasImported = true) {
  if (busy.value || !email) return
  error.value = ''
  if (!hasImported) {
    viewedSecret.value = { email, auth_mode: 'password_2fa', password: '', mfa_secret: '', inbox_url: '' }
    return
  }
  busy.value = true
  try {
    const items = await stepUp.run(() => reloginAPI.export([email]))
    const item = items.find(item => item.email.toLowerCase() === email.toLowerCase())
    if (!item) throw new Error('未找到对应的登录资料。')
    viewedSecret.value = { ...item }
  } catch (e) { error.value = workspaceError(e) }
  finally { busy.value = false }
}
async function saveSecret(secret: LoginSecret) {
  if (await act(() => reloginAPI.import([secret]), '登录资料已保存。')) viewedSecret.value = null
}
async function reloginImported(email: string) {
  await act(() => reloginAPI.start({ email, auth_mode: 'password_2fa', use_saved: true, apply: true }), '已使用保存的资料启动重登。')
  if (!error.value) showHistory(email)
}
async function clearHistory() {
  if (await act(() => reloginAPI.clearHistory(), '已完成的授权记录已清理。')) closeDialog()
}
async function showChallenge(run: LoginRun) {
  try {
    challenge.value = await reloginAPI.run(run.id)
    verifyCode.value = ''
    dialog.value = 'challenge'
  } catch (e) {
    error.value = workspaceError(e)
  }
}
async function completeChallenge() {
  if (!challenge.value) return
  const phone = challenge.value.challenge?.type?.includes('phone')
  if (
    await act(
      () =>
        reloginAPI.resume(
          challenge.value!.id,
          phone
            ? {
                phone_code: verifyCode.value,
                phone_number: phoneNumber.value,
                phone_channel: challenge.value?.challenge?.phone_channel
              }
            : { email_code: verifyCode.value }
        ),
      '验证已提交，正在等待授权结果。'
    )
  )
    closeDialog()
}
</script>

<template>
  <TablePageLayout class="vault-page">
    <template #table>
      <div class="vault-head">
        <AntTabs class="vault-tabs" :active-key="vaultActive ? 'vault' : tab" :tab-bar-gutter="24" @change="changeTab(String($event))">
          <TabPane key="vault" tab="资料库" />
          <TabPane key="accounts"><template #tab>渠道账号<span class="gpt-only">仅 GPT</span></template></TabPane>
          <TabPane key="history"><template #tab>授权记录<span class="gpt-only">仅 GPT</span></template></TabPane>
        </AntTabs>
        <AntSegmented v-if="vaultActive" class="vault-source" :value="source" :options="sourceOptions" aria-label="资料来源" @change="source = String($event); changeTab(source)" />
        <div v-else-if="tab === 'accounts'" class="vault-stats">
          <AntButton size="small" type="link" @click="status = status === 'error' ? '' : 'error'">需要处理 {{ unresolved }}</AntButton>
          <AntButton v-if="activeRuns.length" size="small" type="link" @click="showHistory()">进行中 {{ activeRuns.length }}</AntButton>
          <span v-if="settings" class="vault-muted">自动重登{{ settings.settings.auto_enabled ? '已开启' : '未开启' }}</span>
        </div>
        <span v-else class="vault-muted">进行中 {{ activeRuns.length }} · 保留最近 200 条已完成记录</span>
      </div>
      <AntAlert v-if="error && !dialog && !viewedSecret" :message="error" type="error" role="alert" show-icon closable @close="error = ''" />
      <AntAlert v-if="notice" :message="notice" type="success" role="status" show-icon closable @close="notice = ''" />
      <AccountVaultPanel v-if="tab === 'vault'" />
      <template v-else-if="tab === 'accounts'">
        <div class="vault-toolbar vault-account-filters">
          <AntInput v-model:value="search" allow-clear placeholder="搜索账号" title="搜索邮箱或账号名称" aria-label="搜索渠道账号"><template #prefix><SearchOutlined /></template></AntInput>
          <AntSelect :value="status || undefined" allow-clear :options="accountStates" aria-label="筛选渠道账号状态" placeholder="全部状态" @update:value="status = String($event || '')" />
          <AntButton :loading="loading" aria-label="刷新账号状态" title="刷新账号状态" @click="refresh()"><template #icon><ReloadOutlined /></template></AntButton>
          <AntButton :disabled="!settings || busy" @click="openSettings"><template #icon><SettingOutlined /></template>设置</AntButton>
          <AntButton :disabled="busy || loading" title="恢复失效账号" @click="recoverAccounts"><template #icon><ThunderboltOutlined /></template><span>恢复失效<span class="optional-text">账号</span></span></AntButton>
          <AntButton :disabled="busy" @click="error = ''; dialog = 'rt'">RT 导入</AntButton>
          <AntButton type="primary" :disabled="busy" @click="openLogin(null)"><template #icon><KeyOutlined /></template>账号授权</AntButton>
        </div>
        <ReloginAccounts :accounts="visibleAccounts.slice(startRow, startRow + pageSize)" :runs="history" :loading="loading" :busy="busy"
          :usage-refresh-token="usageRefreshToken" @refresh="refresh()" @saved="startSaved" @login="openLogin" @history="showHistory"
          @view="account => showSecret(account.email, account.has_imported)" @remove="confirmDeleteAccount" />
        <div class="vault-summary vault-muted">
          <RouterLink to="/admin/accounts">账号管理 ↗</RouterLink>
          <span v-if="settings?.quota">额度合计 {{ settings.quota.total_remaining_percent.toFixed(1) }}% · {{ formatTime(settings.quota.updated_at) }}</span>
        </div>
      </template>
      <template v-else-if="tab === 'imported'">
        <div class="vault-toolbar">
          <AntInput v-model:value="importedQuery" allow-clear placeholder="搜索保存的邮箱" aria-label="搜索登录资料"><template #prefix><SearchOutlined /></template></AntInput>
          <AntButton :loading="loading" aria-label="刷新登录资料" @click="refresh()"><template #icon><ReloadOutlined /></template></AntButton>
          <AntButton :disabled="busy" @click="previewInvalid"><template #icon><ClearOutlined /></template>清理未关联资料</AntButton>
          <AntButton type="primary" :disabled="busy" @click="openLogin(null)"><template #icon><KeyOutlined /></template>账号授权</AntButton>
        </div>
        <div v-if="selected.length" class="vault-toolbar vault-selection">
          已选 {{ selected.length }} 条
          <AntButton type="link" size="small" :disabled="busy" @click="exportSelected">导出所选</AntButton>
          <AntButton type="link" size="small" danger :disabled="busy" @click="confirmDeleteImported(selected)">删除所选</AntButton>
          <AntButton type="text" size="small" class="ml-auto" @click="selected = []">取消选择</AntButton>
        </div>
        <ReloginImported v-model:selected="selected" :result="imported" :loading="loading" :busy="busy" @view="showSecret"
          @remove="email => confirmDeleteImported([email])" @login="reloginImported" @page="importedPage = $event" />
      </template>
      <template v-else>
        <div class="vault-toolbar">
          <AntInput v-model:value="historySearch" allow-clear placeholder="邮箱或任务编号" aria-label="搜索授权记录"><template #prefix><SearchOutlined /></template></AntInput>
          <AntSelect :value="historyStatus || undefined" allow-clear placeholder="全部结果" :options="historyStates" aria-label="筛选授权结果" @update:value="historyStatus = String($event || '')" />
          <AntButton :loading="loading" aria-label="刷新授权记录" @click="refresh()"><template #icon><ReloadOutlined /></template></AntButton>
          <AntButton danger :disabled="busy || !history.some(run => !['running', 'challenge'].includes(run.status))" @click="dialog = 'clear'">
            <template #icon><DeleteOutlined /></template>清理已完成记录
          </AntButton>
        </div>
        <ReloginHistory :runs="filteredRuns.slice(startRow, startRow + pageSize)" :busy="busy" :loading="loading" @verify="showChallenge"
          @export="openExport" @apply="run => act(() => reloginAPI.apply(run.id), '授权结果已写回账号。')" />
      </template>
      <UsagePagination v-if="!vaultActive" v-model:page="page" v-model:page-size="pageSize" :total="total" :loading="loading" />
    </template>
  </TablePageLayout>

  <AccountDrawer v-if="dialog" :show="true" :title="dialogTitles[dialog]" :width="dialog === 'settings' ? 'wide' : 'normal'" :busy="busy" @close="closeDialog">
    <div class="vault-form">
      <AntAlert v-if="error && !['login','settings'].includes(dialog)" type="error" :message="error" role="alert" show-icon />
      <ReloginAuthorizationForm v-if="dialog === 'login'" :account="loginAccount" :busy="busy" :error="error" :progress="importProgress" @start="start" @import="importSecrets" />
      <ReloginSettingsForm v-else-if="dialog === 'settings' && settings" :settings="settings.settings" :options="options" :busy="busy" :error="error" @save="saveSettings" />
      <form v-else-if="dialog === 'rt'" id="relogin-rt" class="vault-form" @submit.prevent="importRT">
        <AntAlert type="info" show-icon message="验证后会更新同邮箱的渠道账号，未匹配时按默认设置创建。" />
        <label>Refresh Token<InputPassword v-model:value="refreshToken" :disabled="busy" autocomplete="new-password" required placeholder="粘贴完整的 Refresh Token" /></label>
      </form>
      <form v-else-if="dialog === 'challenge' && challenge" id="relogin-challenge" class="vault-form" @submit.prevent="completeChallenge">
        <p>{{ challenge.email }} · {{ challenge.challenge?.message || '请填写账号收到的验证码。' }}</p>
        <label v-if="challenge.challenge?.type?.includes('phone')">手机号<AntInput v-model:value="phoneNumber" type="tel" :disabled="busy" /></label>
        <label>验证码<AntInput v-model:value="verifyCode" inputmode="numeric" autocomplete="one-time-code" required :disabled="busy" /></label>
      </form>
      <template v-else-if="dialog === 'invalid'">
        <AntAlert type="warning" show-icon message="只清理已无对应 GPT 渠道账号的重登资料。账号暂停或报错时会保留资料。" />
        <div v-if="invalid?.items.length"><p v-for="item in invalid.items" :key="item.email">{{ item.email }}</p></div>
        <p v-else>当前没有需要清理的资料。</p>
      </template>
      <AntAlert v-else-if="dialog === 'delete'" type="warning" show-icon :message="`将删除 ${deleteEmails.length} 条 GPT 重登资料。多平台资料和渠道账号会保留。`" />
      <AntAlert v-else-if="dialog === 'delete-account'" type="warning" show-icon :message="`确认删除 ${deletingAccount?.email || deletingAccount?.name}？登录资料和授权记录会保留。`" />
      <AntAlert v-else-if="dialog === 'clear'" type="warning" show-icon message="清理全部已完成的记录和授权结果，包括当前筛选范围外的记录。进行中及等待验证的任务会保留。" />
      <template v-else-if="dialog === 'export'">
        <AntAlert type="warning" show-icon :message="`${credentialRun?.email} · 文件包含可用于登录的凭据，请妥善保管。`" />
        <label>目标格式<AntSelect v-model:value="exportFormat" :options="exportFormats.map(([value, label]) => ({ value, label }))" :disabled="busy" /></label>
      </template>
    </div>
    <template v-if="dialog !== 'login'" #footer>
      <AntButton :disabled="busy" @click="closeDialog">取消</AntButton>
      <AntButton v-if="dialog === 'settings'" type="primary" html-type="submit" form="relogin-settings-form" :loading="busy">保存设置</AntButton>
      <AntButton v-else-if="dialog === 'rt'" type="primary" html-type="submit" form="relogin-rt" :loading="busy">验证并写回</AntButton>
      <AntButton v-else-if="dialog === 'challenge'" type="primary" html-type="submit" form="relogin-challenge" :loading="busy">提交验证</AntButton>
      <AntButton v-else-if="dialog === 'invalid'" type="primary" danger :loading="busy" :disabled="!invalid?.items.length" @click="deleteInvalid">确认删除 {{ invalid?.items.length || 0 }} 条资料</AntButton>
      <AntButton v-else-if="dialog === 'delete'" type="primary" danger :loading="busy" @click="deleteSelected">确认删除资料</AntButton>
      <AntButton v-else-if="dialog === 'delete-account'" type="primary" danger :loading="busy" @click="removeAccount">确认删除账号</AntButton>
      <AntButton v-else-if="dialog === 'clear'" type="primary" danger :loading="busy" @click="clearHistory">确认清理</AntButton>
      <template v-else-if="dialog === 'export'">
        <AntButton :disabled="busy" @click="exportCredential(true)"><template #icon><CopyOutlined /></template>复制当前格式</AntButton>
        <AntButton type="primary" :loading="busy" @click="exportCredential(false)"><template #icon><DownloadOutlined /></template>下载文件</AntButton>
      </template>
    </template>
  </AccountDrawer>
  <ReloginSecretDialog :secret="viewedSecret" :busy="busy" :error="error" @close="viewedSecret = null; error = ''" @save="saveSecret" />
  <Teleport to="body"><TotpStepUpDialog :controller="stepUp" /></Teleport>
</template>
