<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import SidebarBadge from './SidebarBadge.vue'
import { useOnboardingStore } from '@/stores/onboarding'
import { sanitizeSvg } from '@/utils/sanitize'
import type { NavigationBadge } from '@/api/navigation'
import { buildSidebarGroups, type UserMenuGroup } from './userSidebarGroups'

interface SidebarItem {
  path: string
  label: string
  icon: unknown
  iconSvg?: string
  external?: boolean
}

const props = defineProps<{
  items: SidebarItem[]
  layout?: UserMenuGroup[]
  rail: boolean
  active: (path: string) => boolean
  badge: (path: string) => NavigationBadge
  accessibleLabel: (item: SidebarItem) => string
  tourTargets: Record<string, string>
}>()
const emit = defineEmits<{ select: [path: string] }>()
const { t } = useI18n()
const collapsed = shallowRef<ReadonlySet<string>>(new Set())
const groups = computed(() => buildSidebarGroups(props.items, props.layout))
const onboarding = useOnboardingStore()
const tourExpanded = computed(() => !!onboarding.getDriverInstance())
const isExpanded = (id: string) => props.rail || tourExpanded.value || !collapsed.value.has(id)

function toggle(id: string) {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}
</script>

<template>
  <div v-if="groups.length" class="sidebar-section">
    <section v-for="group in groups" :key="group.id" class="mb-3 last:mb-0">
      <div v-if="!rail" class="flex min-h-8 items-center text-gray-500 dark:text-dark-300">
        <button type="button" class="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-semibold hover:bg-gray-100 focus-visible:outline focus-visible:outline-primary-500 dark:hover:bg-dark-700"
          :class="{ 'text-primary-700 dark:text-primary-300': !isExpanded(group.id) && group.items.some(item => active(item.path)) }"
          :aria-expanded="isExpanded(group.id)" :aria-controls="'user-nav-' + group.id" :disabled="tourExpanded" @click="toggle(group.id)">
          <Icon name="chevronDown" size="sm" class="transition-transform motion-reduce:transition-none" :class="{ '-rotate-90': !isExpanded(group.id) }" />
          {{ group.label || t('nav.userGroups.' + group.id) }}
        </button>
      </div>
      <div v-show="isExpanded(group.id)" :id="'user-nav-' + group.id">
        <component v-for="item in group.items" :key="item.path"
          :is="item.external ? 'a' : RouterLink"
          v-bind="item.external ? { href: item.path, target: '_blank', rel: 'noopener noreferrer' } : { to: item.path }"
          class="sidebar-link mb-1 w-full"
          :class="{ 'sidebar-link-active': active(item.path), 'justify-center px-0': rail }"
          :title="rail ? item.label : undefined" :aria-label="accessibleLabel(item)"
          :data-tour="tourTargets[item.path]" :data-tour-path="item.path" @click="emit('select', item.path)">
          <span v-if="item.iconSvg" class="h-5 w-5 flex-shrink-0 [&>svg]:h-full [&>svg]:w-full" v-html="sanitizeSvg(item.iconSvg)"></span>
          <component v-else :is="item.icon" class="h-5 w-5 flex-shrink-0" />
          <span v-if="!rail" class="sidebar-label min-w-0 truncate">{{ item.label }}</span>
          <SidebarBadge :badge="badge(item.path)" :collapsed="rail" />
          <Icon v-if="item.external && !rail" name="externalLink" size="sm" class="ml-auto opacity-50" />
        </component>
      </div>
    </section>
  </div>
</template>
