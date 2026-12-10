<script setup lang="ts">
import { computed } from 'vue'
import ccSwitchSvg from '@/assets/icons/client-import/cc-switch.svg?raw'
import magpieSvg from '@/assets/icons/client-import/magpie.svg?raw'

const props = defineProps<{ app: 'ccswitch' | 'magpie' }>()

// 使用随组件打包的官方图形，避免独立资源加载失败和 SVG 渐变 ID 冲突。
const logos = { ccswitch: ccSwitchSvg, magpie: magpieSvg }
const source = computed(() => 'data:image/svg+xml,' + encodeURIComponent(logos[props.app]))
</script>

<template>
  <img class="key-import-app-icon" :data-app="app" :src="source" width="20" height="20" alt="" />
</template>

<style scoped>
.key-import-app-icon { display: block; flex: none; inline-size: 20px; block-size: 20px; object-fit: contain; }
html.dark .key-import-app-icon[data-app='magpie'] { filter: invert(1); }
</style>
