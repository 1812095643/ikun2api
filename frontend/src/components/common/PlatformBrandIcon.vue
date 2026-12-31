<script setup lang="ts">
import { computed } from 'vue'
import PlatformIcon from './PlatformIcon.vue'
import ModelIcon from './ModelIcon.vue'
import { VideoCameraFilled } from '@ant-design/icons-vue'
import antigravity from '@/assets/icons/providers/antigravity.svg'
import claude from '@/assets/icons/providers/claude.svg'
import cline from '@/assets/icons/providers/cline.svg'
import commandCode from '@/assets/icons/providers/command-code.png'
import deepseek from '@/assets/icons/providers/deepseek.svg'
import gemini from '@/assets/icons/providers/gemini.png'
import grok from '@/assets/icons/providers/grok.png'
import kimi from '@/assets/icons/providers/kimi.svg'
import kimiDark from '@/assets/icons/providers/kimi-dark.svg'
import minimax from '@/assets/icons/providers/minimax.png'
import openai from '@/assets/icons/providers/openai.svg'
import qwen from '@/assets/landing/qwen.png'
import opencode from '@/assets/icons/providers/opencode.svg'
import opencodeDark from '@/assets/icons/providers/opencode-dark.svg'
import typesafe from '@/assets/icons/providers/typesafe.png'
import zhipu from '@/assets/icons/providers/zhipu.png'

const props = withDefaults(defineProps<{ platform: string; size?: number }>(), { size: 18 })

// 使用厂商官网或品牌包原图，不套用站内的平台分类色。
const logos = new Map<string, { src: string; darkSrc?: string }>([
  ['anthropic', { src: claude }],
  ['openai', { src: openai }],
  ['gemini', { src: gemini }],
  ['antigravity', { src: antigravity }],
  ['grok', { src: grok }],
  ['kimi', { src: kimi, darkSrc: kimiDark }],
  ['zhipu', { src: zhipu }],
  ['qwen', { src: qwen }],
  ['deepseek', { src: deepseek }],
  ['minimax', { src: minimax }],
  ['opencode_go', { src: opencode, darkSrc: opencodeDark }],
  ['typesafe', { src: typesafe }],
  ['command_code', { src: commandCode }],
  ['cline', { src: cline }],
])
const logo = computed(() => logos.get(props.platform))
</script>

<template>
  <span v-if="logo" class="platform-brand-icon" :class="{ 'has-dark-asset': logo.darkSrc }" :data-brand="platform" aria-hidden="true">
    <img class="platform-brand-default" :src="logo.src" alt="" :width="size" :height="size" />
    <img v-if="logo.darkSrc" class="platform-brand-dark" :src="logo.darkSrc" alt="" :width="size" :height="size" />
  </span>
  <span v-else class="platform-brand-icon" :data-brand="platform" aria-hidden="true">
    <ModelIcon v-if="platform === 'muse' || platform === 'doubao'" :model="platform" :size="size + 'px'" />
    <VideoCameraFilled v-else-if="platform === 'video'" :style="{ fontSize: size + 'px' }" />
    <PlatformIcon v-else :platform="platform" :style="{ width: `${size}px`, height: `${size}px` }" />
  </span>
</template>

<style scoped>
.platform-brand-icon { display: grid; flex: none; place-items: center; }
.platform-brand-icon img { width: v-bind('size + "px"'); height: v-bind('size + "px"'); object-fit: contain; }
.platform-brand-icon .platform-brand-dark { display: none; }
.platform-brand-icon:is([data-brand='muse'], [data-brand='doubao']) { border-radius: 3px; background: white; }
html.dark .platform-brand-icon.has-dark-asset .platform-brand-default { display: none; }
html.dark .platform-brand-icon .platform-brand-dark { display: block; }
html.dark .platform-brand-icon[data-brand='cline'] { border-radius: 3px; background: #f0eff3; }
</style>
