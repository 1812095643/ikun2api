<script setup lang="ts">
import sprite from '@/assets/icons/chat-work.svg?url'

// 只引用本地 SVG 图形，许可信息随图标文件一起发布。
withDefaults(defineProps<{ name: string; size?: number }>(), { size: 20 })
</script>

<template>
  <svg :width="size" :height="size" class="work-icon" aria-hidden="true" focusable="false">
    <use :href="`${sprite}#${name}`" />
  </svg>
</template>
