<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FilePdfOutlined, InboxOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import { UploadDragger, type UploadProps } from 'ant-design-vue/es/upload'

const props = defineProps<{ number?: string | null; email: string; busy: boolean }>()
const emit = defineEmits<{ submit: [number: string, file: File] }>()
const { t } = useI18n()
const number = ref(props.number ?? '')
const file = ref<File>()
const localError = ref('')
const image = ref('')
const allowed = new Set(['application/pdf', 'image/png', 'image/jpeg', 'image/webp'])
const canSubmit = computed(() => Boolean(file.value && number.value.trim()) && !props.busy)
defineExpose({ canSubmit })

function remove() {
  if (image.value) URL.revokeObjectURL(image.value)
  image.value = ''
  file.value = undefined
  localError.value = ''
}

function select(files: File[]) {
  if (props.busy) return
  const candidate = files[0]
  if (files.length !== 1 || !candidate || !(allowed.has(candidate.type) || (!candidate.type && /\.(pdf|png|jpe?g|webp)$/i.test(candidate.name))) ||
    !candidate.size || candidate.size > 8 * 1024 * 1024) {
    remove()
    localError.value = t('invoices.oneFile')
    return
  }
  if (file.value === candidate) return
  remove()
  file.value = candidate
  if (candidate.type.startsWith('image/')) image.value = URL.createObjectURL(candidate)
}

const beforeUpload: UploadProps['beforeUpload'] = (_candidate, files) => {
  select(files)
  return false
}

function drop(event: DragEvent) {
  // Ant 会截取首个符合扩展名的文件，这里仍按原始选择校验，避免误发多选的附件。
  select(Array.from(event.dataTransfer?.files ?? []))
}

function paste(event: ClipboardEvent) {
  const clipboard = event.clipboardData
  const files = Array.from(clipboard?.files ?? [])
  if (!files.length && clipboard) {
    for (const item of Array.from(clipboard.items)) {
      const entry = item.kind === 'file' ? item.getAsFile() : null
      if (entry) files.push(entry)
    }
  }
  if (!files.length) return
  event.preventDefault()
  select(files)
}

function submit() {
  if (canSubmit.value && file.value) emit('submit', number.value.trim(), file.value)
}

onMounted(() => document.addEventListener('paste', paste))
onBeforeUnmount(() => {
  document.removeEventListener('paste', paste)
  remove()
})
</script>

<template>
  <form id="admin-invoice-upload" class="invoice-upload-form" @submit.prevent="submit">
    <AntAlert v-if="email" type="info" show-icon :message="t('invoices.deliverTo', { email })" />
    <label class="invoice-upload-number"><span>{{ t('invoices.billNumber') }}</span>
      <AntInput v-model:value="number" :disabled="busy" :maxlength="64" required />
    </label>
    <UploadDragger :before-upload="beforeUpload" :show-upload-list="false" :multiple="false" :disabled="busy"
      accept=".pdf,.png,.jpg,.jpeg,.webp" :aria-label="t('invoices.dropFile')" @drop="drop">
      <InboxOutlined class="invoice-upload-icon" />
      <p class="ant-upload-text">{{ t('invoices.dropFile') }}</p>
      <p class="ant-upload-hint">{{ t('invoices.fileHint') }}</p>
    </UploadDragger>
    <div v-if="file" class="invoice-file">
      <img v-if="image" :src="image" alt="" />
      <FilePdfOutlined v-else />
      <span>{{ file.name }}</span>
      <AntButton type="text" size="small" :disabled="busy" @click="remove">{{ t('invoices.remove') }}</AntButton>
    </div>
    <AntAlert v-if="localError" type="warning" show-icon :message="localError" />
  </form>
</template>

<style scoped>
.invoice-upload-form, .invoice-upload-number { display: grid; gap: 13px; }
.invoice-upload-number { gap: 5px; }
.invoice-upload-icon { font-size: 26px; line-height: 1; color: var(--ikun-accent); }
.invoice-upload-form :deep(.ant-upload-text) { margin-top: 6px; }
.invoice-file {
  display: flex; align-items: center; gap: 10px; padding: 8px 10px;
  border: 1px solid var(--ikun-line); border-radius: var(--ikun-radius);
}
.invoice-file img { max-height: 44px; width: 60px; object-fit: contain; }
.invoice-file span { min-width: 0; overflow-wrap: anywhere; }
.invoice-file .ant-btn { margin-inline-start: auto; }
</style>
