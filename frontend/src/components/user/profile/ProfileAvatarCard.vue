<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { DeleteOutlined, EditOutlined, EllipsisOutlined, LoadingOutlined, SnippetsOutlined } from '@ant-design/icons-vue'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuItem } from 'ant-design-vue/es/menu'
import AntTooltip from 'ant-design-vue/es/tooltip'
import { useI18n } from 'vue-i18n'
import { userAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { User } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import { getDisplayableEmail } from './profileIdentity'

const props = withDefaults(defineProps<{
  user: User | null
  active?: boolean
  disabled?: boolean
}>(), {
  active: true,
  disabled: false,
})

const emit = defineEmits<{ busyChange: [busy: boolean] }>()
const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()

const targetAvatarUploadBytes = 20 * 1024
const avatarScaleSteps = [1, 0.92, 0.84, 0.76, 0.68, 0.6, 0.52, 0.44, 0.36]
const avatarQualitySteps = [0.92, 0.84, 0.76, 0.68, 0.6, 0.52, 0.44, 0.36]
const avatarDraft = ref('')
const avatarSaving = ref(false)
const avatarFile = ref<HTMLInputElement | null>(null)
const avatarTrigger = ref<HTMLButtonElement | null>(null)
const menuOpen = ref(false)

const displayName = computed(() => props.user?.username?.trim() || getDisplayableEmail(props.user) || t('profile.user'))
const avatarInitial = computed(() => displayName.value.charAt(0).toUpperCase() || 'U')
const avatarPreviewUrl = computed(() => avatarDraft.value.trim() || props.user?.avatar_url?.trim() || '')

watch(
  () => props.user?.avatar_url,
  () => {
    avatarDraft.value = ''
  }
)

function normalizeUploadedAvatar(value: string): string | null {
  const normalized = value.trim()
  if (!normalized) {
    return null
  }

  if (!/^data:image\/[a-zA-Z0-9.+-]+;base64,/i.test(normalized)) {
    appStore.showError(t('profile.avatar.uploadRequired'))
    return null
  }

  return normalized
}

function readFileAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '')
    reader.onerror = () => reject(reader.error ?? new Error('avatar_read_failed'))
    reader.readAsDataURL(file)
  })
}

function loadImage(dataURL: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image()
    image.onload = () => resolve(image)
    image.onerror = () => reject(new Error(t('profile.avatar.readFailed')))
    image.src = dataURL
  })
}

function canvasToBlob(canvas: HTMLCanvasElement, type: string, quality: number): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (!blob) {
        reject(new Error(t('profile.avatar.compressFailed')))
        return
      }
      resolve(blob)
    }, type, quality)
  })
}

async function compressAvatarFile(file: File): Promise<File> {
  const sourceDataURL = await readFileAsDataURL(file)
  const image = await loadImage(sourceDataURL)
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  if (!ctx) {
    throw new Error(t('profile.avatar.compressFailed'))
  }

  for (const scale of avatarScaleSteps) {
    const width = Math.max(1, Math.round(image.naturalWidth * scale))
    const height = Math.max(1, Math.round(image.naturalHeight * scale))
    canvas.width = width
    canvas.height = height
    ctx.clearRect(0, 0, width, height)
    ctx.drawImage(image, 0, 0, width, height)

    for (const quality of avatarQualitySteps) {
      const blob = await canvasToBlob(canvas, 'image/webp', quality)
      if (blob.size <= targetAvatarUploadBytes) {
        const fileName = file.name.replace(/\.[^.]+$/, '') || 'avatar'
        return new File([blob], `${fileName}.webp`, { type: 'image/webp' })
      }
    }
  }

  throw new Error(t('profile.avatar.compressTooLarge'))
}

async function prepareAvatarUpload(file: File): Promise<File> {
  if (!file.type.startsWith('image/')) {
    throw new Error(t('profile.avatar.invalidType'))
  }
  if (file.type === 'image/gif') {
    if (file.size > targetAvatarUploadBytes) {
      throw new Error(t('profile.avatar.gifTooLarge'))
    }
    return file
  }
  if (file.size <= targetAvatarUploadBytes) {
    return file
  }
  return compressAvatarFile(file)
}

function openFilePicker() {
  if (props.user && !props.disabled && !avatarSaving.value) avatarFile.value?.click()
}

async function handleAvatarFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) await saveImage(file)
}

async function saveImage(file: File) {
  if (!props.active || !props.user || props.disabled || avatarSaving.value) return
  avatarSaving.value = true
  emit('busyChange', true)
  try {
    const preparedFile = await prepareAvatarUpload(file)
    const normalized = normalizeUploadedAvatar(await readFileAsDataURL(preparedFile))
    if (!normalized) return
    avatarDraft.value = normalized
    const updated = await userAPI.updateProfile({ avatar_url: normalized })
    authStore.user = updated
    avatarDraft.value = updated.avatar_url?.trim() || ''
    appStore.showSuccess(t('profile.avatar.saveSuccess'))
  } catch (error: unknown) {
    avatarDraft.value = ''
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    avatarSaving.value = false
    emit('busyChange', false)
  }
}

function handlePaste(event: ClipboardEvent) {
  if (!props.active || props.disabled || avatarSaving.value || !props.user) return
  const file = Array.from(event.clipboardData?.files ?? []).find(item => item.type.startsWith('image/'))
    ?? Array.from(event.clipboardData?.items ?? []).find(item => item.kind === 'file' && item.type.startsWith('image/'))?.getAsFile()
  if (!file) return
  event.preventDefault()
  void saveImage(file)
}

async function pasteImage() {
  if (!props.user || props.disabled || avatarSaving.value) return
  try {
    const items = await navigator.clipboard.read()
    for (const item of items) {
      const imageType = item.types.find(type => type.startsWith('image/'))
      if (!imageType) continue
      const blob = await item.getType(imageType)
      await saveImage(new File([blob], 'clipboard-avatar', { type: imageType }))
      return
    }
    appStore.showError(t('profile.avatar.clipboardEmpty'))
  } catch {
    avatarTrigger.value?.focus()
    appStore.showError(t('profile.avatar.pasteHint'))
  }
}

async function handleAvatarDelete() {
  if (!props.user?.avatar_url || props.disabled || avatarSaving.value) return
  avatarSaving.value = true
  emit('busyChange', true)
  try {
    const updated = await userAPI.updateProfile({ avatar_url: '' })
    authStore.user = updated
    avatarDraft.value = ''
    appStore.showSuccess(t('profile.avatar.deleteSuccess'))
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    avatarSaving.value = false
    emit('busyChange', false)
  }
}
</script>

<template>
  <div class="profile-avatar-editor" @paste="handlePaste">
    <input
      ref="avatarFile"
      data-testid="profile-avatar-file-input"
      type="file"
      accept="image/*"
      class="sr-only"
      tabindex="-1"
      @change="handleAvatarFileChange"
    >
    <AntTooltip :title="t('profile.avatar.uploadHint')">
      <button
        ref="avatarTrigger"
        type="button"
        class="profile-avatar-trigger profile-edit-trigger"
        :disabled="disabled || avatarSaving || !user"
        :aria-label="t('profile.avatar.editAction')"
        :aria-busy="avatarSaving"
        @click="openFilePicker"
      >
        <span class="profile-avatar-preview">
          <img v-if="avatarPreviewUrl" data-testid="profile-avatar-preview" :src="avatarPreviewUrl" alt="" class="profile-avatar-image">
          <span v-else>{{ avatarInitial }}</span>
          <span v-if="avatarSaving" class="profile-avatar-loading"><LoadingOutlined spin /></span>
        </span>
        <span class="profile-edit-link"><EditOutlined />{{ t('profile.avatar.editAction') }}</span>
      </button>
    </AntTooltip>
    <AntDropdown
      v-model:open="menuOpen"
      :trigger="['click']"
      :disabled="disabled || avatarSaving || !user"
      placement="bottomLeft"
      :auto-focus="true"
    >
      <button
        type="button"
        class="profile-avatar-menu profile-edit-trigger"
        :class="{ 'is-open': menuOpen }"
        :aria-label="t('profile.avatar.moreActions')"
        :aria-expanded="menuOpen"
        :disabled="disabled || avatarSaving || !user"
        aria-haspopup="menu"
      ><EllipsisOutlined aria-hidden="true" /></button>
      <template #overlay>
        <AntMenu :selectable="false">
          <MenuItem key="paste" @click="pasteImage">
            <template #icon><SnippetsOutlined /></template>
            {{ t('profile.avatar.pasteAction') }}
          </MenuItem>
          <MenuItem v-if="user?.avatar_url" key="delete" danger data-testid="profile-avatar-delete" @click="handleAvatarDelete">
            <template #icon><DeleteOutlined /></template>
            {{ t('common.delete') }}
          </MenuItem>
        </AntMenu>
      </template>
    </AntDropdown>
  </div>
</template>
