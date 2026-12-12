<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { BellOutlined, SafetyOutlined, UserOutlined } from '@ant-design/icons-vue'
import AntTabs, { TabPane as AntTabPane } from 'ant-design-vue/es/tabs'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileBalanceNotifyCard from '@/components/user/profile/ProfileBalanceNotifyCard.vue'
import ProfileIdentityBindingsSection from '@/components/user/profile/ProfileIdentityBindingsSection.vue'
import ProfileInfoCard from '@/components/user/profile/ProfileInfoCard.vue'
import ProfileSecurity from '@/components/user/profile/ProfileSecurity.vue'
import ProfileWebhookCard from '@/components/user/profile/ProfileWebhookCard.vue'
import { isWeChatWebOAuthEnabled } from '@/api/auth'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { PublicSettings } from '@/types'
import '@/styles/profile.css'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)
const fetchedSettings = shallowRef<PublicSettings | null>(null)
const settings = computed(() => fetchedSettings.value ?? appStore.cachedPublicSettings)
const notifyEnabled = computed(() => !!user.value && settings.value?.balance_low_notify_enabled === true)

const activeTab = computed(() => {
  const tab = route.query.tab
  if (tab === 'security' || (tab === 'notifications' && user.value)) return tab
  return 'profile'
})

function selectTab(key: string | number) {
  const query = { ...route.query }
  if (key === 'profile') delete query.tab
  else query.tab = String(key)
  void router.replace({ query, hash: route.hash })
}

onMounted(() => {
  void authStore.refreshUser().catch(error => console.error('Failed to refresh profile:', error))
  void appStore.fetchPublicSettings().then((value) => {
    fetchedSettings.value = value
  }).catch(error => console.error('Failed to load settings:', error))
})
</script>

<template>
  <AppLayout>
    <div class="profile-page" data-testid="profile-shell">
      <AntTabs
        class="profile-tabs"
        :active-key="activeTab"
        :tab-bar-gutter="22"
        @update:active-key="selectTab"
      >
        <AntTabPane key="profile">
          <template #tab><UserOutlined />{{ t('profile.tabs.profile') }}</template>
          <ProfileInfoCard
            :user="user"
            :contact-info="settings?.contact_info"
            :oidc-provider-name="settings?.oidc_oauth_provider_name || 'OIDC'"
            :site-name="appStore.siteName"
            :active="activeTab === 'profile'"
          >
            <template #bindings>
              <ProfileIdentityBindingsSection
                class="profile-surface profile-bindings"
                data-testid="profile-auth-bindings-panel"
                :user="user"
                :github-enabled="settings?.github_oauth_enabled"
                :google-enabled="settings?.google_oauth_enabled"
                :linuxdo-enabled="settings?.linuxdo_oauth_enabled"
                :dingtalk-enabled="settings?.dingtalk_oauth_enabled"
                :oidc-enabled="settings?.oidc_oauth_enabled"
                :oidc-provider-name="settings?.oidc_oauth_provider_name || 'OIDC'"
                :wechat-enabled="settings ? isWeChatWebOAuthEnabled(settings) : false"
                :wechat-open-enabled="settings?.wechat_oauth_open_enabled"
                :wechat-mp-enabled="settings?.wechat_oauth_mp_enabled"
              />
            </template>
          </ProfileInfoCard>
        </AntTabPane>

        <AntTabPane key="security">
          <template #tab><SafetyOutlined />{{ t('profile.tabs.security') }}</template>
          <ProfileSecurity :active="activeTab === 'security'" :passkey-enabled="settings?.passkey_enabled === true" />
        </AntTabPane>

        <AntTabPane v-if="user" key="notifications">
          <template #tab><BellOutlined />{{ t('profile.tabs.notifications') }}</template>
          <div class="profile-notifications" :class="{ 'profile-notifications--webhook-only': !notifyEnabled }">
            <ProfileBalanceNotifyCard
              v-if="notifyEnabled"
              class="profile-surface"
              :enabled="user.balance_notify_enabled ?? true"
              :threshold="user.balance_notify_threshold"
              :extra-emails="user.balance_notify_extra_emails ?? []"
              :system-default-threshold="settings?.balance_low_notify_threshold ?? 0"
              :user-email="user.email"
            />
            <ProfileWebhookCard
              :key="user.id"
              :site-enabled="notifyEnabled"
              :balance-enabled="user.balance_notify_enabled ?? true"
            />
          </div>
        </AntTabPane>
      </AntTabs>
    </div>
  </AppLayout>
</template>
