<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import InfiniteCanvasLink from '@/components/common/InfiniteCanvasLink.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import TutorialLink from '@/components/common/TutorialLink.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores'
import { DEFAULT_SITE_NAME } from '@/utils/branding'
import { sanitizeUrl } from '@/utils/url'

defineProps<{ dark: boolean }>()
defineEmits<{ toggleTheme: [] }>()

const { t } = useI18n()
const app = useAppStore()
const siteName = computed(() => app.cachedPublicSettings?.site_name || app.siteName || DEFAULT_SITE_NAME)
const siteLogo = computed(() => sanitizeUrl(app.cachedPublicSettings?.site_logo || app.siteLogo || '', { allowRelative: true, allowDataUrl: true }) || '/logo.svg')
const brandPath = computed(() => app.backendModeEnabled ? '/login' : '/')
</script>

<template>
  <header class="auth-masthead">
    <div class="auth-masthead-inner">
      <RouterLink :to="brandPath" class="auth-brand">
        <img :src="siteLogo" alt="" width="28" height="28" />
        <span>{{ siteName }}</span>
      </RouterLink>
      <nav v-if="!app.backendModeEnabled" class="auth-masthead-links" :aria-label="t('nav.navigationMenu')">
        <RouterLink to="/">{{ t('auth.page.homeLink') }}</RouterLink>
        <slot name="links" />
        <InfiniteCanvasLink />
        <TutorialLink><template #icon></template></TutorialLink>
      </nav>
      <div class="auth-masthead-actions">
        <LocaleSwitcher show-name class="auth-locale" />
        <AntButton type="text" class="auth-theme-toggle"
          :title="t(dark ? 'nav.lightMode' : 'nav.darkMode')"
          :aria-label="t(dark ? 'nav.lightMode' : 'nav.darkMode')"
          @click="$emit('toggleTheme')">
          <template #icon><Icon :name="dark ? 'sun' : 'moon'" size="sm" aria-hidden="true" /></template>
        </AntButton>
      </div>
    </div>
  </header>
</template>
