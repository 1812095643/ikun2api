<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import CustomMenuSettings from './CustomMenuSettings.vue'
import MenuTreeEditDialog, { type MenuTreeEdit } from './MenuTreeEditDialog.vue'
import { isMenuVisible, menuPageGroups, type MenuVisibility, type MenuLabels } from '@/config/menuPages'
import { nativeMenuIDs } from '@/router/workspace'
import { FIXED_USER_MENU, isFixedUserMenuPath, resolveUserMenuLayout, userMenuDefaults, userMenuGroupLabelKey, type UserMenuGroup } from '@/components/layout/userSidebarGroups'
import type { CustomMenuItem } from '@/types'

const props = defineProps<{
  visibility: MenuVisibility
  customItems: CustomMenuItem[]
  labels?: MenuLabels
  userLayout?: UserMenuGroup[]
}>()
const emit = defineEmits<{
  'update:labels': [value: MenuLabels]
  'update:visibility': [value: MenuVisibility]
  'update:customItems': [value: CustomMenuItem[]]
  'update:userLayout': [value: UserMenuGroup[]]
}>()
const { t, locale } = useI18n()
const tabs = ['user', 'other', 'custom'] as const
const tab = shallowRef<typeof tabs[number]>('user')
const search = shallowRef('')
const closed = shallowRef<ReadonlySet<string>>(new Set())
const editing = shallowRef<MenuTreeEdit>()
const chinese = computed(() => locale.value.startsWith('zh'))
const fixedGroupId = 'section:user-fixed'
const menuDefaults = computed(() => userMenuDefaults(props.userLayout))
const defaults = computed(() => new Set(menuDefaults.value.map(group => group.id)))
const text = (key: string) => t('admin.settings.menuTree.' + key)
const userPages = computed(() => [
  ...menuPageGroups.find(group => group.id === 'user')!.pages,
  ...[...props.customItems].sort((a, b) => a.sort_order - b.sort_order)
    .filter(item => item.visibility === 'user' && !nativeMenuIDs.has(item.id))
    .map(item => ({ path: '/custom/' + item.id, zh: item.label, en: item.label })),
])
const pages = computed(() => new Map([...menuPageGroups.flatMap(group => group.pages), ...userPages.value].map(page => [page.path, page])))
const layout = computed(() => resolveUserMenuLayout(
  userPages.value.map(page => page.path).filter(path => !isFixedUserMenuPath(path)),
  props.userLayout,
  menuDefaults.value,
))
const options = computed(() => layout.value.map(group => ({ id: group.id, label: title(group), count: group.items.length })))
const tree = computed(() => tab.value === 'user'
  ? [
      { id: fixedGroupId, label: text('fixedEntries'), items: Object.values(FIXED_USER_MENU) },
      ...layout.value.map(group => ({ id: group.id, label: title(group), items: group.items })),
    ]
  : menuPageGroups.filter(group => group.id !== 'user').map(group => ({
    id: 'section-' + group.id,
    label: chinese.value ? group.zh : group.en,
    items: group.pages.map(page => page.path),
  })))
const query = computed(() => search.value.trim().toLowerCase())
const rows = computed(() => tree.value.flatMap(group => {
  const items = !query.value || group.label.toLowerCase().includes(query.value)
    ? group.items
    : group.items.filter(path => [path, name(path), pages.value.get(path)?.zh, pages.value.get(path)?.en]
      .join(' ').toLowerCase().includes(query.value))
  return query.value && !items.length && !group.label.toLowerCase().includes(query.value) ? [] : [{ ...group, items }]
}))
const allClosed = computed(() => rows.value.length > 0 && rows.value.every(group => closed.value.has(group.id)))

function title(group: UserMenuGroup) {
  const key = userMenuGroupLabelKey(group.id, menuDefaults.value)
  return group.label || (key ? t(key) : group.id)
}
function fallback(path: string) {
  const page = pages.value.get(path)
  return page ? (chinese.value ? page.zh : page.en) : path
}
function name(path: string) { return props.labels?.[path]?.trim() || fallback(path) }
function isOpen(id: string) { return !!query.value || !closed.value.has(id) }
function switchTab(next: typeof tabs[number]) {
  tab.value = next
  search.value = ''
  closed.value = new Set()
}
function toggle(id: string) {
  const next = new Set(closed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  closed.value = next
}
function toggleAll() {
  closed.value = allClosed.value ? new Set() : new Set(rows.value.map(group => group.id))
}
function editGroup(id: string) {
  const position = layout.value.findIndex(group => group.id === id)
  const group = layout.value[position]
  if (group) editing.value = { kind: 'group', id, label: group.label, fallback: title({ ...group, label: '' }), position: position + 1, requireLabel: !defaults.value.has(id) }
}
function editItem(path: string, parent: string) {
  const order = tab.value === 'user' ? layout.value.find(group => group.id === parent)?.items.indexOf(path) ?? -1 : -1
  editing.value = { kind: 'item', id: path, label: props.labels?.[path], fallback: fallback(path), parent, position: order >= 0 ? order + 1 : undefined }
}
function save(value: { label: string; parent: string; position: number }) {
  const edit = editing.value
  if (!edit) return
  const next = layout.value.map(group => ({ ...group, items: [...group.items] }))
  if (edit.kind === 'newGroup') {
    if (!value.label || next.length >= 12) return
    next.push({ id: 'group-' + crypto.randomUUID(), label: value.label, items: [] })
    emit('update:userLayout', next)
  } else if (edit.kind === 'group') {
    const index = next.findIndex(group => group.id === edit.id)
    if (index < 0 || !Number.isInteger(value.position)) return
    if (!value.label && !defaults.value.has(edit.id)) return
    const [group] = next.splice(index, 1)
    group.label = value.label
    next.splice(Math.max(0, value.position - 1), 0, group)
    emit('update:userLayout', next)
  } else {
    if (edit.position != null) {
      const from = next.find(group => group.id === edit.parent)
      const target = next.find(group => group.id === value.parent)
      if (!from || !target || !Number.isInteger(value.position)) return
      const old = from.items.indexOf(edit.id)
      if (old < 0) return
      from.items.splice(old, 1)
      target.items.splice(Math.max(0, value.position - 1), 0, edit.id)
      emit('update:userLayout', next)
      if (closed.value.has(target.id)) toggle(target.id)
    }
    const names = { ...props.labels }
    if (value.label) names[edit.id] = value.label
    else delete names[edit.id]
    emit('update:labels', names)
  }
  editing.value = undefined
}
function removeGroup(id: string) {
  const target = layout.value.find(group => group.id === id)
  if (!target || target.items.length || defaults.value.has(id)) return
  emit('update:userLayout', layout.value.filter(group => group.id !== id))
}
</script>

<template>
  <section class="card overflow-hidden" aria-labelledby="menu-management-title">
    <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-5">
      <h2 id="menu-management-title" class="text-lg font-semibold">{{ t('admin.settings.menus.title') }}</h2>
      <div v-if="tab === 'user'" class="flex flex-wrap items-center gap-2">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!userLayout?.length" @click="emit('update:userLayout', [])">{{ text('resetLayout') }}</button>
        <button type="button" class="btn btn-primary btn-sm gap-1.5" :disabled="layout.length >= 12" @click="editing = { kind: 'newGroup', id: '' }">
          <Icon name="plus" size="sm" />{{ text('newGroup') }}
        </button>
      </div>
    </div>
    <div class="flex gap-4 overflow-x-auto border-b border-gray-200 px-4 dark:border-dark-700 sm:px-5">
      <button v-for="id in tabs" :key="id" type="button" class="shrink-0 border-b-2 px-1 pb-2.5 text-sm font-medium"
        :class="id === tab ? 'border-primary-500 text-primary-700 dark:text-primary-300' : 'border-transparent text-gray-500 dark:text-dark-300'"
        :aria-pressed="id === tab" @click="switchTab(id)">{{ text(id) }}</button>
    </div>
    <template v-if="tab !== 'custom'">
      <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-5">
        <input v-model="search" type="search" class="input w-full sm:max-w-64" :placeholder="t('admin.settings.menus.search')" :aria-label="t('admin.settings.menus.search')" />
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!!query || !rows.length" @click="toggleAll">
          {{ t(allClosed ? 'nav.userGroups.expandAll' : 'nav.userGroups.collapseAll') }}
        </button>
      </div>
      <div class="overflow-x-auto">
        <table class="w-full min-w-[36rem] border-collapse text-left text-sm">
          <thead class="border-y border-gray-100 bg-gray-50/80 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-900/50 dark:text-dark-300">
            <tr>
              <th scope="col" class="px-4 py-2.5 font-medium sm:px-5">{{ text('name') }}</th>
              <th scope="col" class="w-16 px-3 py-2.5 text-center font-medium">{{ text('order') }}</th>
              <th scope="col" class="w-28 px-3 py-2.5 text-center font-medium">{{ t('admin.settings.menus.visible') }}</th>
              <th scope="col" class="w-32 px-4 py-2.5 text-right font-medium sm:px-5">{{ text('actions') }}</th>
            </tr>
          </thead>
          <tbody v-for="group in rows" :key="group.id" :data-menu-group="group.id" class="divide-y divide-gray-100 border-b border-gray-100 last:border-b-0 dark:divide-dark-800 dark:border-dark-800">
            <tr class="bg-gray-50/50 dark:bg-dark-800/50">
              <th scope="row" class="px-4 py-2 font-semibold sm:px-5">
                <button type="button" class="flex items-center gap-2 rounded-md p-1 text-left hover:text-primary-600" :aria-expanded="isOpen(group.id)" @click="toggle(group.id)">
                  <Icon name="chevronDown" size="sm" :class="{ '-rotate-90': !isOpen(group.id) }" />
                  <Icon name="list" size="sm" class="shrink-0 text-gray-400 dark:text-dark-400" />
                  {{ group.label }}
                </button>
              </th>
              <td class="text-center text-xs tabular-nums text-gray-500 dark:text-dark-400">{{ tab === 'user' && group.id !== fixedGroupId ? layout.findIndex(item => item.id === group.id) + 1 : '—' }}</td>
              <td></td>
              <td v-if="tab === 'user' && group.id !== fixedGroupId" class="whitespace-nowrap px-4 text-right sm:px-5">
                <button type="button" class="btn btn-ghost btn-sm text-primary-600 dark:text-primary-300" :aria-label="t('admin.settings.menuTree.editNamed', { name: group.label })" @click="editGroup(group.id)">{{ t('common.edit') }}</button>
                <button v-if="!defaults.has(group.id) && !layout.find(item => item.id === group.id)?.items.length" type="button"
                  class="btn btn-ghost btn-sm text-red-600 dark:text-red-400" @click="removeGroup(group.id)">{{ t('common.delete') }}</button>
              </td>
              <td v-else></td>
            </tr>
            <template v-if="isOpen(group.id)">
              <tr v-for="path in group.items" :key="path" :data-menu-path="path" class="hover:bg-gray-50/70 dark:hover:bg-dark-800/50">
                <th scope="row" class="pl-10 pr-3 py-2 font-normal sm:pl-12">
                  <div class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                    <span class="font-medium">{{ name(path) }}</span>
                    <code class="break-all text-[11px] text-gray-500 dark:text-dark-400">{{ path }}</code>
                  </div>
                </th>
                <td class="text-center text-xs tabular-nums text-gray-500 dark:text-dark-400">{{ group.id === fixedGroupId ? '—' : (tree.find(item => item.id === group.id)?.items.indexOf(path) ?? 0) + 1 }}</td>
                <td class="px-3 text-center">
                  <Toggle :model-value="isMenuVisible(path, visibility)" :aria-label="name(path) + ' · ' + t('admin.settings.menus.visible')"
                    @update:model-value="emit('update:visibility', { ...visibility, [path]: $event })" />
                </td>
                <td class="px-4 text-right sm:px-5"><button type="button" class="btn btn-ghost btn-sm text-primary-600 dark:text-primary-300"
                  :aria-label="t('admin.settings.menuTree.editNamed', { name: name(path) })" @click="editItem(path, group.id)">{{ t('common.edit') }}</button></td>
              </tr>
              <tr v-if="!group.items.length"><td colspan="4" class="px-12 py-2.5 text-xs text-gray-500 dark:text-dark-400">{{ text('emptyGroup') }}</td></tr>
            </template>
          </tbody>
        </table>
      </div>
      <p v-if="!rows.length" class="px-4 py-6 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('admin.settings.menus.empty') }}</p>
    </template>
  </section>
  <CustomMenuSettings v-if="tab === 'custom'" :items="customItems" :visibility="visibility"
    @update:items="emit('update:customItems', $event)" @update:visibility="emit('update:visibility', $event)" />
  <MenuTreeEditDialog v-if="editing" :edit="editing" :groups="options" @close="editing = undefined" @save="save" />
</template>
