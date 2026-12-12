<template>
  <ChannelStatusV1View v-if="isV1" />
  <ChannelStatusCardsView v-else />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import ChannelStatusCardsView from './ChannelStatusCardsView.vue'
import { isChannelMonitorV1Mode } from '@/utils/featureFlags'
import ChannelStatusV1View from './ChannelStatusV1View.vue'
import '@/styles/channel-monitor-page.css'

const isV1 = computed(() => isChannelMonitorV1Mode())
</script>
