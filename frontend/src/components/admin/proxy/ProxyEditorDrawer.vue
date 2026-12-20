<script setup lang="ts">
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInput, { InputPassword, Textarea } from 'ant-design-vue/es/input'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSegmented from 'ant-design-vue/es/segmented'
import AntSelect from 'ant-design-vue/es/select'
import AntTag from 'ant-design-vue/es/tag'
import { SaveOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { Proxy, UpdateProxyRequest } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import ProxyAdBanner from '@/components/common/ProxyAdBanner.vue'
import { businessReportAPI, type BusinessCostEntry, type BusinessCostInput } from '@/api/admin/businessReport'
import { parseProxyReplacement, parseProxyUrl, proxyHostPort } from '@/utils/proxyUrl'

const props = defineProps<{ proxy: Proxy | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const app = useAppStore()
const mode = ref<'standard' | 'batch'>('standard')
const saving = ref(false)
function focusQuickInput(open: boolean) {
  if (open && props.proxy && !document.activeElement?.closest('#edit-proxy-form')) {
    document.getElementById('edit-proxy-url')?.focus({ preventScroll: true })
  }
}
const proxyUrl = ref('')
const batchInput = ref('')
const passwordDirty = ref(false)
const imported = ref<UpdateProxyRequest | null>(null)
const pasteError = ref('')
const reviewPaste = ref(false)
const purchaseAmount = ref<number>()
const purchaseCurrency = ref<'CNY' | 'CREDIT'>('CNY')
const purchaseDate = ref(dayjs().format('YYYY-MM-DD'))
const purchaseNote = ref('')
const purchaseCostLoading = ref(false)
const purchaseLoadFailed = ref(false)
const purchaseOriginal = shallowRef<BusinessCostEntry>()
const pendingPurchaseId = ref<number>()
const purchaseDraft = computed<BusinessCostInput | undefined>(() => purchaseAmount.value == null ? undefined : ({
  amount: purchaseAmount.value,
  currency: purchaseCurrency.value,
  occurred_at: purchaseDate.value,
  description: purchaseNote.value.trim(),
}))
const purchaseChanged = computed(() => {
  const value = purchaseDraft.value
  const old = purchaseOriginal.value
  return Boolean(value && (!old || ['amount', 'currency', 'occurred_at', 'description'].some(key => {
    const field = key as keyof BusinessCostInput
    return field !== 'category' && value[field] !== old[field]
  })))
})
const formId = props.proxy ? 'edit-proxy-form' : 'create-proxy-form'
const form = reactive({
  name: props.proxy?.name ?? '',
  protocol: props.proxy?.protocol ?? 'http',
  host: props.proxy?.host ?? '',
  port: props.proxy?.port ?? 8080,
  username: props.proxy?.username ?? '',
  password: '',
  status: props.proxy?.status === 'active' ? 'active' as const : 'inactive' as const,
  expires_at: props.proxy?.expires_at?.slice(0, 10),
  fallback_mode: props.proxy?.fallback_mode || 'none',
  backup_proxy_id: props.proxy?.backup_proxy_id ?? undefined,
})
const original = { ...form }
async function loadPurchaseCost(signal?: AbortSignal) {
  if (!props.proxy) return
  purchaseCostLoading.value = true
  purchaseLoadFailed.value = false
  try {
    const { cost } = await businessReportAPI.getProxyPurchase(props.proxy.id, signal)
    purchaseOriginal.value = cost
    purchaseAmount.value = cost?.amount
    purchaseCurrency.value = cost?.currency ?? 'CNY'
    purchaseDate.value = cost?.occurred_at || dayjs().format('YYYY-MM-DD')
    purchaseNote.value = cost?.description || ''
  } catch {
    if (!signal?.aborted) purchaseLoadFailed.value = true
  } finally {
    purchaseCostLoading.value = false
  }
}
watch(() => props.proxy?.id, (_, __, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  void loadPurchaseCost(controller.signal)
}, { immediate: true })

async function savePurchase(proxyId: number): Promise<boolean> {
  if (!purchaseDraft.value || !purchaseChanged.value) return true
  try {
    await businessReportAPI.upsertProxyPurchase(proxyId, purchaseDraft.value)
    return true
  } catch (cause) {
    pendingPurchaseId.value = proxyId
    app.showWarning(extractApiErrorMessage(cause, t('admin.proxies.purchaseCostSaveFailed')))
    return false
  }
}

function closeDrawer() {
  if (pendingPurchaseId.value) emit('saved')
  else emit('close')
}
const protocols = computed(() => ['http', 'https', 'socks5', 'socks5h'].map(value => ({
  value, label: t(`admin.proxies.protocols.${value}`)
})))
const fallbackModes = computed(() => [
  { value: 'none', label: t('admin.proxies.fallbackNone') },
  { value: 'proxy', label: t('admin.proxies.fallbackProxy') },
  ...(props.proxy?.fallback_mode === 'direct' ? [{ value: 'direct', label: t('admin.proxies.fallbackDirect') }] : [])
])
const backups = ref<Proxy[]>([])
const loadingBackups = ref(false)
const backupError = ref(false)
const backupOptions = computed(() => backups.value.filter(p => p.id !== props.proxy?.id).map(p => ({
  label: `${p.name} (${proxyHostPort(p.host, p.port)})`, value: p.id
})))
async function loadBackups() {
  if (loadingBackups.value) return
  loadingBackups.value = true
  backupError.value = false
  try {
    backups.value = await adminAPI.proxies.getAllWithCount()
  } catch {
    backupError.value = true
  } finally {
    loadingBackups.value = false
  }
}
watch(() => form.fallback_mode, value => {
  if (value === 'proxy') void loadBackups()
}, { immediate: true })

// 编辑时快捷天数从原创建日算，日期仍按原接口的 UTC 零点提交。
const baseDate = dayjs(props.proxy?.created_at?.slice(0, 10)).startOf('day')
const expiryDays = computed<number | undefined>({
  get: () => form.expires_at ? dayjs(form.expires_at).diff(baseDate, 'day') : undefined,
  set: value => { form.expires_at = value && value > 0 ? baseDate.add(value, 'day').format('YYYY-MM-DD') : undefined }
})
function fillConnection(fields: UpdateProxyRequest) {
  Object.assign(form, fields)
  if (fields.password !== undefined) {
    imported.value = fields
    passwordDirty.value = true
  }
  proxyUrl.value = ''
  pasteError.value = ''
}
function applyUrl() {
  if (saving.value) return
  const parsed = props.proxy ? parseProxyReplacement(proxyUrl.value, form.protocol) : parseProxyUrl(proxyUrl.value)
  if (!parsed) {
    pasteError.value = t(props.proxy ? 'admin.proxies.invalidReplacement' : 'admin.proxies.invalidImportUrl')
    return
  }
  fillConnection(parsed)
}
async function pasteReplacement(event: ClipboardEvent) {
  if (!props.proxy) return
  event.preventDefault()
  if (saving.value) return
  const fields: UpdateProxyRequest | null = parseProxyReplacement(event.clipboardData?.getData('text/plain') ?? '', form.protocol)
  if (!fields) {
    proxyUrl.value = ''
    pasteError.value = t('admin.proxies.invalidReplacement')
    return
  }
  // 只在专用输入框即时换址。已有草稿或将清除原认证时留给管理员确认保存。
  const dirty = purchaseChanged.value || passwordDirty.value || (Object.keys(original) as (keyof typeof original)[]).some(key => original[key] !== form[key])
  const clearsAuth = fields.password === '' && (props.proxy.has_password || props.proxy.username)
  if (dirty || clearsAuth) {
    reviewPaste.value = true
    fillConnection(fields)
    return
  }
  pasteError.value = ''
  saving.value = true
  try {
    await adminAPI.proxies.update(props.proxy.id, fields)
    app.showSuccess(t('admin.proxies.proxyUpdated'))
    emit('saved')
  } catch (cause) {
    fillConnection(fields)
    reviewPaste.value = true
    pasteError.value = extractApiErrorMessage(cause, t('admin.proxies.failedToUpdate'))
  } finally {
    saving.value = false
  }
}
const batch = computed(() => {
  const seen = new Set<string>()
  const proxies: NonNullable<ReturnType<typeof parseProxyUrl>>[] = []
  let invalid = 0
  let duplicate = 0
  for (const line of batchInput.value.split('\n')) {
    if (!line.trim()) continue
    const parsed = parseProxyUrl(line)
    if (!parsed) { invalid++; continue }
    const key = JSON.stringify([parsed.host, parsed.port, parsed.username, parsed.password])
    if (seen.has(key)) { duplicate++; continue }
    seen.add(key)
    proxies.push(parsed)
  }
  return { proxies, invalid, duplicate }
})
async function save() {
  if (saving.value) return
  if (purchaseDraft.value && !purchaseDate.value) return app.showWarning(t('admin.businessReport.required'))
  if (pendingPurchaseId.value) {
    saving.value = true
    try {
      if (await savePurchase(pendingPurchaseId.value)) emit('saved')
    } finally { saving.value = false }
    return
  }
  const isBatch = mode.value === 'batch'
  if (isBatch && !batch.value.proxies.length) return
  if (!isBatch) {
    if (proxyUrl.value.trim() && !pasteError.value) {
      applyUrl()
      if (pasteError.value) return
    }
    if (!form.name.trim()) return app.showError(t('admin.proxies.nameRequired'))
    if (!form.host.trim()) return app.showError(t('admin.proxies.hostRequired'))
    if (!Number.isInteger(form.port) || form.port < 1 || form.port > 65535) return app.showError(t('admin.proxies.portInvalid'))
    if (form.fallback_mode === 'proxy' && !form.backup_proxy_id) return app.showError(t('admin.proxies.chooseBackup'))
  }
  saving.value = true
  try {
    if (isBatch) {
      const { created, skipped } = await adminAPI.proxies.batchCreate(batch.value.proxies)
      if (created > 0) app.showSuccess(t('admin.proxies.batchImportSuccess', { created, skipped }))
      else app.showInfo(t('admin.proxies.batchImportAllSkipped', { skipped }))
    } else {
      const username = form.username === imported.value?.username ? form.username : form.username.trim()
      const password = form.password === imported.value?.password ? form.password : form.password.trim()
      const payload = {
        name: form.name.trim(), protocol: form.protocol, host: form.host.trim(), port: form.port,
        ...(props.proxy && (form.expires_at || undefined) === original.expires_at ? {} : {
          expires_at: form.expires_at ? Date.parse(form.expires_at) / 1000 : null
        }),
        fallback_mode: form.fallback_mode,
        backup_proxy_id: form.fallback_mode === 'proxy' ? form.backup_proxy_id : null,
        expiry_warn_days: props.proxy?.expiry_warn_days ?? 7
      }
      if (props.proxy) {
        // 未操作密码框时不回传密码，主动清空时必须明确传空串。
        await adminAPI.proxies.update(props.proxy.id, {
          ...payload, username,
          ...(props.proxy.status === 'expired' && form.status === 'inactive' ? {} : { status: form.status }),
          ...(passwordDirty.value ? { password } : {})
        })
        if (!await savePurchase(props.proxy.id)) return
        app.showSuccess(t('admin.proxies.proxyUpdated'))
      } else {
        const created = await adminAPI.proxies.create({ ...payload, username: username || null, password: password || null })
        if (!await savePurchase(created.id)) return
        app.showSuccess(t('admin.proxies.proxyCreated'))
      }
    }
    emit('saved')
  } catch (cause) {
    const key = isBatch ? 'failedToImport' : props.proxy ? 'failedToUpdate' : 'failedToCreate'
    app.showError(extractApiErrorMessage(cause, t(`admin.proxies.${key}`)))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AccountDrawer :show="true" :title="t(proxy ? 'admin.proxies.editProxy' : 'admin.proxies.createProxy')"
    :busy="saving" :page="mode" @after-open-change="focusQuickInput" @close="closeDrawer">
    <form :id="formId" class="proxy-form" :inert="saving" autocomplete="off" @submit.prevent="save">
      <AntSegmented v-if="!proxy && !pendingPurchaseId" v-model:value="mode" block :disabled="saving" :options="[
        { value: 'standard', label: t('admin.proxies.standardAdd') },
        { value: 'batch', label: t('admin.proxies.batchAdd') }
      ]" />
      <template v-if="mode === 'standard'">
        <div v-if="!pendingPurchaseId" class="field">
          <label for="edit-proxy-url">{{ t(proxy ? 'admin.proxies.quickReplace' : 'admin.proxies.importUrl') }}
            <span v-if="proxy">{{ t('admin.proxies.replaceHint') }}</span>
          </label>
          <div class="url-input">
            <AntInput id="edit-proxy-url" v-model:value="proxyUrl" :placeholder="proxy ? t('admin.proxies.replacePlaceholder') : 'socks5://host:1080'" allow-clear
              :disabled="saving" :status="pasteError ? 'error' : undefined" @paste="pasteReplacement" @input="pasteError = ''"
              autocomplete="off" spellcheck="false" @press-enter.prevent="applyUrl" />
            <AntButton :disabled="!proxyUrl.trim() || saving" @click="applyUrl">{{ t('admin.proxies.applyUrl') }}</AntButton>
          </div>
          <AntAlert v-if="pasteError" type="error" show-icon :message="pasteError" />
          <AntAlert v-else-if="proxy && imported && !form.username && !form.password && (proxy.username || proxy.has_password)" show-icon type="warning" :message="t('admin.proxies.clearsAuth')" />
          <AntAlert v-else-if="reviewPaste" type="info" show-icon :message="t('admin.proxies.reviewReplacement')" />
        </div>
        <div v-if="!pendingPurchaseId" class="pair identity">
          <div class="field">
            <label for="proxy-name">{{ t('admin.proxies.name') }}</label>
            <AntInput id="proxy-name" v-model:value="form.name" :placeholder="t('admin.proxies.enterProxyName')" required />
          </div>
          <div v-if="proxy" class="field">
            <label for="proxy-status">{{ t('admin.proxies.status') }}</label>
            <AntSelect id="proxy-status" v-model:value="form.status" :options="[
              { value: 'active', label: t('admin.accounts.status.active') },
              { value: 'inactive', label: t('admin.accounts.status.inactive') }
            ]" />
          </div>
        </div>
        <div v-if="!pendingPurchaseId" class="connection">
          <div class="field">
            <label for="proxy-protocol">{{ t('admin.proxies.protocol') }}</label>
            <AntSelect id="proxy-protocol" v-model:value="form.protocol" :options="protocols" :dropdown-match-select-width="false">
              <template #optionLabel>{{ form.protocol.toUpperCase() }}</template>
            </AntSelect>
          </div>
          <div class="field host">
            <label for="proxy-host">{{ t('admin.proxies.host') }}</label>
            <AntInput id="proxy-host" v-model:value="form.host" :placeholder="t('admin.proxies.form.hostPlaceholder')" required />
          </div>
          <div class="field">
            <label for="proxy-port">{{ t('admin.proxies.port') }}</label>
            <AntInputNumber id="proxy-port" v-model:value="form.port" :min="1" :max="65535" :precision="0" :controls="false" />
          </div>
        </div>
        <div v-if="!pendingPurchaseId" class="pair">
          <div class="field">
            <label for="proxy-username">{{ t('admin.proxies.username') }}</label>
            <AntInput id="proxy-username" v-model:value="form.username" :placeholder="t('admin.proxies.optionalAuth')" autocomplete="off" allow-clear />
          </div>
          <div class="field">
            <label for="proxy-password">{{ t('admin.proxies.password') }}</label>
            <InputPassword id="proxy-password" v-model:value="form.password" :placeholder="t(proxy ? 'admin.proxies.leaveEmptyToKeep' : 'admin.proxies.optionalAuth')"
              autocomplete="new-password" @input="passwordDirty = true" />
          </div>
        </div>
        <div v-if="!pendingPurchaseId" class="field validity">
          <label for="proxy-expiry">{{ t('admin.proxies.expiresAt') }}
            <span v-if="proxy?.created_at">{{ t('admin.proxies.fromCreated', { date: baseDate.format('YYYY-MM-DD') }) }}</span>
          </label>
          <div class="expiry-row">
            <AntDatePicker id="proxy-expiry" v-model:value="form.expires_at" value-format="YYYY-MM-DD"
              :placeholder="t('admin.proxies.neverExpires')" />
            <AntInputNumber v-model:value="expiryDays" :min="0" :max="dayjs('9999-12-31').diff(baseDate, 'day')" :precision="0" :controls="false"
              :aria-label="t('admin.proxies.customDays')" :placeholder="t('admin.proxies.customDays')" />
            <div class="presets">
              <AntButton v-for="d in [7, 30, 90, 180]" :key="d" size="small" :aria-pressed="expiryDays === d" @click="expiryDays = d">
                {{ t('admin.proxies.nDays', { days: d }) }}
              </AntButton>
            </div>
          </div>
        </div>
        <section class="purchase-cost" :aria-busy="purchaseCostLoading">
          <div class="purchase-cost-title">{{ t('admin.proxies.purchaseCost') }}</div>
          <AntAlert v-if="pendingPurchaseId" type="warning" show-icon :message="t('admin.proxies.purchaseCostSaveFailed')" />
          <AntAlert v-if="purchaseLoadFailed" type="warning" show-icon :message="t('admin.businessReport.loadFailed')">
            <template #action><AntButton size="small" @click="loadPurchaseCost()">{{ t('common.tryAgain') }}</AntButton></template>
          </AntAlert>
          <div v-if="!purchaseLoadFailed" class="pair">
            <div class="field">
              <label for="proxy-purchase-amount">{{ t('admin.proxies.purchaseAmount') }}</label>
              <AntInputNumber id="proxy-purchase-amount" v-model:value="purchaseAmount" :min="0" :precision="6" :controls="false" :disabled="purchaseCostLoading" />
            </div>
            <div class="field">
              <label for="proxy-purchase-currency">{{ t('admin.businessReport.accounts.currency') }}</label>
              <AntSelect id="proxy-purchase-currency" v-model:value="purchaseCurrency" :options="[
                { value: 'CNY', label: t('admin.businessReport.accounts.cny') },
                { value: 'CREDIT', label: t('admin.businessReport.accounts.credit') }
              ]" :disabled="purchaseCostLoading" />
            </div>
          </div>
          <div v-if="!purchaseLoadFailed && purchaseAmount != null" class="pair">
            <div class="field">
              <label for="proxy-purchase-date">{{ t('admin.proxies.purchaseDate') }}</label>
              <AntDatePicker id="proxy-purchase-date" v-model:value="purchaseDate" value-format="YYYY-MM-DD" :disabled="purchaseCostLoading" />
            </div>
            <div class="field">
              <label for="proxy-purchase-note">{{ t('admin.proxies.purchaseNote') }}</label>
              <AntInput id="proxy-purchase-note" v-model:value="purchaseNote" :placeholder="t('admin.proxies.purchaseNotePlaceholder')" :disabled="purchaseCostLoading" />
            </div>
          </div>
        </section>
        <div v-if="!pendingPurchaseId" class="pair">
          <div class="field">
            <label for="proxy-fallback">{{ t('admin.proxies.fallbackMode') }}</label>
            <AntSelect id="proxy-fallback" v-model:value="form.fallback_mode" :options="fallbackModes" />
          </div>
          <div v-if="form.fallback_mode === 'proxy'" class="field">
            <label for="proxy-backup">{{ t('admin.proxies.backupProxy') }}</label>
            <AntSelect id="proxy-backup" v-model:value="form.backup_proxy_id" show-search option-filter-prop="label"
              :placeholder="t('admin.proxies.chooseBackup')" :options="backupOptions" :loading="loadingBackups" />
            <AntButton v-if="backupError" type="link" size="small" @click="loadBackups">{{ t('common.tryAgain') }}</AntButton>
          </div>
        </div>
      </template>
      <div v-else class="field">
        <label for="proxy-batch">{{ t('admin.proxies.batchInput') }}</label>
        <Textarea id="proxy-batch" v-model:value="batchInput" :auto-size="{ minRows: 8, maxRows: 18 }" spellcheck="false"
          :placeholder="t('admin.proxies.batchInputPlaceholder')" />
        <span class="hint">{{ t('admin.proxies.batchInputHint') }}</span>
        <div v-if="batchInput.trim()" class="counts" role="status">
          <AntTag color="success">{{ t('admin.proxies.parsedCount', { count: batch.proxies.length }) }}</AntTag>
          <AntTag v-if="batch.invalid" color="error">{{ t('admin.proxies.invalidCount', { count: batch.invalid }) }}</AntTag>
          <AntTag v-if="batch.duplicate" color="warning">{{ t('admin.proxies.duplicateCount', { count: batch.duplicate }) }}</AntTag>
        </div>
      </div>
      <ProxyAdBanner v-if="!proxy" />
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="closeDrawer">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" :form="formId" :loading="saving" :disabled="mode === 'batch' && !batch.proxies.length">
        <template #icon><SaveOutlined v-if="proxy" /><PlusOutlined v-else /></template>
        {{ pendingPurchaseId ? t('admin.businessReport.accounts.save') : mode === 'batch' ? t('admin.proxies.importProxies', { count: batch.proxies.length }) : t(proxy ? 'common.save' : 'common.create') }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.proxy-form, .field, .pair, .connection, .expiry-row { display: grid; min-width: 0; gap: 14px; }
.field { gap: 6px; align-content: start; }
.field :is(.ant-input-number, .ant-picker) { width: 100%; min-width: 0; }
.field label { display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px; }
.field label span, .hint { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.url-input, .presets, .counts { display: flex; align-items: center; gap: 8px; }
.url-input .ant-btn { flex: none; }
.pair { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.identity { grid-template-columns: minmax(0, 1fr) 132px; }
.pair > :only-child { grid-column: 1 / -1; }
.connection { grid-template-columns: 126px minmax(0, 1fr) 88px; }
.validity { border-top: 1px solid var(--ikun-line); padding-top: 16px; gap: 8px; }
.purchase-cost { display: grid; gap: 12px; border-top: 1px solid var(--ikun-line); padding-top: 16px; }
.purchase-cost-title { font-weight: 600; }
.expiry-row { grid-template-columns: minmax(140px, 1fr) 100px auto; gap: 8px; }
.presets, .counts { flex-wrap: wrap; gap: 5px; }
.presets .ant-btn { padding-inline: 6px; }
@media (max-width: 555px) {
  .pair, .connection, .expiry-row { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
  .host { grid-row: 1; grid-column: 1 / -1; }
  .presets { grid-column: 1 / -1; }
  .presets .ant-btn { flex: 1; }
}
@media (max-width: 420px) {
  .pair { grid-template-columns: minmax(0, 1fr); }
}
</style>
