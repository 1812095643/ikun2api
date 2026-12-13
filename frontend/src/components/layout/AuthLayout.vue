<script setup lang="ts">
import { onMounted } from 'vue'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import AuthMasthead from '@/components/auth/AuthMasthead.vue'
import AuthPanel from '@/components/auth/AuthPanel.vue'
import AuthSiteFooter from '@/components/auth/AuthSiteFooter.vue'
import { useI18n } from 'vue-i18n'
import { useLandingTheme } from '@/composables/useLandingTheme'
import { useAppStore } from '@/stores'
import '@/styles/auth-page.css'

defineProps<{
  title?: string
  description?: string
  accountMode?: 'login'
  tone?: 'mail' | 'success' | 'warning'
  recoveryStep?: 0 | 1 | 2 | 3
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { isDark, toggleTheme } = useLandingTheme()
const theme = { token: { fontFamily: 'var(--ikun-font-ui)', controlHeightLG: 46, borderRadiusLG: 12 } }

onMounted(() => {
  if (!appStore.publicSettingsLoaded) void appStore.fetchPublicSettings()
})
</script>

<template>
  <AntConfigProvider :theme="theme">
    <div class="ikun-auth-page" :class="{ 'is-auth-login': accountMode === 'login' }">
      <AuthMasthead :dark="isDark" @toggle-theme="toggleTheme" />

      <main class="auth-stage">
        <div v-if="title && accountMode !== 'login'" class="auth-account-scenery" aria-hidden="true"></div>
        <div class="auth-rail">
          <div v-if="accountMode === 'login'" class="auth-hero">
            <p class="auth-hero-title">
              {{ appStore.cachedPublicSettings?.site_subtitle?.trim() || t('auth.page.apiAccess') }}
            </p>
          </div>
          <div class="auth-card-slot">
            <div class="auth-content">
              <slot name="panel">
                <AuthPanel :title="title" :description="description" :tone="tone" :recovery-step="recoveryStep">
                  <slot />
                  <template v-if="$slots.footer" #footer><slot name="footer" /></template>
                </AuthPanel>
              </slot>
            </div>
          </div>
        </div>
      </main>
      <AuthSiteFooter />
    </div>
  </AntConfigProvider>
</template>
