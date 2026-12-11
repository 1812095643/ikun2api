<template>
  <div class="usage-filter-layout">
    <div class="usage-filter-fields" data-testid="usage-filter-fields">
      <slot />
    </div>
    <div v-if="$slots.actions" class="usage-filter-actions" data-testid="usage-filter-actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped>
.usage-filter-layout { display: grid; gap: 8px; min-width: 0; }
.usage-filter-fields {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(134px, 1fr));
  align-items: end;
  gap: 8px 10px;
  min-width: 0;
}
.usage-filter-fields > :slotted(.usage-filter-field) { display: grid; gap: 4px; min-width: 0; }
.usage-filter-fields :deep(.usage-filter-label) {
  color: var(--ikun-muted, inherit);
  font-size: 12px;
  line-height: 18px;
}
.usage-filter-fields :deep(.ant-select) { width: 100%; min-width: 0; }
.usage-filter-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 6px; }
.usage-filter-fields:empty {
  display: none;
}
@media (max-width: 365px) {
  .usage-filter-fields { grid-template-columns: repeat(auto-fill, minmax(115px, 1fr)); }
}
</style>
