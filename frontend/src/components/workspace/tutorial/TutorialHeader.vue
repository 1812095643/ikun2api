<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeftOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AppHeader from '@/components/layout/AppHeader.vue'
import Icon from '@/components/icons/Icon.vue'
import { useLandingTheme } from '@/composables/useLandingTheme'
import { useAuthStore } from '@/stores/auth'
import TutorialSearch from './TutorialSearch.vue'

const auth = useAuthStore()
const { t } = useI18n()
const { isDark, toggleTheme } = useLandingTheme()
const dashboard = computed(() => ({ name: auth.isAdmin ? 'AdminDashboard' : 'Dashboard' }))
const themeLabel = computed(() => t(isDark.value ? 'nav.lightMode' : 'nav.darkMode'))
</script>

<template>
  <AppHeader standalone-home="/tutorial" desktop :dark="isDark" class="tutorial-header">
    <template #breadcrumb>
      <div class="tutorial-header-tools">
        <span class="tutorial-header-label">新手教程</span>
        <TutorialSearch />
      </div>
    </template>
    <template #actions>
      <AntButton type="text" class="ikun-topbar-control" :title="themeLabel" :aria-label="themeLabel" @click="toggleTheme">
        <template #icon><Icon :name="isDark ? 'sun' : 'moon'" size="sm" aria-hidden="true" /></template>
      </AntButton>
      <RouterLink v-if="auth.isAuthenticated" :to="dashboard" custom v-slot="{ href, navigate }">
        <AntButton :href="href" class="tutorial-home-button" title="返回仪表盘" aria-label="返回仪表盘" @click="navigate">
          <template #icon><ArrowLeftOutlined aria-hidden="true" /></template>
          <span>返回仪表盘</span>
        </AntButton>
      </RouterLink>
      <template v-else>
        <AntButton type="text" href="/home" class="tutorial-home-button" title="返回首页" aria-label="返回首页">
          <template #icon><ArrowLeftOutlined aria-hidden="true" /></template><span>返回首页</span>
        </AntButton>
        <RouterLink :to="{ path: '/login', query: { redirect: $route.fullPath } }" custom v-slot="{ href, navigate }">
          <AntButton type="primary" :href="href" @click="navigate">登录</AntButton>
        </RouterLink>
      </template>
    </template>
  </AppHeader>
</template>
