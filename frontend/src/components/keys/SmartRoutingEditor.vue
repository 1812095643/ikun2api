<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpOutlined, ArrowDownOutlined, CloseOutlined } from '@ant-design/icons-vue'
import AntButton from 'ant-design-vue/es/button'
import type { Group } from '@/types'
import KeyGroupSelect from './KeyGroupSelect.vue'

const props = defineProps<{
  modelValue: number[]
  groups: Group[]
  userRates: Record<number, number>
  disabled?: boolean
  loading?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [ids: number[]] }>()
const { t } = useI18n()
const availableGroups = computed(() => props.groups.filter(group => !props.modelValue.includes(group.id)))
const rows = computed(() => props.modelValue.map(id => ({
  id,
  groups: props.groups.filter(group => group.id === id || !props.modelValue.includes(group.id)),
})))

function add(id: number) {
  if (props.disabled || !availableGroups.value.some(group => group.id === id)) return
  emit('update:modelValue', [...props.modelValue, id])
}
function replace(index: number, id: number) {
  if (props.disabled || !availableGroups.value.some(group => group.id === id)) return
  emit('update:modelValue', props.modelValue.map((groupId, rowIndex) => rowIndex === index ? id : groupId))
}
function move(index: number, delta: number) {
  const ids = [...props.modelValue]
  const target = index + delta
  if (props.disabled || target < 0 || target >= ids.length) return
  const current = ids[index]
  ids[index] = ids[target]
  ids[target] = current
  emit('update:modelValue', ids)
}
function remove(index: number) {
  if (props.disabled) return
  emit('update:modelValue', props.modelValue.filter((_, rowIndex) => rowIndex !== index))
}
</script>

<template>
  <div class="keys-routing-editor" data-testid="smart-routing-editor">
    <ol v-if="rows.length" class="keys-route-list" :aria-label="t('keys.smartRouting')">
      <li v-for="(row, index) in rows" :key="row.id" class="keys-route-row" data-testid="smart-route-row">
        <span class="keys-route-order">{{ index + 1 }}</span>
        <KeyGroupSelect :value="row.id" :groups="row.groups" :user-rates="userRates"
          :disabled="disabled" :loading="loading" @change="replace(index, $event)" />
        <div class="keys-route-actions">
          <AntButton type="text" size="small" :disabled="disabled || index === 0"
            :aria-label="t('keys.smartRoutingMoveUp')" :title="t('keys.smartRoutingMoveUp')" @click="move(index, -1)">
            <template #icon><ArrowUpOutlined aria-hidden="true" /></template>
          </AntButton>
          <AntButton type="text" size="small" :disabled="disabled || index === rows.length - 1"
            :aria-label="t('keys.smartRoutingMoveDown')" :title="t('keys.smartRoutingMoveDown')" @click="move(index, 1)">
            <template #icon><ArrowDownOutlined aria-hidden="true" /></template>
          </AntButton>
          <AntButton type="text" size="small" danger :disabled="disabled"
            :aria-label="t('keys.smartRoutingRemove')" :title="t('keys.smartRoutingRemove')" @click="remove(index)">
            <template #icon><CloseOutlined aria-hidden="true" /></template>
          </AntButton>
        </div>
      </li>
    </ol>
    <KeyGroupSelect :value="null" :groups="availableGroups" :user-rates="userRates"
      :placeholder="t('keys.smartRoutingAdd')" :disabled="disabled" :loading="loading"
      data-testid="smart-route-add" @change="add" />
    <p class="keys-form-hint">{{ t('keys.smartRoutingHint') }}</p>
  </div>
</template>

<style scoped>
.keys-routing-editor { margin-block-end: 18px; }
.keys-route-list { display: grid; gap: 8px; max-height: 288px; margin: 0 0 8px; padding: 0; overflow-y: auto; list-style: none; }
.keys-route-row { display: grid; grid-template-columns: 18px minmax(0, 1fr) auto; align-items: center; gap: 8px; padding: 8px; border: 1px solid var(--ikun-line); border-radius: 6px; }
.keys-route-order { color: var(--ikun-muted); font-size: 12px; font-variant-numeric: tabular-nums; text-align: center; }
.keys-route-actions { display: flex; align-items: center; gap: 2px; }
.keys-route-actions .ant-btn { width: 26px; min-width: 26px; padding-inline: 0; }
</style>
