<script setup lang="ts">
import { onScopeDispose, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ modelValue: string[]; label: string }>()
const emit = defineEmits<{ 'update:modelValue': [images: string[]]; busy: [active: boolean] }>()
const { t } = useI18n()
const maxCount = 6
const maxSize = 256 * 1024
const formats = ['image/png', 'image/jpeg', 'image/webp']
const loading = shallowRef(false)
const error = shallowRef('')
const fileInput = ref<HTMLInputElement>()
const readers = new Set<FileReader>()
let disposed = false

function readImage(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    readers.add(reader)
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = reader.onabort = () => reject(new Error('Unable to read image'))
    reader.onloadend = () => readers.delete(reader)
    reader.readAsDataURL(file)
  })
}

async function upload(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (!files.length || loading.value) return
  error.value = ''
  if (props.modelValue.length + files.length > maxCount) {
    error.value = t('supportContacts.limitPerType')
    return
  }
  if (files.some(file => !formats.includes(file.type) || file.size > maxSize)) {
    error.value = t('supportContacts.imageFormat')
    return
  }
  loading.value = true
  emit('busy', true)
  try {
    const images = await Promise.all(files.map(readImage))
    if (!disposed) emit('update:modelValue', [...props.modelValue, ...images])
  } catch {
    if (!disposed) error.value = t('common.fileReadFailed')
  } finally {
    loading.value = false
    if (!disposed) emit('busy', false)
  }
}

function remove(index: number) {
  error.value = ''
  emit('update:modelValue', props.modelValue.filter((_, position) => position !== index))
}

onScopeDispose(() => {
  disposed = true
  readers.forEach(reader => reader.abort())
  if (loading.value) emit('busy', false)
})
</script>

<template>
  <div class="min-w-0 space-y-2">
    <p class="text-xs font-medium text-gray-600 dark:text-dark-300">{{ label }}</p>
    <ul v-if="modelValue.length" class="flex flex-wrap gap-2">
      <li v-for="(image, index) in modelValue" :key="index" class="relative">
        <img :src="image" :alt="label + ' ' + (index + 1)" class="h-16 w-16 rounded-lg border border-gray-200 bg-white p-1 object-contain dark:border-dark-600" />
        <AntButton type="default" size="small" shape="circle" danger class="settings-icon-button qr-remove"
          :disabled="loading" :aria-label="t('supportContacts.removeImage', { label, number: index + 1 })" @click="remove(index)">
          <template #icon><Icon name="x" size="xs" /></template>
        </AntButton>
      </li>
    </ul>
    <template v-if="modelValue.length < maxCount">
      <input ref="fileInput" type="file" :accept="formats.join(',')" :disabled="loading" multiple class="hidden" @change="upload" />
      <AntButton size="small" class="settings-icon-button" :loading="loading" :aria-label="t('supportContacts.uploadFor', { label })"
        @click="fileInput?.click()"><template #icon><Icon name="upload" size="sm" /></template>{{ t('common.upload') }}</AntButton>
    </template>
    <AntAlert v-if="error" type="error" show-icon :message="error" />
  </div>
</template>
