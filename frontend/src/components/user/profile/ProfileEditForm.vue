<script setup lang="ts">
import { nextTick, shallowRef } from 'vue'
import { EditOutlined } from '@ant-design/icons-vue'
import AntInput from 'ant-design-vue/es/input'
import AntButton from 'ant-design-vue/es/button'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { userAPI } from '@/api'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  initialUsername: string
  disabled?: boolean
}>()
const emit = defineEmits<{ busyChange: [busy: boolean] }>()
const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const username = shallowRef('')
const editing = shallowRef(false)
const loading = shallowRef(false)
const input = shallowRef<{ focus: () => void } | null>(null)
const nameTrigger = shallowRef<HTMLButtonElement | null>(null)

async function startEditing() {
  if (props.disabled || loading.value) return
  username.value = props.initialUsername
  editing.value = true
  await nextTick()
  input.value?.focus()
}

async function stopEditing() {
  editing.value = false
  await nextTick()
  nameTrigger.value?.focus({ preventScroll: true })
}

function cancelEditing() {
  if (!loading.value) void stopEditing()
}

async function handleUpdateProfile() {
  if (props.disabled || loading.value) return
  const value = username.value.trim()
  if (!value) {
    appStore.showError(t('profile.usernameRequired'))
    return
  }
  if (value === props.initialUsername) {
    await stopEditing()
    return
  }
  loading.value = true
  emit('busyChange', true)
  try {
    authStore.user = await userAPI.updateProfile({ username: value })
    await stopEditing()
    appStore.showSuccess(t('profile.updateSuccess'))
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('profile.updateFailed')))
  } finally {
    loading.value = false
    emit('busyChange', false)
  }
}
</script>

<template>
  <div class="profile-name-editor">
    <form v-if="editing" class="profile-name-form" @submit.prevent="handleUpdateProfile" @keydown.esc.prevent.stop="cancelEditing">
      <AntInput
        id="username"
        ref="input"
        v-model:value="username"
        :maxlength="100"
        :aria-label="t('profile.username')"
        :placeholder="t('profile.enterUsername')"
        :disabled="loading || disabled"
        autocomplete="nickname"
      />
      <AntButton html-type="submit" type="primary" :loading="loading" :disabled="disabled || !username.trim()">
        {{ t('common.save') }}
      </AntButton>
      <AntButton type="text" :disabled="loading" @click="cancelEditing">{{ t('common.cancel') }}</AntButton>
    </form>
    <button v-else ref="nameTrigger" type="button" class="profile-name-display profile-edit-trigger" :disabled="disabled" @click="startEditing">
      <strong class="profile-display-name">{{ initialUsername || t('profile.user') }}</strong>
      <span class="profile-edit-link"><EditOutlined />{{ t('profile.editUsername') }}</span>
    </button>
  </div>
</template>
