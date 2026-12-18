<script setup lang="ts">
import { computed, ref } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import AntCheckbox from 'ant-design-vue/es/checkbox'
import AntPopover from 'ant-design-vue/es/popover'
import AntSwitch from 'ant-design-vue/es/switch'
import { TableOutlined } from '@ant-design/icons-vue'
import { balanceColumns, type BalanceColumn, type UpstreamBalanceDisplay } from '@/api/upstreamBalances'

const props = defineProps<{ display: UpstreamBalanceDisplay; disabled?: boolean }>()
const emit = defineEmits<{ toggle: [key: BalanceColumn]; compact: []; reset: [] }>()
const open = ref(false)
const custom = computed(() => props.display.order.length || props.display.hidden.length || props.display.hidden_columns.length ||
  !props.display.compact || props.display.sort_by !== 'manual')
</script>

<template>
  <AntPopover v-model:open="open" trigger="click" placement="bottomRight" title="列表设置" destroy-tooltip-on-hide>
    <template #content>
      <div class="display-options" role="group" aria-label="显示列" @keydown.esc.stop="open = false">
        <AntCheckbox v-for="column in balanceColumns" :key="column.key" :checked="!display.hidden_columns.includes(column.key)"
          @change="emit('toggle', column.key)">{{ column.label }}</AntCheckbox>
        <label>紧凑行高 <AntSwitch size="small" :checked="display.compact" @change="emit('compact')" /></label>
        <AntButton type="link" size="small" :disabled="!custom" @click="emit('reset'); open = false">恢复默认视图</AntButton>
      </div>
    </template>
    <AntButton aria-label="列表设置" title="列表设置" :aria-expanded="open" :disabled="disabled" @keydown.esc.stop="open = false">
      <template #icon><TableOutlined /></template><span class="tool-label">列设置</span>
    </AntButton>
  </AntPopover>
</template>

<style scoped>
.display-options { display: grid; gap: 9px; min-width: 156px; }
.display-options .ant-checkbox-wrapper { margin-inline-start: 0; }
.display-options label:has(.ant-switch) { display: flex; align-items: center; justify-content: space-between; padding-top: 9px; border-top: 1px solid #8883; }
.display-options .ant-btn { justify-self: start; padding: 0; }
</style>
