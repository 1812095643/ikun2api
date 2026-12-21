<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import AntSwitch from 'ant-design-vue/es/switch'
import AntTag from 'ant-design-vue/es/tag'
import AntEmpty from 'ant-design-vue/es/empty'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import SettingsSectionCard from '@/views/admin/settings/SettingsSectionCard.vue'
import ImageUpload from '@/components/common/ImageUpload.vue'
import { nativeMenuIDs } from '@/router/workspace'
import type { MenuVisibility } from '@/config/menuPages'
import type { CustomMenuItem } from '@/types'

const props = defineProps<{ items: CustomMenuItem[]; visibility: MenuVisibility }>()
const emit = defineEmits<{
  'update:items': [items: CustomMenuItem[]]
  'update:visibility': [value: MenuVisibility]
}>()
const { t } = useI18n()
function update(index: number, patch: Partial<CustomMenuItem>) {
  emit('update:items', props.items.map((item, i) => i === index ? { ...item, ...patch } : item))
}
function add() {
  emit('update:items', [...props.items, { id: crypto.randomUUID().replace(/-/g, ''), label: '', url: '', icon_svg: '', visibility: 'user', sort_order: props.items.length }])
}
function remove(index: number) {
  emit('update:items', props.items.filter((_, i) => i !== index).map((item, sort_order) => ({ ...item, sort_order })))
}
function move(index: number, offset: number) {
  const target = index + offset
  if (target < 0 || target >= props.items.length) return
  const items = [...props.items]
  ;[items[index], items[target]] = [items[target], items[index]]
  emit('update:items', items.map((item, sort_order) => ({ ...item, sort_order })))
}
function setVisible(id: string, value: boolean) {
  emit('update:visibility', { ...props.visibility, [`/custom/${id}`]: value })
}
</script>

<template>
  <SettingsSectionCard :title="t('admin.settings.customMenu.title')">
    <template #actions>
      <AntButton class="settings-icon-button" :disabled="items.length >= 20" @click="add"><template #icon><Icon name="plus" size="sm" /></template>{{ t('admin.settings.customMenu.add') }}</AntButton>
    </template>
    <div class="space-y-3">
      <div v-for="(item, index) in items" :key="item.id || index" class="settings-subpanel space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex min-w-0 items-center gap-3">
            <span class="truncate text-sm font-medium text-gray-800 dark:text-gray-200">{{ item.label || t('admin.settings.customMenu.itemLabel', { n: index + 1 }) }}</span>
            <AntTag v-if="nativeMenuIDs.has(item.id)">{{ t('admin.settings.menus.nativeReplacement') }}</AntTag>
            <AntSwitch v-else :checked="visibility[`/custom/${item.id}`] !== false" :aria-label="`${item.label} ${t('admin.settings.menus.visible')}`" @update:checked="setVisible(item.id, $event === true)" />
          </div>
          <div class="flex items-center gap-1">
            <AntButton type="text" size="small" class="settings-icon-button" :disabled="index === 0" :aria-label="t('admin.settings.customMenu.moveUp')" @click="move(index, -1)"><template #icon><Icon name="chevronUp" size="sm" /></template></AntButton>
            <AntButton type="text" size="small" class="settings-icon-button" :disabled="index === items.length - 1" :aria-label="t('admin.settings.customMenu.moveDown')" @click="move(index, 1)"><template #icon><Icon name="chevronDown" size="sm" /></template></AntButton>
            <AntButton type="text" size="small" class="settings-icon-button" :aria-label="t('admin.settings.customMenu.remove')" @click="remove(index)"><template #icon><Icon name="trash" size="sm" /></template></AntButton>
          </div>
        </div>
        <div class="grid gap-4 sm:grid-cols-2">
          <label class="space-y-1 text-xs font-medium text-gray-600 dark:text-gray-400">
            <span>{{ t('admin.settings.customMenu.name') }}</span>
            <AntInput :value="item.label" type="text" :maxlength="50" class="text-sm" @input="update(index, { label: ($event.target as HTMLInputElement).value })" />
          </label>
          <label class="space-y-1 text-xs font-medium text-gray-600 dark:text-gray-400">
            <span>{{ t('admin.settings.customMenu.visibility') }}</span>
            <AntSelect :value="item.visibility" class="w-full"
              :options="[{ value: 'user', label: t('admin.settings.customMenu.visibilityUser') }, { value: 'admin', label: t('admin.settings.customMenu.visibilityAdmin') }]"
              @update:value="update(index, { visibility: $event as 'user' | 'admin' })" />
          </label>
          <label class="space-y-1 text-xs font-medium text-gray-600 dark:text-gray-400 sm:col-span-2">
            <span>{{ t('admin.settings.customMenu.url') }}</span>
            <AntInput :value="item.url" type="text" :maxlength="2048" class="text-sm" :placeholder="t('admin.settings.menus.urlPlaceholder')" @input="update(index, { url: ($event.target as HTMLInputElement).value })" />
          </label>
          <AntCheckbox :checked="item.hide_open_button" class="sm:col-span-2" data-testid="custom-menu-hide-open-button"
            @update:checked="update(index, { hide_open_button: $event })">
            {{ t('admin.settings.customMenu.hideOpenButton') }}
          </AntCheckbox>
          <div class="sm:col-span-2">
            <span class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.settings.customMenu.iconSvg') }}</span>
            <ImageUpload :model-value="item.icon_svg" mode="svg" size="sm" :upload-label="t('admin.settings.customMenu.uploadSvg')" :remove-label="t('admin.settings.customMenu.removeSvg')" @update:model-value="update(index, { icon_svg: $event })" />
          </div>
        </div>
      </div>
      <AntEmpty v-if="!items.length" :description="t('admin.settings.menus.noCustomPages')" :image="AntEmpty.PRESENTED_IMAGE_SIMPLE" />
    </div>
  </SettingsSectionCard>
</template>
