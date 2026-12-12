<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import { ArrowRightOutlined } from '@ant-design/icons-vue'
import AuthMasthead from '@/components/auth/AuthMasthead.vue'
import AuthSiteFooter from '@/components/auth/AuthSiteFooter.vue'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useLandingTheme } from '@/composables/useLandingTheme'
import { useAppStore, useAuthStore } from '@/stores'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import '@/styles/auth-page.css'

const app = useAppStore()
const auth = useAuthStore()
const { t } = useI18n()
const { isDark, toggleTheme } = useLandingTheme()
const { menuVisible } = useMenuVisibility()
const site = computed(() => app.cachedPublicSettings?.site_name || app.siteName || DEFAULT_SITE_NAME)
const application = '/tickets?intent=subsite'
const steps = ['plan', 'scope', 'launch']
</script>

<template>
  <div class="ikun-auth-page partner-page">
    <AuthMasthead :dark="isDark" @toggle-theme="toggleTheme" />
    <main>
      <img src="@/assets/landing/gateway-flight.webp" width="1224" height="355" alt="" />
      <h1>{{ t('home.gateway.joinTitle') }}</h1>
      <p class="partner-lead">{{ t('home.gateway.joinLead') }}</p>
      <p>{{ t('home.gateway.joinIntro', { site }) }}</p>
      <ol>
        <li v-for="(step, index) in steps" :key="step">
          <h2><span aria-hidden="true">0{{ index + 1 }}</span>{{ t('home.gateway.' + step) }}</h2>
          <p>{{ t('home.gateway.' + step + 'Text') }}</p>
        </li>
      </ol>
      <template v-if="!app.backendModeEnabled && menuVisible('/tickets')">
        <RouterLink v-slot="{ href, navigate }" custom :to="auth.isAuthenticated ? application : { path: '/login', query: { redirect: application } }">
          <AntButton type="primary" size="large" :href="href" @click="navigate">
            {{ t(auth.isAuthenticated ? 'home.gateway.apply' : 'home.gateway.applyGuest') }} <ArrowRightOutlined />
          </AntButton>
        </RouterLink>
        <p class="partner-note">{{ t('home.gateway.applicationNote') }}</p>
      </template>
      <p v-else>{{ t('home.gateway.unavailable') }} {{ app.contactInfo }}</p>
    </main>
    <AuthSiteFooter :show-join="false" />
  </div>
</template>

<style scoped>
.partner-page { position: relative; text-align: center; }
.partner-page::before {
  position: absolute;
  inset: 0;
  z-index: -1;
  content: '';
  pointer-events: none;
  background: url('../../assets/landing/gateway-grid.png') center / 176px 176px;
  opacity: .12;
}
main { width: min(100%, 1040px); margin: auto; padding: 18px 28px 44px; overflow-wrap: anywhere; }
img { display: block; width: 100%; height: auto; max-height: 26svh; object-fit: contain; margin: 0 auto; }
h1 { font-size: 48px; font-weight: 700; margin: 0; line-height: 1.3; }
.partner-lead { font-size: 20px; color: var(--auth-ink); margin-top: 14px; }
p { color: var(--auth-muted); line-height: 1.75; margin: 8px 0 0; font-size: 15px; }
ol { display: grid; grid-template-columns: repeat(3, 1fr); padding: 0; list-style: none; text-align: start; margin: 42px auto; }
li { padding: 0 24px; }
li + li { border-inline-start: 1px solid var(--auth-input-edge); }
h2 { font-size: 19px; font-weight: 650; margin: 0; }
h2 span { margin-inline-end: 10px; font-size: 16px; color: var(--auth-accent); }
.ant-btn { display: inline-flex; align-items: center; justify-content: center; border-radius: 24px; height: 46px; padding-inline: 24px; }
.partner-note { font-size: 13px; margin-top: 14px; }
@media (max-width: 740px) {
  main { padding: 16px 22px 32px; }
  h1 { font-size: 34px; }
  .partner-lead { font-size: 18px; }
  ol { grid-template-columns: 1fr; gap: 20px; margin: 28px auto; max-width: 420px; }
  li { padding: 0; }
  li + li { border: none; }
  h2 { font-size: 17px; }
  p { font-size: 14px; margin-top: 4px; }
}
</style>
