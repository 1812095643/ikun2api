<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import WorkspaceDialog from '@/components/workspace/WorkspaceDialog.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ number?: string | null; busy: boolean; error: string }>()
const emit = defineEmits<{ close: []; submit: [number: string, file: File] }>()
const { t } = useI18n()
const number = ref(props.number ?? '')
const file = ref<File>()
const localError = ref('')
const image = ref('')
const drag = ref(false)
const fileInput = ref<HTMLInputElement>()
const formats = new Set(['application/pdf', 'image/png', 'image/jpeg', 'image/webp'])

function remove() {
  if (image.value) URL.revokeObjectURL(image.value)
  image.value = ''
  file.value = undefined
  if (fileInput.value) fileInput.value.value = ''
}
onBeforeUnmount(remove)

function select(files: File[]) {
  if (props.busy) return
  const candidate = files[0]
  if (files.length !== 1 || !candidate || !(formats.has(candidate.type) || (!candidate.type && /\.(pdf|png|jpe?g|webp)$/i.test(candidate.name))) || !candidate.size || candidate.size > 8 * 1024 * 1024) {
    localError.value = t('invoices.oneFile')
    return
  }
  remove()
  localError.value = ''
  file.value = candidate
  if (candidate.type.startsWith('image/')) image.value = URL.createObjectURL(candidate)
}

function onPaste(event: ClipboardEvent) {
  const clipboard = event.clipboardData
  const files = Array.from(clipboard?.files ?? [])
  if (!files.length && clipboard) {
    for (const item of Array.from(clipboard.items)) {
      const file = item.kind === 'file' ? item.getAsFile() : null
      if (file) files.push(file)
    }
  }
  if (!files.length) return
  event.preventDefault()
  select(files)
}

function onDrop(event: DragEvent) {
  drag.value = false
  select(Array.from(event.dataTransfer?.files ?? []))
}

function submit() {
  if (file.value && number.value.trim() && !props.busy) emit('submit', number.value.trim(), file.value)
}
</script>

<template>
  <WorkspaceDialog :open="true" :busy="busy" :title="t('invoices.upload')" @update:open="emit('close')" @paste="onPaste">
    <form id="invoice-upload" class="space-y-4" @submit.prevent="submit">
      <label class="block"><span class="input-label">{{ t('invoices.billNumber') }}</span>
        <input v-model.trim="number" class="input font-mono" required maxlength="64" />
      </label>
      <div tabindex="0" class="rounded-xl border border-dashed px-4 py-6 text-center outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
        :class="drag ? 'border-primary-500 bg-primary-500/10' : 'border-gray-300 dark:border-dark-500'"
        @dragover.prevent="drag = true" @dragleave="drag = false" @drop.prevent="onDrop">
        <div v-if="file" class="space-y-2">
          <img v-if="image" :src="image" alt="" class="mx-auto max-h-28 max-w-full rounded object-contain" />
          <p class="break-all text-sm font-medium">{{ file.name }}</p>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="remove">{{ t('invoices.remove') }}</button>
        </div>
        <template v-else>
          <Icon name="upload" size="md" class="mx-auto text-gray-400" />
          <p class="mt-2 text-sm">{{ t('invoices.dropFile') }}</p>
          <button type="button" class="btn btn-secondary btn-sm mt-3" :disabled="busy" @click="fileInput?.click()">{{ t('invoices.pickFile') }}</button>
        </template>
        <input ref="fileInput" class="hidden" type="file" accept=".pdf,.png,.jpg,.jpeg,.webp" @change="select(Array.from(($event.target as HTMLInputElement).files ?? []))" />
      </div>
      <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('invoices.fileHint') }}</p>
      <p v-if="localError || error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ localError || error }}</p>
    </form>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="invoice-upload" class="btn btn-primary" :disabled="busy || !file || !number">{{ t('invoices.upload') }}</button>
      </div>
    </template>
  </WorkspaceDialog>
</template>
