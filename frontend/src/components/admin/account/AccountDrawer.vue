<script setup lang="ts">
import AntDrawer from 'ant-design-vue/es/drawer'
import { ref, watch } from 'vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import type { Account } from '@/types'
import '@/styles/account-drawer.css'

const props = withDefaults(defineProps<{
  show: boolean
  embedded?: boolean
  title: string
  account?: Pick<Account, 'platform' | 'name'> | null
  width?: 'normal' | 'wide' | 'extra-wide'
  busy?: boolean
  blocked?: boolean
  keyboard?: boolean
  nested?: boolean
  flush?: boolean
  page?: string | number
}>(), { width: 'normal', keyboard: true })
const emit = defineEmits<{ close: [] }>()
const widths = { normal: 560, wide: 760, 'extra-wide': 960 }
const body = ref<HTMLElement>()

function close() {
  if (!props.busy && !props.blocked) emit('close')
}

// 在选择器处理按键前记住展开状态，避免其收起后冒泡到抽屉，连带关闭草稿。
let selectEscape: KeyboardEvent | undefined
function rememberOpenSelect(event: KeyboardEvent) {
  selectEscape = event.target instanceof Element && event.target.closest('.ant-select-open') ? event : undefined
}

function handleEscape(event: KeyboardEvent) {
  if (selectEscape === event) event.stopPropagation()
  selectEscape = undefined
}

// 切到授权或预览步骤时，避免沿用长表单末尾的滚动位置。
watch(() => [props.show, props.page], () => {
  const viewport = props.embedded ? body.value : body.value?.closest('.ant-drawer-body')
  if (props.show && viewport) viewport.scrollTop = 0
}, { flush: 'post' })
</script>

<template>
  <!-- 抽屉在顶栏之上，二级抽屉和确认弹窗仍可独立处理操作。 -->
  <section v-if="embedded" class="account-embedded">
    <div ref="body" class="account-embedded-body"><slot /></div>
    <div v-if="$slots.footer" class="account-embedded-footer account-drawer-footer"><slot name="footer" /></div>
  </section>
  <AntDrawer v-else
    :open="show" :title="account ? undefined : title" :width="`min(100%, ${widths[width]}px)`" :root-style="{ zIndex: nested ? 49 : 48 }"
    root-class-name="account-drawer" destroy-on-close :push="false" :mask-closable="false"
    :keyboard="keyboard && !busy && !blocked" :closable="!busy && !blocked" @close="close"
  >
    <template v-if="account" #title>
      <div class="account-drawer-identity">
        <PlatformBrandIcon :platform="account.platform" :size="21" />
        <span>{{ title }}</span>
        <span class="account-drawer-name" :title="account.name">{{ account.name }}</span>
        <slot name="status" />
      </div>
    </template>
    <template v-if="$slots.extra" #extra><slot name="extra" /></template>
    <div ref="body" @keydown.esc.capture="rememberOpenSelect" @keydown.esc="handleEscape" :class="flush ? 'account-drawer-flush' : 'account-drawer-main'" :aria-busy="busy">
      <slot />
    </div>
    <template v-if="$slots.footer" #footer>
      <div class="account-drawer-footer"><slot name="footer" /></div>
    </template>
  </AntDrawer>
</template>
