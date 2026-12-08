<script setup lang="ts">
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { computed, shallowRef } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { LayoutHeader } from 'ant-design-vue/es/layout'
import {
  CompassOutlined,
  CustomerServiceOutlined,
  DownOutlined,
  KeyOutlined,
  LogoutOutlined,
  UserOutlined,
  WalletOutlined,
} from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import AntAvatar from 'ant-design-vue/es/avatar'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu, { MenuDivider, MenuItem, MenuItemGroup } from 'ant-design-vue/es/menu'
import AntPopover from 'ant-design-vue/es/popover'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import SupportContactsDialog from '@/components/common/SupportContactsDialog.vue'
import { onLayoutPageChange } from '@/components/layout/layoutShell'
import Icon from '@/components/icons/Icon.vue'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { useBalanceActivity } from '@/composables/useBalanceActivity'
import { sanitizeUrl } from '@/utils/url'
import { DEFAULT_SITE_NAME } from '@/utils/branding'

const props = defineProps<{ dark: boolean }>()
const emit = defineEmits<{ toggleTheme: [] }>()

const router = useRouter()
const { t } = useI18n()
const themeAction = computed(() => t(props.dark ? 'nav.lightMode' : 'nav.darkMode'))
const { menuVisible } = useMenuVisibility()
const appStore = useAppStore()
const sidebarAction = computed(() => t(appStore.sidebarCollapsed ? 'nav.expand' : 'nav.collapse'))
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()

const siteName = computed(() => appStore.siteName || DEFAULT_SITE_NAME)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const homePath = computed(() => authStore.isAdmin ? '/admin/dashboard' : '/dashboard')
const user = computed(() => authStore.user)
const balanceActive = useBalanceActivity(() => authStore.user)
const dropdownOpen = shallowRef(false)
const supportContactsOpen = shallowRef(false)
const balanceOpen = shallowRef(false)
// 顶栏常驻后不再随页面重建：换页时收起下拉菜单（原来由重建完成）
onLayoutPageChange(() => {
  dropdownOpen.value = false
  balanceOpen.value = false
  supportContactsOpen.value = false
})
const contactInfo = computed(() => appStore.contactInfo)
function openSupportContacts() {
  dropdownOpen.value = false
  supportContactsOpen.value = true
}
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const availableBalance = computed(() => Number(user.value?.balance || 0))
const frozenBalance = computed(() => Number(user.value?.frozen_balance || 0))
const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))
const balanceFrozenLabel = computed(() => `${balanceFrozenText.value} ${formatHeaderMoney(frozenBalance.value)}`)

// 管理员可手动预览同一套用户引导，旧管理员引导保持停用。
const showOnboardingButton = computed(() => {
  return user.value?.role === 'admin' || (user.value?.role === 'user' && !appStore.backendModeEnabled)
})

const userInitials = computed(() => {
  if (!user.value) return ''
  // Prefer username, fallback to email
  if (user.value.username) {
    return user.value.username.substring(0, 2).toUpperCase()
  }
  if (user.value.email) {
    // Get the part before @ and take first 2 chars
    const localPart = user.value.email.split('@')[0]
    return localPart.substring(0, 2).toUpperCase()
  }
  return ''
})

const displayName = computed(() => {
  if (!user.value) return ''
  return user.value.username || user.value.email?.split('@')[0] || ''
})

// 订阅功能关闭时不挂载顶栏订阅徽章（组件 onMounted 会拉取订阅接口）。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

async function handleAccountAction({ key }: { key: string | number }) {
  dropdownOpen.value = false
  if (key === 'contact') return openSupportContacts()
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

function formatHeaderMoney(value: number) {
  return Number.isFinite(value) ? '$' + value.toFixed(2) : '$0.00'
}
</script>

<template>
  <LayoutHeader class="ikun-topbar" :class="{ 'is-sidebar-collapsed': appStore.sidebarCollapsed }">
    <div class="ikun-topbar-inner">
      <div class="ikun-masthead-brand">
        <div class="ikun-masthead-identity">
          <RouterLink :to="homePath" class="ikun-masthead-logo" :title="siteName" :aria-label="siteName">
            <img :src="siteLogo || '/logo.svg'" alt="" />
            <span class="ikun-masthead-site-name">{{ siteName }}</span>
          </RouterLink>
        </div>
        <AntButton
          type="text" class="ikun-topbar-control ikun-desktop-menu-trigger"
          :title="sidebarAction" :aria-label="sidebarAction" :aria-expanded="!appStore.sidebarCollapsed"
          @click="appStore.toggleSidebar()"
        >
          <template #icon><Icon name="panelLeft" size="sm" :stroke-width="1.7" aria-hidden="true" /></template>
        </AntButton>
        <AntButton
          type="text" class="ikun-topbar-control ikun-mobile-menu-trigger"
          :aria-label="t('common.toggleMenu')" aria-haspopup="dialog" :aria-expanded="appStore.mobileOpen"
          @click="toggleMobileSidebar"
        >
          <template #icon><Icon name="panelLeft" size="sm" :stroke-width="1.7" aria-hidden="true" /></template>
        </AntButton>
      </div>

      <slot name="breadcrumb" />

      <div class="ikun-topbar-actions">
        <AnnouncementBell v-if="user && menuVisible('/announcements')" />
        <div class="ikun-masthead-tools">
          <LocaleSwitcher show-name class="ikun-language-control" />
          <AntButton
            type="text" class="ikun-topbar-control ikun-theme-control" :title="themeAction" :aria-label="themeAction"
            @click="emit('toggleTheme')"
          >
            <template #icon><Icon :name="dark ? 'sun' : 'moon'" size="sm" aria-hidden="true" /></template>
            <span class="ikun-theme-label">{{ themeAction }}</span>
          </AntButton>
          <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled" class="ikun-subscription-control" />
        </div>
        <div v-if="user" class="ikun-topbar-account">
          <AntPopover v-model:open="balanceOpen" placement="bottomRight" :trigger="['click']" overlay-class-name="ikun-balance-popover">
            <template #content>
              <dl class="ikun-balance-breakdown">
                <dt>{{ balanceAvailableText }}</dt><dd>{{ formatHeaderMoney(availableBalance) }}</dd>
                <dt>{{ balanceFrozenText }}</dt><dd>{{ formatHeaderMoney(frozenBalance) }}</dd>
                <dt>{{ balanceTotalText }}</dt><dd>{{ formatHeaderMoney(totalBalance) }}</dd>
              </dl>
            </template>
            <AntButton
              type="text" class="ikun-topbar-control ikun-topbar-balance header-balance" :data-active="balanceActive || undefined"
              :aria-label="balanceAvailableText + ' ' + formatHeaderMoney(availableBalance)"
            >
              <template #icon><WalletOutlined aria-hidden="true" /></template>
              <span>{{ formatHeaderMoney(availableBalance) }}</span>
              <span v-if="frozenBalance > 0" class="ikun-balance-frozen">{{ balanceFrozenLabel }}</span>
            </AntButton>
          </AntPopover>

          <AntDropdown
            v-model:open="dropdownOpen" :trigger="['click']" placement="bottomRight"
            :auto-focus="true" overlay-class-name="ikun-account-dropdown"
          >
            <AntButton
              type="text" class="ikun-topbar-control ikun-topbar-avatar-trigger"
              :aria-label="t('common.userMenu')" aria-haspopup="menu" :aria-expanded="dropdownOpen"
              data-tour="header-user-menu"
            >
              <AntAvatar :size="26" class="ikun-topbar-avatar" :src="avatarUrl || undefined">
                {{ userInitials }}
              </AntAvatar>
              <span class="ikun-topbar-user-name">{{ displayName }}</span>
              <DownOutlined class="ikun-topbar-user-chevron" aria-hidden="true" />
            </AntButton>
            <template #overlay>
              <AntMenu @click="handleAccountAction" :selectable="false" class="ikun-account-menu">
                <MenuItemGroup key="identity">
                  <template #title>
                    <div class="ikun-account-identity">
                      <strong>{{ displayName }}</strong><span>{{ user.email }}</span>
                      <span class="ikun-account-mobile-balance">
                        {{ balanceAvailableText }} <b>{{ formatHeaderMoney(availableBalance) }}</b>
                      </span>
                      <span v-if="frozenBalance > 0" class="ikun-account-mobile-balance">{{ balanceFrozenLabel }}</span>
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
                <MenuItem key="contact" :title="contactInfo || undefined">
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
      </div>
    </div>
    <SupportContactsDialog v-if="supportContactsOpen" @close="supportContactsOpen = false" />
  </LayoutHeader>
</template>
<style scoped>
@property --ikun-balance-angle {
  syntax: '<angle>';
  inherits: false;
  initial-value: 0deg;
}

@supports (mask-composite: exclude) {
  .header-balance[data-active]::before {
    position: absolute;
    inset: -1px;
    padding: 1px;
    border-radius: inherit;
    background: conic-gradient(from var(--ikun-balance-angle), transparent 260deg, currentColor 335deg, transparent 360deg);
    mask: linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0);
    mask-composite: exclude;
    animation: balance-border-travel 2.8s linear infinite;
    pointer-events: none;
    content: '';
  }
}

@keyframes balance-border-travel {
  to { --ikun-balance-angle: 360deg; }
}

.header-balance::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  pointer-events: none;
  box-shadow: inset 0 0 0 1px currentColor, 0 0 8px -2px currentColor;
  opacity: 0;
}

.header-balance[data-active]::after {
  animation: balance-consumption 1.8s ease-in-out infinite;
}

@keyframes balance-consumption {
  0%, 100% { opacity: 0.15; }
  50% { opacity: 0.8; }
}

@media (prefers-reduced-motion: reduce) {
  .header-balance[data-active]::before { content: none; }
  .header-balance[data-active]::after {
    animation: none;
    opacity: 0.6;
  }
}
</style>
