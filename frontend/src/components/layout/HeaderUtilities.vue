<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CompassOutlined, CustomerServiceOutlined, DownOutlined, KeyOutlined, LogoutOutlined, UserOutlined } from '@ant-design/icons-vue'
import AntAvatar from 'ant-design-vue/es/avatar'
import AntButton from 'ant-design-vue/es/button'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuDivider, MenuItem, MenuItemGroup } from 'ant-design-vue/es/menu'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SupportContactsDialog from '@/components/common/SupportContactsDialog.vue'
import { getUserSteps } from '@/components/Guide/userSteps'
import Icon from '@/components/icons/Icon.vue'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { onLayoutPageChange } from './layoutShell'

const props = defineProps<{ dark: boolean; mobile?: boolean }>()
const emit = defineEmits<{ toggleTheme: [] }>()
const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const { menuVisible } = useMenuVisibility()

const user = computed(() => authStore.user)
const displayName = computed(() => user.value?.username || user.value?.email?.split('@')[0] || '')
const userInitials = computed(() => displayName.value.substring(0, 2).toUpperCase())
const themeAction = computed(() => t(props.dark ? 'nav.lightMode' : 'nav.darkMode'))
const themeLabel = computed(() => t(props.dark ? 'nav.lightModeShort' : 'nav.darkModeShort'))
const showOnboardingButton = computed(() => Boolean(getUserSteps(menuVisible, authStore.isSimpleMode).length)
  && (authStore.isAdmin || (user.value?.role === 'user' && !appStore.backendModeEnabled)))
const dialogZIndex = computed(() => props.mobile ? 1200 : undefined)
const dropdownOpen = shallowRef(false)
const supportContactsOpen = shallowRef(false)

onLayoutPageChange(() => {
  dropdownOpen.value = false
  supportContactsOpen.value = false
})
watch(() => appStore.mobileOpen, open => {
  if (props.mobile && !open) dropdownOpen.value = false
})

async function handleAccountAction({ key }: { key: string | number }) {
  dropdownOpen.value = false
  if (key === 'contact') {
    supportContactsOpen.value = true
    return
  }
  if (props.mobile) appStore.setMobileOpen(false)
  if (key === 'tour') return onboardingStore.replay()
  if (key === 'logout') {
    try {
      await authStore.logout()
    } catch (error) {
      // 远端退出失败时，仍回到登录页。
      console.error('Logout error:', error)
    }
    await router.push('/login')
    return
  }
  if (key === 'profile' || key === 'keys') await router.push('/' + key)
}
</script>

<template>
  <div :class="mobile ? 'ikun-mobile-utilities' : 'ikun-masthead-tools'">
    <AnnouncementBell v-if="user && menuVisible('/announcements')" />
    <LocaleSwitcher show-name class="ikun-language-control" :active="!mobile || appStore.mobileOpen" />
    <AntButton
      type="text" class="ikun-topbar-control ikun-theme-control" :title="themeLabel" :aria-label="themeAction"
      @click="emit('toggleTheme')"
    >
      <template #icon><Icon :name="dark ? 'sun' : 'moon'" size="sm" aria-hidden="true" /></template>
      <span class="ikun-theme-label">{{ themeLabel }}</span>
    </AntButton>
    <slot name="balance" />

    <AntDropdown
      v-if="user" v-model:open="dropdownOpen" :trigger="['click']" placement="bottomRight"
      :auto-focus="true" overlay-class-name="ikun-account-dropdown"
    >
      <AntButton
        type="text" class="ikun-topbar-control ikun-topbar-avatar-trigger"
        :aria-label="t('common.userMenu')" aria-haspopup="menu" :aria-expanded="dropdownOpen"
        data-tour="header-user-menu"
      >
        <AntAvatar :size="mobile ? 20 : 30" class="ikun-topbar-avatar" :src="user.avatar_url?.trim() || undefined">
          {{ userInitials }}
        </AntAvatar>
        <span v-if="mobile">{{ t('nav.myAccount') }}</span>
        <template v-else>
          <span class="ikun-topbar-user-name">{{ displayName }}</span>
          <DownOutlined class="ikun-topbar-user-chevron" aria-hidden="true" />
        </template>
      </AntButton>
      <template #overlay>
        <AntMenu @click="handleAccountAction" :selectable="false" class="ikun-account-menu">
          <MenuItemGroup key="identity">
            <template #title>
              <div class="ikun-account-identity">
                <strong>{{ displayName }}</strong><span>{{ user.email }}</span>
              </div>
            </template>
            <MenuItem key="profile">
              <template #icon><UserOutlined aria-hidden="true" /></template>
              {{ t('nav.profile') }}
            </MenuItem>
            <MenuItem v-if="menuVisible('/keys')" key="keys">
              <template #icon><KeyOutlined aria-hidden="true" /></template>
              {{ t('nav.apiKeys') }}
            </MenuItem>
          </MenuItemGroup>
          <MenuDivider />
          <MenuItem key="contact" :title="appStore.contactInfo || undefined">
            <template #icon><CustomerServiceOutlined aria-hidden="true" /></template>
            {{ t('common.contactSupport') }}
          </MenuItem>
          <MenuItem v-if="showOnboardingButton" key="tour">
            <template #icon><CompassOutlined aria-hidden="true" /></template>
            {{ t('onboarding.restartTour') }}
          </MenuItem>
          <MenuDivider />
          <MenuItem key="logout" danger>
            <template #icon><LogoutOutlined aria-hidden="true" /></template>
            {{ t('nav.logout') }}
          </MenuItem>
        </AntMenu>
      </template>
    </AntDropdown>
  </div>
  <SupportContactsDialog :open="supportContactsOpen" :z-index="dialogZIndex" @close="supportContactsOpen = false" />
</template>
