<template>
  <div class="table-page-layout">
    <div v-if="$slots.filters || $slots.actions" class="layout-toolbar">
      <div v-if="$slots.filters" class="layout-filters"><slot name="filters" /></div>
      <div v-if="$slots.actions" class="layout-actions"><slot name="actions" /></div>
    </div>

    <div class="layout-section-scrollable">
      <div class="card table-scroll-container"><slot name="table" /></div>
    </div>

    <div v-if="$slots.pagination" class="layout-section-fixed"><slot name="pagination" /></div>
  </div>
</template>

<style scoped>
.table-page-layout {
  display: flex;
  flex-direction: column;
  gap: var(--ikun-section-gap, 16px);
  min-width: 0;
}

.layout-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  flex-shrink: 0;
  gap: 12px;
}

.layout-filters { min-width: 0; flex: 1 1 23rem; }
.layout-actions { max-width: 100%; margin-inline-start: auto; }
.layout-section-fixed { flex-shrink: 0; }
.layout-section-scrollable { display: flex; flex: 1; flex-direction: column; min-width: 0; min-height: 0; }

.table-scroll-container {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--ikun-radius, 10px);
  border-color: var(--ikun-line, #e2e8f0);
  background: var(--ikun-panel, #fff);
  box-shadow: none;
}

.table-scroll-container :deep(.table-wrapper:not(.ikun-data-table)) {
  @apply flex-1 overflow-x-auto overflow-y-auto;
}

.table-scroll-container :deep(.ant-table-content),
.table-scroll-container :deep(.table-wrapper:not(.ikun-data-table)) {
  scrollbar-gutter: stable;
}

.table-scroll-container :deep(.table-wrapper:not(.ikun-data-table) table) {
  min-width: max-content;
  width: 100%;
}

@media (min-width: 1024px) and (min-height: 620px) {
  .table-page-layout {
    height: calc(100dvh - var(--ikun-header-height, 64px) - 2 * var(--ikun-space-y, 24px));
  }
}

@media (max-width: 767px) {
  .layout-actions { margin-inline-start: 0; }
  .table-scroll-container { height: auto; border: 0; background: transparent; }
}
</style>
