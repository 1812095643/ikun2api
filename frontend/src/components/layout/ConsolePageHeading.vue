<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AntBreadcrumb, { BreadcrumbItem } from 'ant-design-vue/es/breadcrumb'
import { useAppStore, useAuthStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import { useMenuLabels } from '@/composables/useMenuLabels'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'

const props = defineProps<{ group: string }>()
const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const { menuVisible } = useMenuVisibility()

const isAdminPage = computed(() => route.meta.requiresAdmin === true)
const rootPath = computed(() => isAdminPage.value ? '/admin/dashboard' : '/dashboard')
const rootLabel = computed(() => t(isAdminPage.value ? 'admin.dashboard.title' : 'nav.myAccount'))
// 充值和订阅共用路由，标题随站点计费模式切换。
const routeMetaKeys = computed(() => resolveRouteMetaKeys(route, {
  billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
  paymentEnabled: appStore.cachedPublicSettings?.payment_enabled,
}))

const { menuLabel } = useMenuLabels()
const pageTitle = computed(() => {
  const override = menuLabel(route.path, '')
  if (override) return override
  // 自定义页面直接显示配置的菜单名称。
  if (route.name === 'CustomPage') {
    const id = route.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem?.label) return menuItem.label
  }
  const titleKey = routeMetaKeys.value.titleKey
  if (titleKey) {
    return t(titleKey)
  }
  return (route.meta.title as string) || ''
})

const parentCrumb = computed((): { kind: 'group' | 'home'; label: string; to?: string } | undefined => {
  if (props.group && props.group !== pageTitle.value) {
    return { kind: 'group', label: props.group }
  }
  if (rootLabel.value === pageTitle.value) return undefined
  const to = route.path !== rootPath.value && menuVisible(rootPath.value) ? rootPath.value : undefined
  return { kind: 'home', label: rootLabel.value, to }
})
</script>

<template>
  <!-- Ant 按位置复用节点，层级变化时重建，避免父级沿用当前页标记。 -->
  <AntBreadcrumb
    v-if="pageTitle" :key="parentCrumb?.kind ?? 'page'"
    class="ikun-page-breadcrumb" :aria-label="t('nav.currentLocation')"
  >
    <BreadcrumbItem v-if="parentCrumb">
      <RouterLink
        v-if="parentCrumb.to" :to="parentCrumb.to"
        class="ikun-breadcrumb-label" :title="parentCrumb.label"
      >{{ parentCrumb.label }}</RouterLink>
      <span v-else class="ikun-breadcrumb-label" :title="parentCrumb.label">{{ parentCrumb.label }}</span>
    </BreadcrumbItem>
    <BreadcrumbItem>
      <span class="ikun-breadcrumb-label" role="heading" aria-level="1" aria-current="page" :title="pageTitle">{{ pageTitle }}</span>
    </BreadcrumbItem>
  </AntBreadcrumb>
</template>
