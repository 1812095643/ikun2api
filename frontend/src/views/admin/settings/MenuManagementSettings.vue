<script setup lang="ts">
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'

import { computed, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSwitch from 'ant-design-vue/es/switch'
import AntEmpty from 'ant-design-vue/es/empty'
import AntTable, { type ColumnsType } from 'ant-design-vue/es/table'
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
type MenuTableRow =
  | { key: string; kind: 'group'; groupId: string; label: string; position: number | string }
  | { key: string; kind: 'item'; groupId: string; label: string; path: string; position: number | string }
  | { key: string; kind: 'empty'; groupId: string; position: '' }

const columns = computed<ColumnsType<MenuTableRow>>(() => [
  { key: 'name', title: text('name') },
  { key: 'order', title: text('order'), align: 'center', width: 76 },
  { key: 'visible', title: t('admin.settings.menus.visible'), align: 'center', width: 100 },
  { key: 'actions', title: text('actions'), align: 'right', width: 132 },
])
const tableRows = computed(() => rows.value.flatMap(group => {
  const record: MenuTableRow = {
    kind: 'group', key: 'group:' + group.id, groupId: group.id, label: group.label,
    position: tab.value === 'user' && group.id !== fixedGroupId ? layout.value.findIndex(item => item.id === group.id) + 1 : '—',
  }
  if (!isOpen(group.id)) return [record]
  if (!group.items.length) return [record, { kind: 'empty', key: 'empty:' + group.id, groupId: group.id, position: '' } satisfies MenuTableRow]
  const original = tree.value.find(item => item.id === group.id)?.items ?? []
  return [record, ...group.items.map((path): MenuTableRow => ({
    kind: 'item', key: path, groupId: group.id, label: name(path), path,
    position: group.id === fixedGroupId ? '—' : original.indexOf(path) + 1,
  }))]
}))
function rowAttrs(row: MenuTableRow) {
  return row.kind === 'group' ? { 'data-menu-group': row.groupId, class: 'settings-menu-group' }
    : row.kind === 'item' ? { 'data-menu-parent': row.groupId, 'data-menu-path': row.path } : {}
}
function textForEdit(name: string) { return t('admin.settings.menuTree.editNamed', { name }) }
</script>

<template>
  <SettingsSectionCard :title="t('admin.settings.menus.title')" :description="t('admin.settings.menus.hint')">
    <template v-if="tab === 'user'" #actions>
      <AntButton size="small" :disabled="!userLayout?.length" @click="emit('update:userLayout', [])">{{ text('resetLayout') }}</AntButton>
      <AntButton type="primary" size="small" :disabled="layout.length >= 12" @click="editing = { kind: 'newGroup', id: '' }">
        <template #icon><Icon name="plus" size="sm" /></template>{{ text('newGroup') }}
      </AntButton>
    </template>
    <div class="settings-control-row">
      <AntButton v-for="id in tabs" :key="id" size="small" :type="id === tab ? 'primary' : 'default'"
        :aria-pressed="id === tab" @click="switchTab(id)">{{ text(id) }}</AntButton>
    </div>

    <template v-if="tab !== 'custom'">
      <div class="settings-card-heading mt-3">
        <AntInput v-model:value="search" type="search" allow-clear class="w-full sm:max-w-64"
          :placeholder="t('admin.settings.menus.search')" :aria-label="t('admin.settings.menus.search')" />
        <AntButton size="small" :disabled="!!query || !rows.length" @click="toggleAll">
          {{ t(allClosed ? 'nav.userGroups.expandAll' : 'nav.userGroups.collapseAll') }}
        </AntButton>
      </div>
      <AntTable class="settings-menu-table mt-3" :columns="columns" :data-source="tableRows" :custom-row="rowAttrs"
        row-key="key" size="small" :pagination="false" :scroll="{ x: 470 }">
        <template #emptyText><AntEmpty :description="t('admin.settings.menus.empty')" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" /></template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <AntButton v-if="record.kind === 'group'" type="text" size="small" class="settings-icon-button settings-menu-group-toggle"
              :aria-expanded="isOpen(record.groupId)" @click="toggle(record.groupId)">
              <template #icon><Icon name="chevronDown" size="sm" :class="{ '-rotate-90': !isOpen(record.groupId) }" /></template>
              {{ record.label }}
            </AntButton>
            <p v-else-if="record.kind === 'empty'" class="settings-muted settings-menu-item">{{ text('emptyGroup') }}</p>
            <div v-else class="settings-menu-item settings-control-row">
              <span>{{ record.label }}</span><code class="settings-muted text-xs">{{ record.path }}</code>
            </div>
          </template>
          <span v-else-if="column.key === 'order'" class="settings-muted tabular-nums">{{ record.position }}</span>
          <AntSwitch v-else-if="column.key === 'visible' && record.kind === 'item'" size="small"
            :checked="isMenuVisible(record.path, visibility)" :aria-label="record.label + ' · ' + t('admin.settings.menus.visible')"
            @update:checked="emit('update:visibility', { ...visibility, [record.path]: $event === true })" />
          <div v-else-if="column.key === 'actions'" class="settings-menu-actions">
            <AntButton v-if="record.kind === 'item'" type="text" size="small"
              :aria-label="textForEdit(record.label)" @click="editItem(record.path, record.groupId)">{{ t('common.edit') }}</AntButton>
            <template v-else-if="record.kind === 'group' && tab === 'user' && record.groupId !== fixedGroupId">
              <AntButton type="text" size="small" :aria-label="textForEdit(record.label)" @click="editGroup(record.groupId)">{{ t('common.edit') }}</AntButton>
              <AntButton v-if="!defaults.has(record.groupId) && !layout.find(item => item.id === record.groupId)?.items.length"
                type="text" size="small" danger @click="removeGroup(record.groupId)">{{ t('common.delete') }}</AntButton>
            </template>
          </div>
        </template>
      </AntTable>
    </template>
  </SettingsSectionCard>
  <CustomMenuSettings v-if="tab === 'custom'" :items="customItems" :visibility="visibility"
    @update:items="emit('update:customItems', $event)" @update:visibility="emit('update:visibility', $event)" />
  <MenuTreeEditDialog v-if="editing" :edit="editing" :groups="options" @close="editing = undefined" @save="save" />
</template>
