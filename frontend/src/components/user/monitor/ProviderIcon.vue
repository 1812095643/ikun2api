<script setup lang="ts">
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { isKnownPlatform } from '@/constants/platformCatalog'

withDefaults(defineProps<{ provider: string; size?: number }>(), { size: 20 })
</script>

<template>
  <PlatformBrandIcon v-if="isKnownPlatform(provider)" :platform="provider" :size="size" />
  <span v-else class="inline-flex items-center justify-center font-bold text-gray-500" aria-hidden="true"
    :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${Math.round(size * 0.5)}px` }">
    {{ (provider || '?').charAt(0).toUpperCase() }}
  </span>
</template>
