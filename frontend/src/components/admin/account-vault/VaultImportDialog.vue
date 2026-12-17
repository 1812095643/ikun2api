<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import AntUpload from 'ant-design-vue/es/upload'
import AntPagination from 'ant-design-vue/es/pagination'
import { Textarea } from 'ant-design-vue/es/input'
import { ImportOutlined, UploadOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import VaultPlatformSelect from './VaultPlatformSelect.vue'
import { mapVaultColumns } from '@/utils/vaultImportMapping'
import { accountVaultAPI, vaultFields, type VaultEntry, type VaultParseRow } from '@/api/accountVault'
import { useAppStore } from '@/stores/app'
import { isStepUpCancelled } from '@/composables/useStepUp'

const props = defineProps<{ show: boolean; platform?: string; platforms?: string[]; protect: <T>(fn: () => Promise<T>) => Promise<T> }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const app = useAppStore()
const raw = ref('')
const showRaw = ref(true)
const fallback = ref(props.platform || '')
const overrides = ref<Record<number, string>>({})
const fieldOverrides = ref<Record<number, string>>({})
const fieldOptions = vaultFields.filter(([id]) => ['mfa_secret', 'access_token', 'refresh_token', 'id_token', 'api_key', 'session_key', 'client_id', 'client_secret', 'extra', 'notes'].includes(id))
  .map(([value,label]) => ({ value, label }))
const error = ref('')
const saving = ref(false)
const recognizing = ref(false)
const refreshingRows = ref(false)
const rows = shallowRef<VaultParseRow[]>([])
const page = ref(1)
const mapped = ref(false)
const delimiter = ref('----')
const mapping = ref<string[]>([])
const mappingOptions = [{ value: '', label: '忽略此列' }, { value: 'platform', label: '平台' }, { value: 'title', label: '名称' },
  { value: 'tags', label: '标签' }, { value: 'status', label: '状态' }, ...vaultFields.map(([value, label]) => ({ value, label }))]
const duplicateAction = ref<'skip' | 'fill' | 'replace'>('skip')
const actions = [{ value: 'skip', label: '跳过已有资料' }, { value: 'fill', label: '只补空字段' }, { value: 'replace', label: '更新非空凭据' }]
const separators = ['----', '\t', '|', ';', ':', ',', '，', '；'].map(value => ({ value, label: value === '\t' ? '制表符' : value }))
const problems = computed(() => rows.value.filter(r => r.error))
const duplicates = computed(() => rows.value.filter(r => !r.error && r.entry.existing_id).length)
const visible = computed(() => rows.value.slice((page.value - 1) * 10, page.value * 10))
const problemsOnly = ref(false)
const displayRows = computed(() => problemsOnly.value ? problems.value.slice((page.value - 1) * 10, page.value * 10) : visible.value)
const limits = 2 * 1024 * 1024
let timer: ReturnType<typeof setTimeout>
let generation = 0
let closed = false
let batch = ''
let pending: Promise<void> | undefined
let prepared: VaultEntry[] | null = null

function focusPaste(open: boolean) {
  if (open && !document.activeElement?.closest('#vault-quick-import, .ant-select-dropdown')) {
    document.getElementById('vault-raw')?.focus({ preventScroll: true })
  }
}
function needsColumnHint(row: VaultParseRow) {
  return row.unknown_column && !fieldOverrides.value[row.line] && row.error === `请指定第 ${row.unknown_column} 列的类型`
}
function fieldLabels(row: VaultParseRow) {
  const selected = fieldOverrides.value[row.line]
  return vaultFields.filter(([key]) => !['email', 'login', selected].includes(key) && row.entry[key]).map(([, label]) => label).join('、')
}
function configureColumns() {
  const line = raw.value.split(/\r?\n/).find(v => v.trim()) || ''
  const count = line.split(delimiter.value).length
  const defaults = count === 3 ? ['email', 'password', 'mfa_secret'] : ['email', 'password', 'session_key', 'auxiliary_email', 'auxiliary_password']
  mapping.value = Array.from({ length: Math.min(count, mappingOptions.length) }, (_, i) => defaults[i] || '')
}
watch([mapped, delimiter], () => { if (mapped.value) configureColumns() }, { flush: 'sync' })
watch([raw, mapped, delimiter], () => {
  overrides.value = {}
  fieldOverrides.value = {}
  page.value = 1
  problemsOnly.value = false
  if (mapped.value && mapping.value.length !== raw.value.split(/\r?\n/)[0].split(delimiter.value).length) configureColumns()
}, { flush: 'sync' })
watch(duplicateAction, () => { prepared = null })
function schedulePreview(keepRows: boolean) {
  clearTimeout(timer)
  generation++
  prepared = null
  // 原文变化时丢弃旧结果。只改下拉框时保留行的位置，重新查重完成前不允许提交。
  if (!keepRows) rows.value = []
  refreshingRows.value = rows.value.length > 0
  error.value = ''
  if (raw.value.trim()) timer = setTimeout(() => void recognize(), keepRows ? 120 : 420)
}
watch([raw, mapped, delimiter, mapping], () => schedulePreview(false), { deep: true, flush: 'sync' })
watch([fallback, overrides, fieldOverrides], () => schedulePreview(true), { deep: true, flush: 'sync' })
onBeforeUnmount(() => { clearTimeout(timer); generation++; closed = true; prepared = null })

async function preview() {
  const version = generation
  recognizing.value = true
  error.value = ''
  try {
    if (new TextEncoder().encode(raw.value).length > limits) { error.value = '内容超过 2 MiB，请分批导入。'; return }
    let input = raw.value
    if (mapped.value) {
      try { input = mapVaultColumns(raw.value, mapping.value, delimiter.value) }
      catch (err) { error.value = (err as Error).message; return }
    }
    const platform = fallback.value, platforms = { ...overrides.value }, fields = { ...fieldOverrides.value }
    const result = await props.protect(() => accountVaultAPI.preview(input, platform, platforms, fields))
    if (version !== generation) return
    refreshingRows.value = false
    rows.value = result.rows || []
    if (!problems.value.length) problemsOnly.value = false
    const count = problemsOnly.value ? problems.value.length : rows.value.length
    page.value = Math.max(1, Math.min(page.value, Math.ceil(count / 10)))
    if (!rows.value.length) error.value = '未识别到资料，请检查内容。'
  } catch (e) {
    if (version !== generation) return
    rows.value = []
    refreshingRows.value = false
    if (!isStepUpCancelled(e)) error.value = '未能预览，请检查访问权限或点击重试。'
  } finally { recognizing.value = false }
}
async function recognize() {
  clearTimeout(timer)
  if (!raw.value.trim() || closed) return
  // 旧请求完成后再预览最新输入，避免两次并发验证覆盖同一个验证弹窗。
  if (pending) {
    await pending
    if ((rows.value.length && !refreshingRows.value) || error.value || recognizing.value || closed || !raw.value.trim()) return
  }
  pending = preview().finally(() => { pending = undefined })
  await pending
}
async function save() {
  if (saving.value || !raw.value.trim() || closed) return
  saving.value = true
  error.value = ''
  try {
    if (refreshingRows.value || !rows.value.length) await recognize()
    if (closed || refreshingRows.value || !rows.value.length || problems.value.length) return
    if (!prepared) {
      prepared = rows.value.map(row => ({ ...row.entry, action: row.entry.existing_id ? duplicateAction.value : 'insert' }))
      batch = crypto.randomUUID()
    }
    const result = await props.protect(() => accountVaultAPI.import(batch, prepared!))
    app.showSuccess(`新增 ${result.inserted || 0} 条，更新 ${result.updated || 0} 条，跳过 ${result.skipped || 0} 条。`)
    raw.value = ''
    emit('saved')
    emit('close')
  } catch (e) {
    if ((e as { status?: number }).status === 409) {
      prepared = null
      await recognize()
      error.value = '已有资料发生变化，已重新核对，请确认后导入。'
    } else if (!isStepUpCancelled(e)) error.value = '尚未确认导入结果，请检查网络后重试。同一批次不会重复入库。'
  } finally { saving.value = false }
}
async function loadFile(file: File) {
  raw.value = ''
  if (file.size > limits) error.value = '文件超过 2 MiB，请分批导入。'
  else {
    try { raw.value = await file.text() }
    catch { error.value = '文件无法读取，请重新选择或粘贴资料。' }
  }
  return false
}
</script>

<template>
  <AccountDrawer :show="show" title="导入资料" width="wide" :busy="saving" @close="emit('close')"
    @after-open-change="focusPaste">
    <form id="vault-quick-import" class="vault-form" autocomplete="off" @submit.prevent="save">
      <div class="import-line">
        <div class="flex items-center gap-2">
          <label for="vault-raw">粘贴账号资料</label>
          <AntButton v-if="raw" type="link" size="small" :aria-expanded="showRaw" @click="showRaw = !showRaw">{{ showRaw ? '隐藏原文' : '查看原文' }}</AntButton>
        </div>
        <AntUpload :before-upload="loadFile" :show-upload-list="false" accept=".json,.csv,.tsv,.txt" :disabled="saving">
          <AntButton size="small" :disabled="saving"><template #icon><UploadOutlined /></template>选择文件</AntButton>
        </AntUpload>
      </div>
      <Textarea v-if="showRaw" id="vault-raw" v-model:value="raw" :disabled="saving" :rows="6" aria-label="待导入资料" spellcheck="false" autocomplete="off"
        placeholder="每行一条，或用空行分隔多份资料&#10;邮箱----密码----2FA 密钥&#10;平台|邮箱|密码&#10;也可以粘贴中英文字段、JSON、CSV 或表格内容" />
      <div class="import-line hint"><span>只加密入库，不发起登录。每批最多 500 条、2 MiB。</span>
        <label><AntSwitch v-model:checked="mapped" size="small" :disabled="saving" /> 自定义列</label>
      </div>
      <div class="import-options">
        <div><label>未识别平台时</label><VaultPlatformSelect v-model:value="fallback" :platforms="platforms" :disabled="saving" placeholder="逐条指定" allow-clear aria-label="未识别平台时" /></div>
        <div><label>同平台重复资料</label><AntSelect v-model:value="duplicateAction" :options="actions" :disabled="saving" aria-label="同平台重复资料" /></div>
      </div>
      <div v-if="mapped" class="import-options columns">
        <div><label>分隔符</label><AntSelect v-model:value="delimiter" :options="separators" :disabled="saving" /></div>
        <div v-for="(_, i) in mapping" :key="i"><label>第 {{ i + 1 }} 列</label>
          <AntSelect v-model:value="mapping[i]" :disabled="saving" :options="mappingOptions" :dropdown-match-select-width="false" /></div>
      </div>
      <AntAlert v-if="error" :message="error" show-icon role="alert" type="warning" />
      <section v-if="raw.trim()" class="preview" aria-live="polite">
        <div class="import-line">
          <span v-if="recognizing && !rows.length">识别中…</span>
          <span v-else>识别 {{ rows.length }} 条 · 新增 {{ rows.length - problems.length - duplicates }} · 已有 {{ duplicates }}</span>
          <AntButton v-if="problems.length" size="small" type="link" @click="problemsOnly = !problemsOnly; page = 1">
            {{ problemsOnly ? '显示全部' : `只看待处理（${problems.length}）` }}
          </AntButton>
          <AntButton v-if="!recognizing && !rows.length" type="link" size="small" @click="recognize">重新识别</AntButton>
        </div>
        <div v-if="displayRows.length" class="preview-head hint" aria-hidden="true">
          <span>行号</span><span>账号</span><span>平台</span><span>识别字段</span><span>状态</span>
        </div>
        <div v-for="row in displayRows" :key="row.line" class="preview-row">
          <span class="line-number hint">{{ row.line }}</span>
          <div class="identity">{{ row.entry.email || row.entry.login || (row.error ? '待核对' : row.entry.title || '未提供邮箱') }}</div>
          <div class="platform">
            <VaultPlatformSelect v-if="row.unmapped || row.entry.platform" :platforms="platforms" :value="overrides[row.line] || row.entry.platform || ''" :disabled="saving"
              :aria-label="`第 ${row.line} 行平台`" :status="!row.entry.platform ? 'warning' : undefined" size="small" @update:value="overrides[row.line] = $event" />
          </div>
          <div class="fields hint">
            <span>{{ fieldLabels(row) || '—' }}</span>
            <AntSelect v-if="row.unknown_column" size="small" :value="fieldOverrides[row.line]" :disabled="saving"
              :aria-label="`第 ${row.line} 行第 ${row.unknown_column} 列类型`" :options="fieldOptions" :dropdown-match-select-width="false"
              :status="!fieldOverrides[row.line] ? 'warning' : undefined" :placeholder="`第 ${row.unknown_column} 列类型`"
              @update:value="fieldOverrides[row.line] = String($event)" />
          </div>
          <AntTag :color="row.error ? 'warning' : row.entry.existing_id ? 'default' : 'success'">
            {{ row.error ? '待处理' : row.entry.existing_id ? (duplicateAction === 'skip' ? '跳过' : '更新') : '新增' }}
          </AntTag>
          <div v-if="row.error" class="issue" :class="{ 'sr-only': needsColumnHint(row) }" role="alert">第 {{ row.line }} 行：{{ row.error }}</div>
        </div>
        <AntPagination v-if="(problemsOnly ? problems.length : rows.length) > 10" v-model:current="page" size="small" :show-size-changer="false"
          :total="problemsOnly ? problems.length : rows.length" />
      </section>
    </form>
    <template #footer>
      <AntButton :disabled="saving" @click="emit('close')">取消</AntButton>
      <AntButton type="primary" html-type="submit" form="vault-quick-import" :loading="saving" :disabled="!raw.trim() || recognizing || refreshingRows || !!problems.length">
        <template #icon><ImportOutlined /></template>确认导入
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<style scoped>
.vault-form { display: grid; min-width: 0; gap: 12px; }
.import-line { display: flex; align-items: center; flex-wrap: wrap; justify-content: space-between; gap: 5px; }
.hint { color: var(--ikun-muted); font-size: 13px; }
.import-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.columns { grid-template-columns: repeat(auto-fit, minmax(125px, 1fr)); }
.import-options label { display: block; margin-bottom: 5px; }
.ant-select { width: 100%; }
.preview { border-top: 1px solid var(--ikun-line); padding-top: 14px; }
.preview .import-line { min-height: 26px; margin-bottom: 8px; }
.preview-head, .preview-row {
  display: grid;
  grid-template-columns: 36px minmax(0, 1fr) 150px minmax(0, 1.12fr) 64px;
  align-items: center;
  gap: 5px 12px;
  padding: 10px 0;
  border-top: 1px solid var(--ikun-line);
}
.preview-head { padding-block: 7px; }
.preview-head > :last-child { text-align: center; }
.line-number, .preview-head > :first-child { text-align: right; font-variant-numeric: tabular-nums; }
.identity, .fields, .platform { min-width: 0; overflow-wrap: anywhere; }
.fields { display: flex; min-height: 24px; align-items: center; justify-content: space-between; gap: 8px; }
.fields > span { min-width: 0; }
.fields .ant-select { flex: 0 0 min(152px, 75%); }
.preview-row .ant-tag { margin: 0; text-align: center; white-space: nowrap; }
.issue { grid-column: 2 / -1; color: var(--ikun-vendor-warning); font-size: 13px; }
.ant-pagination { margin-top: 10px; text-align: right; }
@media (min-width: 661px) and (max-width: 735px) {
  .preview-head, .preview-row { grid-template-columns: 32px minmax(0, 1fr) 136px minmax(0, 1.12fr) 64px; column-gap: 8px; }
}
@media (max-width: 660px) {
  .preview-head { display: none; }
  .preview-row { grid-template-columns: 3ch minmax(0, 1fr) 64px; gap: 8px; }
  .preview-row .ant-tag { grid-area: 1 / 3; }
  .platform, .fields, .issue { grid-column: 2 / -1; }
  .platform:empty { display: none; }
  .fields .ant-select { flex-basis: min(152px, 65%); }
}
@media (max-width: 580px) {
  .import-options:not(.columns) { grid-template-columns: minmax(0, 1fr); }
}
</style>
