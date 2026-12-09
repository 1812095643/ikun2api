<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import antTheme from 'ant-design-vue/es/theme'
import antZh from 'ant-design-vue/es/locale/zh_CN'
import antEn from 'ant-design-vue/es/locale/en_US'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import ConsolePageHeading from './ConsolePageHeading.vue'
import '@/styles/console-frame.css'
import { useI18n } from 'vue-i18n'

defineOptions({ inheritAttrs: false })

const props = withDefaults(defineProps<{ active?: boolean; standalone?: boolean }>(), {
  active: true,
  standalone: false,
})
const { locale } = useI18n()

const navGroup = shallowRef('')
const root = document.documentElement
const dark = shallowRef(root.classList.contains('dark'))
useMutationObserver(root, () => {
  dark.value = root.classList.contains('dark')
}, { attributes: true, attributeFilter: ['class'] })

const theme = computed(() => ({
  algorithm: dark.value ? antTheme.darkAlgorithm : antTheme.defaultAlgorithm,
  token: {
    colorPrimary: '#1677ff',
    borderRadius: 6,
    ...(props.active ? { fontFamily: 'var(--ikun-font-ui)' } : {}),
  },
}))

function toggleTheme() {
  const next = !dark.value
  root.classList.toggle('dark', next)
  dark.value = next
  try {
    localStorage.setItem('theme', next ? 'dark' : 'light')
  } catch {
    // 浏览器限制存储时仍可在当前会话切换主题。
  }
}
</script>

<template>
  <div v-bind="$attrs" :class="active ? 'ikun-console' : 'contents'">
    <AntConfigProvider :theme="theme" :locale="locale.startsWith('zh') ? antZh : antEn" :auto-insert-space-in-button="false">
      <AppHeader v-if="active" :dark="dark" @toggle-theme="toggleTheme">
        <template #breadcrumb><ConsolePageHeading :group="navGroup" /></template>
      </AppHeader>
      <AppSidebar v-if="active" @group-change="navGroup = $event" />
      <div :class="active ? 'ikun-console-body' : 'contents'">
        <component
          :is="standalone ? 'main' : 'div'"
          :class="active ? 'ikun-console-content' : 'contents'"
          :role="active && !standalone ? 'main' : undefined"
          :data-tour="active ? 'user-page-content' : undefined"
        >
          <slot />
        </component>
      </div>
    </AntConfigProvider>
  </div>
</template>
