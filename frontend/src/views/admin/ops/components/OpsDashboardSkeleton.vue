<script setup lang="ts">
import AntCard from 'ant-design-vue/es/card'
import AntSkeleton from 'ant-design-vue/es/skeleton'
</script>

<template>
  <div class="ops-pane">
    <AntCard class="ops-overview" size="small" aria-busy="true">
      <AntSkeleton active :paragraph="{ rows: 1 }" />
      <div class="ops-summary">
        <div class="ops-tile"><AntSkeleton active :paragraph="{ rows: 6 }" /></div>
        <div class="ops-metrics">
          <div v-for="i in 6" :key="i" class="ops-tile"><AntSkeleton active :paragraph="{ rows: 2 }" /></div>
        </div>
      </div>
      <div class="ops-host-grid">
        <div v-for="i in 3" :key="i" class="ops-tile"><AntSkeleton active :paragraph="{ rows: 2 }" /></div>
      </div>
      <div class="ops-resources">
        <div v-for="i in 6" :key="i" class="ops-tile"><AntSkeleton active :paragraph="{ rows: 1 }" /></div>
      </div>
    </AntCard>
    <div class="ops-trend-pair ops-trend-pair--traffic">
      <AntCard v-for="i in 2" :key="i" class="ops-chart" size="small"><AntSkeleton active :paragraph="{ rows: 5 }" /></AntCard>
    </div>
  </div>
</template>
