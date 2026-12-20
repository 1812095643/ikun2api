<script setup lang="ts">
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSelect from 'ant-design-vue/es/select'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'

export interface MenuTreeEdit {
  kind: 'newGroup' | 'group' | 'item'
  id: string
  label?: string
  fallback?: string
  parent?: string
  position?: number
  requireLabel?: boolean
}

const props = defineProps<{
  edit: MenuTreeEdit
  groups: { id: string; label: string; count: number }[]
}>()
const emit = defineEmits<{ close: []; save: [value: { label: string; parent: string; position: number }] }>()
const { t } = useI18n()
const label = shallowRef(props.edit.label ?? '')
const parent = shallowRef(props.edit.parent ?? '')
const position = shallowRef(props.edit.position ?? 1)
const submit = () => emit('save', { label: label.value.trim(), parent: parent.value, position: Number(position.value) })
function changeParent() {
  const dest = props.groups.find(group => group.id === parent.value)
  position.value = (dest?.count ?? 0) + (parent.value === props.edit.parent ? 0 : 1)
}
</script>

<template>
  <BusinessDrawer open :width="520" :title="t('admin.settings.menuTree.' + edit.kind)" @close="emit('close')">
    <form id="settings-menu-edit" class="space-y-4" @submit.prevent="submit">
      <label class="block text-sm font-medium">
        {{ t('admin.settings.menuTree.name') }}
        <AntInput v-model:value="label" :maxlength="50" :placeholder="edit.fallback" :required="edit.kind === 'newGroup' || edit.requireLabel" class="mt-1.5" />
      </label>
      <div v-if="edit.kind !== 'newGroup' && edit.position != null" class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <label v-if="edit.kind === 'item'" for="settings-menu-parent" class="block text-sm font-medium">
          {{ t('admin.settings.menuTree.parent') }}
          <AntSelect id="settings-menu-parent" v-model:value="parent" class="mt-1.5 w-full"
            :options="groups.map(group => ({ value: group.id, label: group.label }))" @change="changeParent" />
        </label>
        <label class="block text-sm font-medium">
          {{ t('admin.settings.menuTree.order') }}
          <AntInput v-model:value.number="position" type="number" step="1" min="1"
            :max="edit.kind === 'group' ? groups.length : (groups.find(group => group.id === parent)?.count ?? 0) + Number(parent !== edit.parent)"
            required class="mt-1.5" />
        </label>
      </div>
    </form>
    <template #footer>
      <AntButton @click="emit('close')">{{ t('common.cancel') }}</AntButton>
      <AntButton type="primary" html-type="submit" form="settings-menu-edit">{{ t('common.confirm') }}</AntButton>
    </template>
  </BusinessDrawer>
</template>
