<template>
  <AccountDrawer :show="show" :title="t('admin.proxies.dataImportTitle')" :busy="importing" @close="handleClose">
    <form id="import-proxy-data-form" class="proxy-import" @submit.prevent="handleImport">
      <UploadDragger accept="application/json,.json" :show-upload-list="false" :disabled="importing" :before-upload="chooseFile">
        <div class="upload-content">
          <FileTextOutlined v-if="file" /><InboxOutlined v-else />
          <span>{{ file?.name || t('admin.proxies.dataImportSelectFile') }}</span>
          <span class="hint">{{ t('admin.proxies.dataImportHint') }}</span>
        </div>
      </UploadDragger>
      <AntAlert show-icon type="info" :message="t('admin.proxies.dataImportWarning')" />
      <AntAlert v-if="result" show-icon type="warning" :message="t('admin.proxies.dataImportResultSummary', result)">
        <template v-if="errorItems.length" #description>
          <div class="import-errors">
            <div v-for="(item, idx) in errorItems" :key="idx">{{ item.kind }} {{ item.name || item.proxy_key || '—' }} · {{ item.message }}</div>
          </div>
        </template>
      </AntAlert>
    </form>
    <template #footer>
      <AntButton :disabled="importing" @click="handleClose">{{ t(result ? 'common.close' : 'common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="import-proxy-data-form" :disabled="!file" :loading="importing">
        <template #icon><UploadOutlined /></template>{{ t('admin.proxies.dataImportButton') }}
      </AntButton>
    </template>
  </AccountDrawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import { UploadDragger } from 'ant-design-vue/es/upload'
import { FileTextOutlined, InboxOutlined, UploadOutlined } from '@ant-design/icons-vue'
import AccountDrawer from '@/components/admin/account/AccountDrawer.vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import type { AdminDataImportResult } from '@/types'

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
const hasImportedData = ref(false)
const file = ref<File | null>(null)
const result = ref<AdminDataImportResult | null>(null)

const errorItems = computed(() => result.value?.errors || [])

watch(
  () => props.show,
  (open) => {
    if (open) {
      file.value = null
      hasImportedData.value = false
      result.value = null
    }
  }
)

// 仅在确认时提交解析后的 JSON，禁止组件直接上传文件。
function chooseFile(selected: File) {
  file.value = selected
  result.value = null
  return false
}

const handleClose = () => {
  if (importing.value) return
  if (hasImportedData.value) {
    hasImportedData.value = false
    emit('imported')
  }
  emit('close')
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
    reader.onerror = () => reject(reader.error || new Error(t('common.fileReadFailed')))
    reader.readAsText(sourceFile)
  })
}

const handleImport = async () => {
  if (importing.value) return
  if (!file.value) {
    appStore.showError(t('admin.proxies.dataImportSelectFile'))
    return
  }

  importing.value = true
  try {
    const text = await readFileAsText(file.value)
    const dataPayload = JSON.parse(text)

    const res = await adminAPI.proxies.importData({ data: dataPayload })

    result.value = res

    const msgParams: Record<string, unknown> = {
      proxy_created: res.proxy_created,
      proxy_reused: res.proxy_reused,
      proxy_failed: res.proxy_failed
    }

    if (res.proxy_failed > 0) {
      hasImportedData.value ||= res.proxy_created > 0 || res.proxy_reused > 0
      appStore.showError(t('admin.proxies.dataImportCompletedWithErrors', msgParams))
    } else {
      hasImportedData.value = false
      appStore.showSuccess(t('admin.proxies.dataImportSuccess', msgParams))
      emit('imported')
    }
  } catch (error: any) {
    if (error instanceof SyntaxError) {
      appStore.showError(t('admin.proxies.dataImportParseFailed'))
    } else {
      appStore.showError(error?.message || t('admin.proxies.dataImportFailed'))
    }
  } finally {
    importing.value = false
  }
}
</script>

<style scoped>
.proxy-import { display: grid; gap: 16px; }
.upload-content { display: grid; justify-items: center; gap: 6px; padding: 18px; overflow-wrap: anywhere; }
.upload-content .anticon { font-size: 32px; color: var(--ikun-accent); }
.hint { color: var(--ikun-muted); font-size: var(--ikun-text-xs, 13px); }
.import-errors { max-height: 42vh; overflow-y: auto; white-space: pre-wrap; }
</style>
