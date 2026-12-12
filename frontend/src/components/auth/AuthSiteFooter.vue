<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ExportOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore } from '@/stores/app'

withDefaults(defineProps<{ showJoin?: boolean }>(), { showJoin: true })
const { t } = useI18n()
const app = useAppStore()
const { menuVisible } = useMenuVisibility()
const icpNumber = computed(() => app.cachedPublicSettings?.site_icp_number?.trim())
const exampleNumber = Math.floor(100000 + Math.random() * 900000)
</script>

<template>
  <footer class="auth-site-footer">
    <a v-if="icpNumber" class="auth-help-link" href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">
      {{ icpNumber }}
    </a>
    <span v-else class="auth-site-footer-example">{{ t('auth.page.icpExample', { number: exampleNumber }) }}</span>
    <RouterLink v-if="showJoin && !app.backendModeEnabled" to="/join" class="auth-help-link">
      {{ t('home.gateway.join') }}
    </RouterLink>
    <RouterLink v-if="!app.backendModeEnabled && menuVisible('/tutorial')" to="/tutorial/account"
      target="_blank" rel="noopener noreferrer" class="auth-help-link">
      {{ t('auth.page.accountHelp') }} <ExportOutlined aria-hidden="true" />
    </RouterLink>
  </footer>
</template>
