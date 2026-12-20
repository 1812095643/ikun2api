<script setup lang="ts">
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import type { MonitorRange } from '@/api/channelMonitorV2'
import ChannelStatusCards from '@/features/channel-monitor-cards/ChannelStatusCards.vue'
import '@/styles/channel-monitor-page.css'

const { range } = useRoute().query
const ranges: MonitorRange[] = ['90m', '24h', '7d', '30d']
const initialRange = ranges.find(item => item === range)
</script>
<template><AppLayout><ChannelStatusCards :initial-range="initialRange" /></AppLayout></template>
