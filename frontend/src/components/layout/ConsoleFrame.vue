<script setup lang="ts">
import { computed, defineAsyncComponent, provide, shallowRef, useId, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery, useMutationObserver } from '@vueuse/core'
import AntConfigProvider from 'ant-design-vue/es/config-provider'
import antTheme from 'ant-design-vue/es/theme'
import antZh from 'ant-design-vue/es/locale/zh_CN'
import antEn from 'ant-design-vue/es/locale/en_US'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import AnnouncementCenter from '@/components/common/AnnouncementCenter.vue'
import AnnouncementPopup from '@/components/common/AnnouncementPopup.vue'
import ConsolePageHeading from './ConsolePageHeading.vue'
import HeaderUtilities from './HeaderUtilities.vue'
import UserOnboarding from '@/components/Guide/UserOnboarding.vue'
import { useAppStore, useAuthStore } from '@/stores'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { OFFICIAL_VENDOR_STATUS, useOfficialVendorStatus } from '@/composables/useOfficialVendorStatus'
import '@/styles/console-frame.css'
import { useI18n } from 'vue-i18n'

defineOptions({ inheritAttrs: false })

const props = withDefaults(defineProps<{ active?: boolean; standalone?: boolean }>(), {
  active: true,
  standalone: false,
})
const { locale } = useI18n()

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const { menuVisible } = useMenuVisibility()
const showAnnouncementCenter = computed(() => props.active && authStore.isAuthenticated
  && !!authStore.user && menuVisible('/announcements'))
const officialStatus = useOfficialVendorStatus(computed(() => props.active && authStore.isAuthenticated))
provide(OFFICIAL_VENDOR_STATUS, officialStatus)
const { snapshot, vendors, unconfirmed, incidents, refreshing } = officialStatus
const OfficialVendorStatusDrawer = defineAsyncComponent(() => import('@/components/user/monitor/OfficialVendorStatusDrawer.vue'))
const drawerLoaded = shallowRef(false)
const drawerEntered = shallowRef(false)
let drawerTrigger: HTMLElement | undefined
const drawerOpen = computed(() => props.active && authStore.isAuthenticated
  && route.name === 'ChannelStatus' && route.query.official_status === '1')

watch(drawerOpen, open => {
  if (!open) {
    drawerEntered.value = false
    return
  }
  const focused = document.activeElement
  drawerTrigger = focused instanceof HTMLElement && focused !== document.body ? focused : undefined
  drawerLoaded.value = true
  officialStatus.ensureCurrent()
}, { immediate: true })

function closeOfficialStatus() {
  if (!drawerOpen.value) return
  const query = { ...route.query }
  delete query.official_status
  void router.replace({ query, hash: route.hash })
}

function onOfficialStatusTransition(open: boolean) {
  drawerEntered.value = open && drawerOpen.value
  if (open || drawerOpen.value) return
  const target = drawerTrigger?.isConnected ? drawerTrigger : document.querySelector<HTMLElement>('[data-tour="official-status"]')
  drawerTrigger = undefined
  target?.focus({ preventScroll: true })
}

const desktop = useMediaQuery('(min-width: 1024px)')
const mobileNavId = useId()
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
    fontFamily: 'var(--ikun-font-ui)',
    fontSize: 15,
    fontSizeSM: 14,
    fontSizeLG: 17,
    lineHeightSM: 1.5,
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
  <div v-bind="$attrs" :class="active ? 'ikun-console' : 'contents'" :inert="drawerEntered">
    <AntConfigProvider :theme="theme" :locale="locale.startsWith('zh') ? antZh : antEn" :auto-insert-space-in-button="false">
      <AppHeader v-if="active" :desktop="desktop" :mobile-nav-id="mobileNavId" :dark="dark" @toggle-theme="toggleTheme">
        <template #breadcrumb><ConsolePageHeading :group="navGroup" /></template>
        <template #announcements>
          <AnnouncementCenter v-if="showAnnouncementCenter && authStore.user" :key="authStore.user.id"
            :user-id="authStore.user.id" :mobile="!desktop" />
        </template>
      </AppHeader>
      <AppSidebar v-if="active" :desktop="desktop" :mobile-nav-id="mobileNavId" @group-change="navGroup = $event">
        <template #mobile-utilities><HeaderUtilities mobile :dark="dark" @toggle-theme="toggleTheme" /></template>
      </AppSidebar>
      <div :class="active ? 'ikun-console-body' : 'contents'" :inert="active && !desktop && appStore.mobileOpen">
        <component
          :is="standalone ? 'main' : 'div'"
          :class="active ? 'ikun-console-content' : 'contents'"
          :role="active && !standalone ? 'main' : undefined"
          :data-tour="active ? 'user-page-content' : undefined"
        >
          <slot />
        </component>
      </div>
      <AnnouncementPopup v-if="!showAnnouncementCenter" />
      <UserOnboarding v-if="!standalone && authStore.isAuthenticated" :available="active && !drawerOpen" />
      <OfficialVendorStatusDrawer v-if="drawerLoaded" :open="drawerOpen"
        :snapshot="snapshot" :vendors="vendors" :incidents="incidents" :unconfirmed="unconfirmed"
        :refreshing="refreshing" @refresh="officialStatus.refresh(true)" @close="closeOfficialStatus"
        @after-open-change="onOfficialStatusTransition" />
    </AntConfigProvider>
  </div>
</template>
