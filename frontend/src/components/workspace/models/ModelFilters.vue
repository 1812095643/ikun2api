<script setup lang="ts">
import AntButton from 'ant-design-vue/es/button'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { platformLabel } from '@/utils/platformColors'
import type { ModelPlazaGroup } from '@/api/modelPlaza'
defineProps<{ platforms: string[]; counts: Record<string, number>; total: number; groups: ModelPlazaGroup[]; platform: string; group: string }>()
const emit = defineEmits<{ platform: [value: string]; group: [value: string]; reset: [] }>()
</script>

<template>
  <aside class="catalog-filters" aria-label="模型筛选">
    <div class="filter-heading"><span>筛选</span><AntButton class="filter-reset" type="text" size="small" @click="emit('reset')">重置</AntButton></div>
    <section class="filter-section">
      <h2>供应商</h2>
      <div class="filter-options">
        <AntButton class="filter-option" :aria-pressed="!platform" @click="emit('platform', '')">
          <span class="filter-option-label">全部供应商</span><small>{{ total }}</small>
        </AntButton>
        <AntButton v-for="item in platforms" :key="item" class="filter-option" :aria-pressed="platform === item" @click="emit('platform', item)">
          <PlatformBrandIcon :platform="item" :size="17" /><span class="filter-option-label">{{ platformLabel(item) }}</span><small>{{ counts[item] }}</small>
        </AntButton>
      </div>
    </section>
    <section class="filter-section">
      <h2>可用分组</h2>
      <div class="filter-options group-options">
        <AntButton class="filter-option" :aria-pressed="!group" @click="emit('group', '')">
          <span class="filter-option-label">全部分组</span><small>{{ groups.length }}</small>
        </AntButton>
        <AntButton v-for="item in groups" :key="item.id" class="filter-option" :aria-pressed="group === String(item.id)" :title="item.name" @click="emit('group', String(item.id))">
          <PlatformBrandIcon :platform="item.platform" :size="15" />
          <span class="filter-option-label">{{ item.name }}</span><small>{{ item.user_rate_multiplier ?? item.rate_multiplier }}×</small>
        </AntButton>
      </div>
    </section>
  </aside>
</template>

<style scoped>
.catalog-filters { min-width: 0; }
.filter-heading { display: flex; justify-content: space-between; align-items: center; margin-bottom: 25px; font-size: 16px; font-weight: 650; }
.filter-reset.ant-btn { color: var(--ws-muted); font-size: 11px; font-weight: 400; }
.filter-section + .filter-section { margin-top: 28px; }
.filter-section h2 { color: var(--ws-muted); font-size: 11px; font-weight: 500; margin-bottom: 10px; padding-left: 8px; }
.filter-options { display: flex; flex-direction: column; gap: 7px; }
.filter-option.ant-btn {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 8px;
  height: auto;
  min-height: 37px;
  padding: 8px 10px;
  border-radius: 9px;
  border-color: var(--ws-line);
  background: var(--ws-surface);
  color: var(--ws-text);
  box-shadow: none;
  text-align: left;
  font-size: 12px;
}
.filter-option-label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.filter-options small { flex-shrink: 0; margin-left: auto; color: var(--ws-muted); background: var(--ws-soft); border-radius: 5px; padding: 1px 5px; font-size: 10px; }
.filter-option.ant-btn:not([aria-pressed='true']):hover { background: var(--ws-soft); }
.filter-option.ant-btn[aria-pressed='true'] {
  background: color-mix(in srgb, var(--ws-primary) 10%, var(--ws-surface));
  border-color: color-mix(in srgb, var(--ws-primary) 28%, var(--ws-line));
  color: var(--ws-primary);
  font-weight: 600;
}
.filter-option.ant-btn[aria-pressed='true']:hover { border-color: var(--ws-primary); }
@media (max-width: 1100px) {
  .filter-heading { display: none; }
  .catalog-filters { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; margin-bottom: 20px; }
  .filter-section + .filter-section { margin: 0; }
  .filter-options { flex-direction: row; flex-wrap: wrap; }
  .filter-option.ant-btn { gap: 6px; }
  .filter-option-label { max-width: 170px; }
}
@media (max-width: 650px) {
  .catalog-filters { grid-template-columns: 1fr; gap: 12px; }
  .filter-options { flex-wrap: nowrap; overflow-x: auto; padding: 2px; }
  .filter-option.ant-btn { flex-shrink: 0; min-height: 40px; }
  .filter-section h2 { margin-bottom: 6px; }
}
</style>
