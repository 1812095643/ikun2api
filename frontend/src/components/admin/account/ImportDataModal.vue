<template>
  <AccountDrawer
    :show="show"
    :title="t('admin.accounts.dataImportTitle')"
    width="normal"
    :busy="importing" @close="handleClose"
  >
    <form id="import-data-form" class="space-y-4" @submit.prevent="handleImport">
      <div class="text-sm text-gray-600 dark:text-dark-300">
        {{ t('admin.accounts.dataImportHint') }}
      </div>
      <AntAlert type="warning" show-icon :message="t('admin.accounts.dataImportWarning')" />

      <div>
        <label class="input-label">{{ t('admin.accounts.dataImportFile') }}</label>
        <div
          class="flex items-center justify-between gap-3 rounded-lg border border-dashed px-4 py-3 transition-colors"
          :class="dragActive
            ? 'border-primary-400 bg-primary-50/70 dark:border-primary-500 dark:bg-primary-900/20'
            : 'border-gray-300 bg-gray-50 dark:border-dark-600 dark:bg-dark-800'"
          @dragenter.prevent="handleDragEnter"
          @dragover.prevent
          @dragleave.prevent="handleDragLeave"
          @drop.prevent="handleDrop"
        >
          <div class="min-w-0">
            <div class="truncate text-sm text-gray-700 dark:text-dark-200" :title="fileListTitle">
              {{ selectedFilesLabel || t('admin.accounts.dataImportSelectFile') }}
            </div>
            <div class="text-xs text-gray-500 dark:text-dark-400">
              JSON (.json)
              <span v-if="files.length > 1"> · {{ fileListTitle }}</span>
            </div>
          </div>
          <AntButton :disabled="importing || purchaseCostPending" @click="openFilePicker" class="shrink-0">
            {{ t('common.chooseFile') }}
          </AntButton>
        </div>
        <input
          ref="fileInput"
          type="file"
          class="hidden"
          accept="application/json,.json"
          multiple
          @change="handleFileChange"
        />
      </div>

      <section v-if="files.length" class="purchase-import-fields">
        <div class="purchase-import-title">{{ t('admin.businessReport.accountCosts') }}</div>
        <div class="purchase-import-grid">
          <label for="import-purchase-total">{{ t('admin.businessReport.batchTotal') }}</label>
          <AntInputNumber id="import-purchase-total" v-model:value="purchaseTotal" :min="0" :precision="6" :controls="false" :placeholder="t('admin.businessReport.optional')" />
          <label for="import-purchase-currency">{{ t('admin.businessReport.accounts.currency') }}</label>
          <AntSelect id="import-purchase-currency" v-model:value="purchaseCurrency" :options="[
            { value: 'CNY', label: t('admin.businessReport.accounts.cny') },
            { value: 'CREDIT', label: t('admin.businessReport.accounts.credit') }
          ]" />
          <label for="import-purchase-date">{{ t('admin.businessReport.accounts.date') }}</label>
          <AntDatePicker id="import-purchase-date" v-model:value="purchaseDate" value-format="YYYY-MM-DD" />
        </div>
        <div class="purchase-import-hint">{{ t('admin.accounts.dataImportPurchaseHint') }}</div>
        <AntAlert v-if="purchaseCostPending" type="warning" show-icon :message="t('admin.accounts.dataImportPurchasePending')">
          <template #action>
            <AntButton size="small" @click="retryPurchaseCost">{{ t('admin.accounts.dataImportPurchaseRetry') }}</AntButton>
          </template>
        </AntAlert>
      </section>

      <div
        v-if="result"
        class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-dark-700"
      >
        <div class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('admin.accounts.dataImportResult') }}
        </div>
        <div class="text-sm text-gray-700 dark:text-dark-300">
          {{ t('admin.accounts.dataImportResultSummary', result) }}
        </div>

        <div v-if="errorItems.length" class="mt-2">
          <div class="text-sm font-medium text-red-600 dark:text-red-400">
            {{ t('admin.accounts.dataImportErrors') }}
          </div>
          <div
            class="mt-2 max-h-48 overflow-auto rounded-lg bg-gray-50 p-3 font-mono text-xs dark:bg-dark-800"
          >
            <div v-for="(item, idx) in errorItems" :key="idx" class="whitespace-pre-wrap">
              {{ item.kind }} {{ item.name || item.proxy_key || '-' }} — {{ item.message }}
            </div>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <AntButton :disabled="importing" @click="handleClose">
          {{ t('common.cancel') }}
        </AntButton>
        <AntButton html-type="submit" type="primary" form="import-data-form"
          :disabled="importing || purchaseCostPending">
          {{ importing ? t('admin.accounts.dataImporting') : t('admin.accounts.dataImportButton') }}
        </AntButton>
      </div>
    </template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDatePicker from 'ant-design-vue/es/date-picker'
import AntInputNumber from 'ant-design-vue/es/input-number'
import AntSelect from 'ant-design-vue/es/select'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { AdminDataImportResult, AdminDataPayload } from '@/types'

interface Props {
  show: boolean
}

interface Emits {
  (e: 'close'): void
  (e: 'imported'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const appStore = useAppStore()

const importing = ref(false)
const files = ref<File[]>([])
const dragDepth = ref(0)
const dragActive = computed(() => dragDepth.value > 0)
const hasCreatedData = ref(false)
const result = ref<AdminDataImportResult | null>(null)
const purchaseTotal = ref<number>()
const purchaseCurrency = ref<'CNY' | 'CREDIT'>('CNY')
const purchaseDate = ref(dayjs().format('YYYY-MM-DD'))
const purchaseCostPending = ref(false)
const pendingPurchaseIDs = ref<number[]>([])

const fileInput = ref<HTMLInputElement | null>(null)
const selectedFilesLabel = computed(() => {
  if (files.value.length === 0) return ''
  if (files.value.length === 1) return files.value[0]?.name || ''
  return t('admin.accounts.selectedCount', { count: files.value.length })
})
const fileListTitle = computed(() => files.value.map((item) => item.name).join(', '))

const errorItems = computed(() => result.value?.errors || [])

watch(
  () => props.show,
  (open) => {
    if (open) {
      files.value = []
      dragDepth.value = 0
      hasCreatedData.value = false
      result.value = null
      purchaseTotal.value = undefined
      purchaseCurrency.value = 'CNY'
      purchaseDate.value = dayjs().format('YYYY-MM-DD')
      purchaseCostPending.value = false
      pendingPurchaseIDs.value = []
      if (fileInput.value) {
        fileInput.value.value = ''
      }
    }
  }
)

const openFilePicker = () => {
  fileInput.value?.click()
}

const handleFileChange = (event: Event) => {
  const target = event.target as HTMLInputElement
  setSelectedFiles(target.files)
  target.value = ''
}

const handleClose = () => {
  if (importing.value) return
  if (hasCreatedData.value) {
    hasCreatedData.value = false
    emit('imported')
  }
  emit('close')
}

const isJsonFile = (sourceFile: File) => {
  const name = sourceFile.name.toLowerCase()
  return name.endsWith('.json') || sourceFile.type === 'application/json'
}

const setSelectedFiles = (sourceFiles: FileList | File[] | null | undefined) => {
  if (importing.value || purchaseCostPending.value) return
  const incoming = Array.from(sourceFiles || [])
  const picked = incoming.filter(isJsonFile)
  if (!picked.length) {
    appStore.showError(t('admin.accounts.dataImportSelectFile'))
    return
  }
  if (picked.length < incoming.length) {
    appStore.showWarning(
      t('admin.accounts.dataImportIgnoredFiles', { count: incoming.length - picked.length })
    )
  }
  files.value = picked
  result.value = null
}

const handleDragEnter = () => {
  if (importing.value) return
  dragDepth.value += 1
}

const handleDragLeave = () => {
  dragDepth.value = Math.max(0, dragDepth.value - 1)
}

const handleDrop = (event: DragEvent) => {
  dragDepth.value = 0
  if (importing.value) return
  setSelectedFiles(event.dataTransfer?.files)
}

const readFileAsText = async (sourceFile: File): Promise<string> => {
  if (typeof sourceFile.text === 'function') {
    return sourceFile.text()
  }

  if (typeof sourceFile.arrayBuffer === 'function') {
    const buffer = await sourceFile.arrayBuffer()
    return new TextDecoder().decode(buffer)
  }

  return await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(reader.error || new Error('Failed to read file'))
    reader.readAsText(sourceFile)
  })
}

const SUPPORTED_DATA_TYPES = ['sub2api-data', 'sub2api-bundle']
const SUPPORTED_DATA_VERSION = 1

// 与后端 validateDataHeader 对齐:合并前逐文件校验,避免坏文件混入合并 payload 后
// 报错无法定位来源,或绕过后端本会对单文件做的 type/version 检查。
const isValidDataPayload = (payload: unknown): payload is AdminDataPayload => {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) return false
  const candidate = payload as Record<string, unknown>
  if (
    candidate.type !== undefined &&
    candidate.type !== '' &&
    !SUPPORTED_DATA_TYPES.includes(candidate.type as string)
  ) {
    return false
  }
  if (
    candidate.version !== undefined &&
    candidate.version !== 0 &&
    candidate.version !== SUPPORTED_DATA_VERSION
  ) {
    return false
  }
  return Array.isArray(candidate.proxies) && Array.isArray(candidate.accounts)
}

const mergeDataPayloads = (payloads: AdminDataPayload[]): AdminDataPayload => {
  const [firstPayload] = payloads
  if (payloads.length === 1 && firstPayload) return firstPayload

  return {
    type: payloads.find((item) => typeof item.type === 'string')?.type,
    version: payloads.find((item) => typeof item.version === 'number')?.version,
    exported_at: new Date().toISOString(),
    proxies: payloads.flatMap((item) => item.proxies),
    accounts: payloads.flatMap((item) => item.accounts),
    skipped_shadows: payloads.reduce((sum, item) => {
      const count = Number(item.skipped_shadows || 0)
      return Number.isFinite(count) ? sum + count : sum
    }, 0)
  }
}

const handleImport = async () => {
  if (purchaseCostPending.value) return
  if (files.value.length === 0) {
    appStore.showError(t('admin.accounts.dataImportSelectFile'))
    return
  }
  if (purchaseTotal.value != null && !purchaseDate.value) {
    appStore.showWarning(t('admin.businessReport.required'))
    return
  }

  importing.value = true
  try {
    const dataPayloads: AdminDataPayload[] = []
    for (const sourceFile of files.value) {
      let parsed: unknown
      try {
        parsed = JSON.parse(await readFileAsText(sourceFile))
      } catch {
        appStore.showError(
          t('admin.accounts.dataImportParseFailedFile', { name: sourceFile.name })
        )
        return
      }
      if (!isValidDataPayload(parsed)) {
        appStore.showError(t('admin.accounts.dataImportInvalidFile', { name: sourceFile.name }))
        return
      }
      dataPayloads.push(parsed)
    }
    const dataPayload = mergeDataPayloads(dataPayloads)

    const res = await adminAPI.accounts.importData({
      data: dataPayload,
      skip_default_group_bind: true,
      ...(purchaseTotal.value == null ? {} : { include_purchase_candidates: true })
    })

    result.value = res
    pendingPurchaseIDs.value = res.purchase_account_ids ?? []
    if (purchaseTotal.value != null && pendingPurchaseIDs.value.length) {
      try {
        const costResult = await recordPurchase(purchaseTotal.value)
        purchaseCostPending.value = false
        appStore.showSuccess(t('admin.accounts.dataImportPurchaseSaved', costResult))
      } catch {
        purchaseCostPending.value = true
        hasCreatedData.value = res.account_created > 0 || res.proxy_created > 0
        appStore.showWarning(t('admin.accounts.dataImportPurchasePending'))
      }
    } else if (purchaseTotal.value != null) {
      appStore.showWarning(t('admin.businessReport.noPurchaseCandidates'))
    }

    const msgParams: Record<string, unknown> = {
      account_created: res.account_created,
      account_failed: res.account_failed,
      proxy_created: res.proxy_created,
      proxy_reused: res.proxy_reused,
      proxy_failed: res.proxy_failed,
    }
    if (res.account_failed > 0 || res.proxy_failed > 0) {
      // 部分成功也创建了数据;弹窗关闭时通过 imported 通知父组件刷新列表
      if (res.account_created > 0 || res.proxy_created > 0) {
        hasCreatedData.value = true
      }
      appStore.showError(t('admin.accounts.dataImportCompletedWithErrors', msgParams))
    } else if (!purchaseCostPending.value) {
      appStore.showSuccess(t('admin.accounts.dataImportSuccess', msgParams))
      emit('imported')
    }
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.accounts.dataImportFailed'))
  } finally {
    importing.value = false
  }
}

function recordPurchase(total: number) {
  return adminAPI.businessReport.createAccountPurchaseBatch({
    account_ids: pendingPurchaseIDs.value,
    total_amount: total,
    currency: purchaseCurrency.value,
    occurred_at: purchaseDate.value,
    description: t('admin.accounts.dataImportPurchaseSource')
  })
}

const retryPurchaseCost = async () => {
  if (importing.value || !purchaseCostPending.value || purchaseTotal.value == null || !purchaseDate.value) return
  importing.value = true
  try {
    const costResult = await recordPurchase(purchaseTotal.value)
    purchaseCostPending.value = false
    appStore.showSuccess(t('admin.accounts.dataImportPurchaseSaved', costResult))
    emit('imported')
  } catch {
    appStore.showWarning(t('admin.accounts.dataImportPurchasePending'))
  } finally {
    importing.value = false
  }
}
</script>

<style scoped>
.purchase-import-fields { display: grid; gap: 9px; padding: 14px; border: 1px solid var(--ikun-line); border-radius: 10px; }
.purchase-import-title { font-weight: 600; }
.purchase-import-grid { display: grid; grid-template-columns: minmax(95px, .7fr) minmax(150px, 1.3fr); align-items: center; gap: 9px 12px; }
.purchase-import-grid :deep(.ant-input-number), .purchase-import-grid :deep(.ant-picker), .purchase-import-grid :deep(.ant-select) { width: 100%; }
.purchase-import-hint { color: var(--ikun-muted); font-size: 13px; }
</style>
