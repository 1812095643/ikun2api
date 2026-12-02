<script setup lang="ts">
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'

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
  <BaseDialog show :title="t('admin.settings.menuTree.' + edit.kind)" @close="emit('close')">
    <form class="space-y-4" @submit.prevent="submit">
      <label class="block text-sm font-medium">
        {{ t('admin.settings.menuTree.name') }}
        <input v-model="label" maxlength="50" :placeholder="edit.fallback" :required="(edit.kind === 'newGroup' || edit.requireLabel)" class="input mt-1.5" />
      </label>
      <div v-if="edit.kind !== 'newGroup' && edit.position != null" class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <label v-if="edit.kind === 'item'" class="block text-sm font-medium">
          {{ t('admin.settings.menuTree.parent') }}
          <select v-model="parent" class="input mt-1.5" required @change="changeParent">
            <option v-for="group in groups" :key="group.id" :value="group.id">{{ group.label }}</option>
          </select>
        </label>
        <label class="block text-sm font-medium">
          {{ t('admin.settings.menuTree.order') }}
          <input v-model.number="position" type="number" step="1" min="1"
            :max="edit.kind === 'group' ? groups.length : (groups.find(group => group.id === parent)?.count ?? 0) + Number(parent !== edit.parent)"
            required class="input mt-1.5 font-mono" />
        </label>
      </div>
      <div class="flex justify-end gap-2 pt-2">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" class="btn btn-primary">{{ t('common.confirm') }}</button>
      </div>
    </form>
  </BaseDialog>
</template>
