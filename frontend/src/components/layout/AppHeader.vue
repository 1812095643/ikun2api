<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { LayoutHeader } from 'ant-design-vue/es/layout'
import AntButton from 'ant-design-vue/es/button'
import HeaderBalancePopover from './HeaderBalancePopover.vue'
import HeaderUtilities from './HeaderUtilities.vue'
import OfficialVendorStatusButton from '@/components/user/monitor/OfficialVendorStatusButton.vue'
import { useAppStore, useAuthStore, useAnnouncementStore } from '@/stores'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { DEFAULT_SITE_NAME } from '@/utils/branding'

const props = defineProps<{ dark: boolean; desktop: boolean; mobileNavId?: string; standaloneHome?: string }>()
const emit = defineEmits<{ toggleTheme: [] }>()

const { t } = useI18n()
const { menuVisible } = useMenuVisibility()
const appStore = useAppStore()
const sidebarAction = computed(() => t(appStore.sidebarCollapsed ? 'nav.expand' : 'nav.collapse'))
const authStore = useAuthStore()
const announcements = useAnnouncementStore()

const siteName = computed(() => appStore.siteName || DEFAULT_SITE_NAME)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const homePath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const user = computed(() => authStore.user)
const mobileMenuButton = shallowRef<InstanceType<typeof AntButton> | null>(null)
const hasUnread = computed(() => !!user.value && menuVisible('/announcements') && announcements.unreadCount > 0)

watch(() => appStore.mobileOpen, open => {
  if (open || props.desktop || props.standaloneHome) return
  const active = document.activeElement
  if (active === document.body || active?.closest('.ikun-mobile-nav')) {
    mobileMenuButton.value?.$el.focus({ preventScroll: true })
  }
}, { flush: 'post' })
</script>

<template>
  <LayoutHeader class="ikun-topbar" :class="{
    'ikun-topbar--standalone': standaloneHome,
    'is-sidebar-collapsed': !standaloneHome && appStore.sidebarCollapsed
  }">
    <div class="ikun-topbar-inner" :inert="!standaloneHome && !desktop && appStore.mobileOpen">
      <div class="ikun-masthead-brand">
        <div v-if="desktop || standaloneHome" class="ikun-masthead-identity">
          <RouterLink :to="standaloneHome || homePath" class="ikun-masthead-logo" :title="siteName" :aria-label="siteName">
            <img :src="siteLogo || '/logo.svg'" alt="" />
            <span class="ikun-masthead-site-name">{{ siteName }}</span>
          </RouterLink>
        </div>
        <AntButton
          v-if="!standaloneHome && desktop" type="text" class="ikun-topbar-control ikun-desktop-menu-trigger"
          :title="sidebarAction" :aria-label="sidebarAction" :aria-expanded="!appStore.sidebarCollapsed"
          @click="appStore.toggleSidebar()"
        >
          <template #icon><Icon name="panelLeft" size="sm" :stroke-width="1.7" aria-hidden="true" /></template>
        </AntButton>
        <AntButton
          v-else-if="!standaloneHome" ref="mobileMenuButton" type="text" class="ikun-topbar-control ikun-mobile-menu-trigger"
          :aria-label="t('nav.navigationMenu')" aria-haspopup="dialog" :aria-expanded="appStore.mobileOpen"
          :aria-controls="mobileNavId" :data-unread="hasUnread || undefined"
          @click="appStore.toggleMobileSidebar()"
        >
          <template #icon><Icon name="menu" size="md" :stroke-width="1.7" aria-hidden="true" /></template>
        </AntButton>
      </div>

      <div class="ikun-topbar-center">
        <slot name="breadcrumb" />
        <slot name="announcements" />
      </div>

      <div class="ikun-topbar-actions">
        <slot v-if="standaloneHome" name="actions" />
        <template v-else>
          <OfficialVendorStatusButton v-if="user" notice />
          <HeaderUtilities v-if="desktop" :dark="dark" @toggle-theme="emit('toggleTheme')">
            <template #balance><HeaderBalancePopover v-if="user" :user="user" /></template>
          </HeaderUtilities>
          <HeaderBalancePopover v-else-if="user" :user="user" />
        </template>
      </div>
    </div>
  </LayoutHeader>
</template>
