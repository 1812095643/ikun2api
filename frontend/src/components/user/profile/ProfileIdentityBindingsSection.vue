<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AntButton from 'ant-design-vue/es/button'
import AntTag from 'ant-design-vue/es/tag'
import {
  hasExplicitWeChatOAuthCapabilities,
  isWeChatWebOAuthEnabled,
  resolveWeChatOAuthStartStrict,
  type WeChatOAuthPublicSettings,
} from '@/api/auth'
import { startOAuthBinding, unbindAuthIdentity } from '@/api/user'
import Icon from '@/components/icons/Icon.vue'
import GitHubMark from '@/components/auth/GitHubMark.vue'
import GoogleMark from '@/components/auth/GoogleMark.vue'
import { useAppStore, useAuthStore } from '@/stores'
import type { User, UserAuthBindingStatus, UserAuthProvider } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'
import ProfileEmailBindingDialog from './ProfileEmailBindingDialog.vue'
import { getBindingStatusForUser, getDisplayableEmail } from './profileIdentity'

type BindableProvider = Exclude<UserAuthProvider, 'email'>

const props = withDefaults(
  defineProps<{
    user: User | null
    linuxdoEnabled?: boolean
    githubEnabled?: boolean
    googleEnabled?: boolean
    dingtalkEnabled?: boolean
    oidcEnabled?: boolean
    oidcProviderName?: string
    wechatEnabled?: boolean
    wechatOpenEnabled?: boolean
    wechatMpEnabled?: boolean
  }>(),
  {
    githubEnabled: false,
    googleEnabled: false,
    linuxdoEnabled: false,
    dingtalkEnabled: false,
    oidcEnabled: false,
    oidcProviderName: 'OIDC',
    wechatEnabled: false,
    wechatOpenEnabled: undefined,
    wechatMpEnabled: undefined,
  }
)

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()

const localUser = ref<User | null>(null)
const emailDialogOpen = ref(false)
const unbindingProvider = ref<BindableProvider | null>(null)
const startingProvider = ref<BindableProvider | null>(null)

watch(() => props.user, () => { localUser.value = null })

const currentUser = computed(() => localUser.value ?? props.user)
const emailBound = computed(() => getBindingStatus('email'))
const emailAddress = computed(() => getDisplayableEmail(currentUser.value))
const legacyBindingNoteKeys: Record<string, string> = {
  'You can unbind this sign-in method.': 'profile.authBindings.notes.canUnbind',
  'Bind another sign-in method before unbinding.':
    'profile.authBindings.notes.bindAnotherBeforeUnbind',
}

function resolveLegacyCompatibleWeChatSettings(
  settings: WeChatOAuthPublicSettings | null | undefined
): (WeChatOAuthPublicSettings & {
  wechat_oauth_open_enabled: boolean
  wechat_oauth_mp_enabled: boolean
}) | null {
  if (!settings) {
    return null
  }

  if (hasExplicitWeChatOAuthCapabilities(settings)) {
    return settings
  }

  if (typeof settings.wechat_oauth_enabled !== 'boolean') {
    return null
  }

  return {
    ...settings,
    wechat_oauth_open_enabled: settings.wechat_oauth_enabled,
    wechat_oauth_mp_enabled: settings.wechat_oauth_enabled,
  }
}

const wechatOAuthSettings = computed<WeChatOAuthPublicSettings | null>(() => {
  const cachedSettings = resolveLegacyCompatibleWeChatSettings(appStore.cachedPublicSettings)
  if (cachedSettings) {
    return cachedSettings
  }

  return resolveLegacyCompatibleWeChatSettings({
    wechat_oauth_enabled: props.wechatEnabled,
    wechat_oauth_open_enabled: props.wechatOpenEnabled,
    wechat_oauth_mp_enabled: props.wechatMpEnabled,
  })
})

const resolvedWeChatBinding = computed(() => resolveWeChatOAuthStartStrict(wechatOAuthSettings.value))

function getBindingStatus(provider: UserAuthProvider): boolean {
  return getBindingStatusForUser(currentUser.value, provider)
}

function getBindingDetails(provider: UserAuthProvider): UserAuthBindingStatus | null {
  const binding = currentUser.value?.auth_bindings?.[provider] ?? currentUser.value?.identity_bindings?.[provider]
  if (!binding || typeof binding === 'boolean') {
    return null
  }
  return binding
}

function oauthBindingItem(
  provider: BindableProvider,
  label: string,
  siteEnabled: boolean,
  availableHere = siteEnabled
) {
  const bound = getBindingStatus(provider)
  const details = getBindingDetails(provider)
  return {
    provider,
    label,
    bound,
    details,
    disabledBySite: !siteEnabled,
    canBind: !bound && siteEnabled && availableHere && (details?.can_bind ?? true),
    canUnbind: provider !== 'github' && provider !== 'google' && bound && details?.can_unbind === true,
  }
}

const providerItems = computed(() => [
  {
    provider: 'email' as const,
    label: t('profile.authBindings.providers.email'),
    bound: emailBound.value,
    disabledBySite: false,
    canBind: false,
    canUnbind: false,
    details: null,
  },
  oauthBindingItem('github', 'GitHub', props.githubEnabled),
  oauthBindingItem('google', 'Google', props.googleEnabled),
  oauthBindingItem('linuxdo', t('profile.authBindings.providers.linuxdo'), props.linuxdoEnabled),
  oauthBindingItem('dingtalk', t('profile.authBindings.providers.dingtalk'), props.dingtalkEnabled),
  oauthBindingItem(
    'oidc', t('profile.authBindings.providers.oidc', { providerName: props.oidcProviderName }), props.oidcEnabled
  ),
  oauthBindingItem(
    'wechat',
    t('profile.authBindings.providers.wechat'),
    isWeChatWebOAuthEnabled(wechatOAuthSettings.value),
    resolvedWeChatBinding.value.mode !== null
  ),
])

function providerInitial(provider: UserAuthProvider): string {
  if (provider === 'linuxdo') {
    return 'L'
  }
  if (provider === 'dingtalk') {
    return 'D'
  }
  if (provider === 'wechat') {
    return 'W'
  }
  if (provider === 'oidc') {
    return 'O'
  }
  return 'E'
}

function providerIconClass(provider: UserAuthProvider): string {
  if (provider === 'linuxdo') {
    return 'bg-orange-100 text-orange-600 dark:bg-orange-900/20 dark:text-orange-300'
  }
  if (provider === 'dingtalk') {
    return 'bg-blue-100 text-blue-600 dark:bg-blue-900/20 dark:text-blue-300'
  }
  if (provider === 'wechat') {
    return 'bg-green-100 text-green-600 dark:bg-green-900/20 dark:text-green-300'
  }
  if (provider === 'oidc') {
    return 'bg-sky-100 text-sky-600 dark:bg-sky-900/20 dark:text-sky-300'
  }
  return 'bg-primary-100 text-primary-600 dark:bg-primary-900/20 dark:text-primary-300'
}

function bindingCountLabel(details: UserAuthBindingStatus | null): string {
  if (!details || typeof details.bound_count !== 'number' || details.bound_count <= 1) {
    return ''
  }
  return t('profile.authBindings.boundCount', { count: details.bound_count })
}

function bindingNote(details: UserAuthBindingStatus | null): string {
  if (!details) {
    return ''
  }

  const noteKey = details.note_key?.trim() || legacyBindingNoteKeys[details.note?.trim() || ''] || ''
  if (noteKey) {
    const translated = t(noteKey)
    if (translated !== noteKey) {
      return translated
    }
  }

  return details.note?.trim() || ''
}

function hasBindingDetails(details: UserAuthBindingStatus | null): boolean {
  return Boolean(details && (details.display_name || details.subject_hint || bindingCountLabel(details) || bindingNote(details)))
}

async function startBinding(provider: UserAuthProvider): Promise<void> {
  if (provider === 'email' || startingProvider.value) {
    return
  }
  startingProvider.value = provider
  try {
    await startOAuthBinding(provider, {
      redirectTo: route.fullPath || '/profile',
      wechatOAuthSettings: provider === 'wechat' ? wechatOAuthSettings.value : null,
    })
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('profile.authBindings.oauthBindFailed')))
  } finally {
    startingProvider.value = null
  }
}

function applyUpdatedUser(user: User): void {
  localUser.value = user
  authStore.user = user
}

function handleEmailSaved(user: User): void {
  applyUpdatedUser(user)
  emailDialogOpen.value = false
}

async function handleUnbind(provider: BindableProvider, providerLabel: string): Promise<void> {
  unbindingProvider.value = provider
  try {
    const user = await unbindAuthIdentity(provider)
    applyUpdatedUser(user)
    appStore.showSuccess(t('profile.authBindings.unbindSuccess', { providerName: providerLabel }))
  } catch (error) {
    appStore.showError((error as { message?: string }).message || t('common.tryAgain'))
  } finally {
    unbindingProvider.value = null
  }
}

function handleUnbindForItem(provider: UserAuthProvider, providerLabel: string): void {
  if (provider === 'email') {
    return
  }
  void handleUnbind(provider, providerLabel)
}
</script>

<template>
  <section class="profile-bindings-panel">
    <header class="profile-section-head">
      <div>
        <h2 class="profile-section-title">{{ t('profile.authBindings.title') }}</h2>
        <p class="profile-section-description">{{ t('profile.authBindings.description') }}</p>
      </div>
    </header>
    <div class="profile-binding-list">
      <div v-for="item in providerItems" :key="item.provider" class="profile-binding-row">
        <div class="profile-binding-info">
          <div :class="['profile-binding-icon', providerIconClass(item.provider)]" aria-hidden="true">
            <Icon v-if="item.provider === 'email'" name="mail" size="sm" />
            <GitHubMark v-else-if="item.provider === 'github'" class="profile-binding-brand" />
            <GoogleMark v-else-if="item.provider === 'google'" class="profile-binding-brand" />
            <span v-else>{{ providerInitial(item.provider) }}</span>
          </div>
          <div class="profile-binding-main">
            <div class="profile-binding-name">
              <h3>{{ item.label }}</h3>
              <AntTag :data-testid="`profile-binding-${item.provider}-status`" :color="item.bound ? 'success' : undefined">
                {{ t(item.bound
                  ? 'profile.authBindings.status.bound'
                  : item.disabledBySite
                    ? 'profile.authBindings.status.disabled'
                    : 'profile.authBindings.status.notBound') }}
              </AntTag>
            </div>
            <p v-if="item.provider === 'email' && emailAddress" class="profile-binding-detail">{{ emailAddress }}</p>
            <div v-if="hasBindingDetails(item.details)" class="profile-binding-details">
              <p v-if="item.details?.display_name" class="profile-binding-detail">{{ item.details.display_name }}</p>
              <p v-if="item.details?.subject_hint">{{ item.details.subject_hint }}</p>
              <p v-if="bindingCountLabel(item.details)">{{ bindingCountLabel(item.details) }}</p>
              <p v-if="bindingNote(item.details)">{{ bindingNote(item.details) }}</p>
            </div>
          </div>
        </div>
        <div class="profile-form-actions profile-binding-actions">
          <AntButton
            v-if="item.provider === 'email'"
            data-testid="profile-binding-email-toggle"
            aria-haspopup="dialog"
            @click="emailDialogOpen = true"
          >
            {{ t(emailBound ? 'profile.authBindings.manageEmailAction' : 'profile.authBindings.confirmEmailBindAction') }}
          </AntButton>
          <AntButton
            v-if="item.canBind"
            :data-testid="`profile-binding-${item.provider}-action`"
            type="primary"
            :loading="startingProvider === item.provider"
            :disabled="startingProvider !== null && startingProvider !== item.provider"
            @click="startBinding(item.provider)"
          >
            {{ t('profile.authBindings.bindAction', { providerName: item.label }) }}
          </AntButton>
          <AntButton
            v-if="item.canUnbind"
            :data-testid="`profile-binding-${item.provider}-unbind`"
            :loading="unbindingProvider === item.provider"
            danger
            @click="handleUnbindForItem(item.provider, item.label)"
          >
            {{ t('profile.authBindings.unbindAction') }}
          </AntButton>
        </div>
      </div>
    </div>
    <ProfileEmailBindingDialog
      :open="emailDialogOpen"
      :bound="emailBound"
      :current-email="emailAddress"
      @close="emailDialogOpen = false"
      @saved="handleEmailSaved"
    />
  </section>
</template>
