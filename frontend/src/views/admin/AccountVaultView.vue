<script setup lang="ts">
import { useRouter, useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import ReloginView from '@/views/workspace/ReloginView.vue'
const route = useRoute()
const router = useRouter()
function switchTab(tab: string) {
  void router.replace({ query: { ...route.query, tab: tab === 'vault' ? undefined : tab } })
}
</script>

<template>
  <AppLayout>
    <ReloginView :initial-tab="String(route.query.tab || 'vault')" @change="switchTab" />
  </AppLayout>
</template>
