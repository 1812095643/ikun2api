<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CustomerServiceOutlined, LinkOutlined, MailOutlined } from '@ant-design/icons-vue'
import AntTag from 'ant-design-vue/es/tag'
import ProfileAvatarCard from '@/components/user/profile/ProfileAvatarCard.vue'
import ProfileEditForm from '@/components/user/profile/ProfileEditForm.vue'
import ProfileAccountSummary from './ProfileAccountSummary.vue'
import { getDisplayableEmail } from './profileIdentity'
import type { User, UserAuthProvider, UserProfileSourceContext } from '@/types'

const props = withDefaults(defineProps<{
  user: User | null
  contactInfo?: string
  oidcProviderName?: string
  siteName?: string
  active?: boolean
}>(), {
  oidcProviderName: 'OIDC',
  active: true,
})

const { t } = useI18n()
const avatarBusy = shallowRef(false)
const usernameBusy = shallowRef(false)
const email = computed(() => getDisplayableEmail(props.user))

const providerLabels = computed<Record<UserAuthProvider, string>>(() => ({
  email: t('profile.authBindings.providers.email'),
  linuxdo: t('profile.authBindings.providers.linuxdo'),
  dingtalk: t('profile.authBindings.providers.dingtalk'),
  oidc: t('profile.authBindings.providers.oidc', { providerName: props.oidcProviderName }),
  wechat: t('profile.authBindings.providers.wechat'),
  github: 'GitHub',
  google: 'Google'
}))


function normalizeProvider(value: string): UserAuthProvider | null {
  const normalized = value.trim().toLowerCase()
  if (
    normalized === 'email' ||
    normalized === 'linuxdo' ||
    normalized === 'dingtalk' ||
    normalized === 'wechat' ||
    normalized === 'github' ||
    normalized === 'google'
  ) {
    return normalized
  }
  if (normalized === 'oidc' || normalized.startsWith('oidc:') || normalized.startsWith('oidc/')) {
    return 'oidc'
  }
  return null
}

function readObjectString(source: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const value = source[key]
    if (typeof value === 'string' && value.trim()) {
      return value.trim()
    }
  }
  return ''
}

function resolveThirdPartySource(
  rawSource: string | UserProfileSourceContext | null | undefined
): { provider: UserAuthProvider; label: string } | null {
  if (!rawSource) {
    return null
  }

  if (typeof rawSource === 'string') {
    const provider = normalizeProvider(rawSource)
    if (!provider || provider === 'email') {
      return null
    }
    return {
      provider,
      label: providerLabels.value[provider]
    }
  }

  const sourceRecord = rawSource as Record<string, unknown>
  const provider = normalizeProvider(
    readObjectString(sourceRecord, 'provider', 'source', 'provider_type', 'auth_provider')
  )
  if (!provider || provider === 'email') {
    return null
  }

  const explicitLabel = readObjectString(
    sourceRecord,
    'provider_label',
    'label',
    'provider_name',
    'providerName'
  )

  return {
    provider,
    label: explicitLabel || providerLabels.value[provider]
  }
}

const sourceHints = computed(() => {
  const currentUser = props.user
  if (!currentUser) {
    return []
  }

  const hints: Array<{ key: string; text: string }> = []
  const avatarSource = resolveThirdPartySource(
    currentUser.profile_sources?.avatar ?? currentUser.avatar_source
  )
  const usernameSource = resolveThirdPartySource(
    currentUser.profile_sources?.username ??
      currentUser.profile_sources?.display_name ??
      currentUser.profile_sources?.nickname ??
      currentUser.display_name_source ??
      currentUser.username_source ??
      currentUser.nickname_source
  )

  if (avatarSource) {
    hints.push({
      key: 'avatar',
      text: t('profile.authBindings.source.avatar', { providerName: avatarSource.label })
    })
  }

  if (usernameSource) {
    hints.push({
      key: 'username',
      text: t('profile.authBindings.source.username', { providerName: usernameSource.label })
    })
  }

  return hints
})
</script>

<template>
  <div class="profile-overview">
    <div class="profile-stack">
      <section class="profile-surface" data-testid="profile-basics-panel" aria-labelledby="profile-basics-heading">
        <header class="profile-section-head">
          <h2 id="profile-basics-heading" class="profile-section-title">{{ t('profile.basicsTitle') }}</h2>
        </header>
        <div class="profile-basics">
          <ProfileAvatarCard :user="user" :active="active" :disabled="usernameBusy" @busy-change="avatarBusy = $event" />
          <div class="profile-identity">
            <div class="profile-identity-heading">
              <ProfileEditForm
                :initial-username="user?.username || ''"
                :disabled="avatarBusy || !user"
                @busy-change="usernameBusy = $event"
              />
              <span v-if="user" class="profile-identity-tags">
                <AntTag :color="user.role === 'admin' ? 'blue' : undefined">
                  {{ user.role === 'admin' ? t('profile.administrator') : t('profile.user') }}
                </AntTag>
                <AntTag :color="user.status === 'active' ? 'success' : 'error'">
                  {{ user.status === 'active' ? t('common.active') : t('common.disabled') }}
                </AntTag>
              </span>
            </div>
            <p v-if="email" class="profile-identity-email">
              <MailOutlined aria-hidden="true" />
              <span><span class="sr-only">{{ t('profile.authBindings.providers.email') }} </span>{{ email }}</span>
            </p>
            <div v-if="sourceHints.length" class="profile-source-hints">
              <span v-for="hint in sourceHints" :key="hint.key"><LinkOutlined /> {{ hint.text }}</span>
            </div>
          </div>
        </div>
      </section>
      <slot name="bindings" />
    </div>

    <div class="profile-stack">
      <ProfileAccountSummary :user="user" :site-name="siteName" :active="active" />
      <section v-if="contactInfo" class="profile-surface">
        <header class="profile-section-head">
          <h2 class="profile-section-title"><CustomerServiceOutlined /> {{ t('common.contactSupport') }}</h2>
        </header>
        <p class="profile-support">{{ contactInfo }}</p>
      </section>
    </div>
  </div>
</template>
