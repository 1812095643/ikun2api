<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import AntModal from 'ant-design-vue/es/modal'
import AntButton from 'ant-design-vue/es/button'
import AntImage from 'ant-design-vue/es/image'
import AntSpin from 'ant-design-vue/es/spin'
import { CopyOutlined, DownloadOutlined } from '@ant-design/icons-vue'
import { createLotteryPoster } from '@/utils/lotteryPoster'
import { useAppStore } from '@/stores/app'
import type { LotteryWin } from '@/api/lottery'
const props = defineProps<{ win: LotteryWin | null }>()
const emit = defineEmits<{ close: [] }>()
const appStore = useAppStore()
const url = ref(''),
  busy = ref(false)
let blob: Blob | null = null,
  generation = 0
function revoke() {
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
  blob = null
}
watch(
  () => props.win,
  async (win) => {
    const current = ++generation
    revoke()
    if (!win) return
    busy.value = true
    try {
      const image = await createLotteryPoster(win, appStore.siteName)
      if (current !== generation) return
      blob = image
      url.value = URL.createObjectURL(image)
    } catch (e) {
      if (current === generation)
        appStore.showError(e instanceof Error ? e.message : '海报暂时无法生成。')
    } finally {
      if (current === generation) busy.value = false
    }
  },
  { immediate: true }
)
async function copy() {
  if (!blob) return
  try {
    if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined')
      throw new Error('当前浏览器不支持复制图片，请保存海报。')
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })])
    appStore.showSuccess('图片已复制，可以直接粘贴分享')
  } catch (e) {
    appStore.showError(
      e instanceof Error && e.message.includes('不支持')
        ? e.message
        : '浏览器未允许复制图片，请使用保存海报。')
  }
}
function save() {
  if (!url.value || !props.win) return
  const a = document.createElement('a')
  a.href = url.value
  a.download = `${appStore.siteName.replace(/[\\/:*?"<>|]/g, "_")}-中奖-${props.win.id}.png`
  a.click()
}
onBeforeUnmount(() => {
  generation++
  revoke()
})
</script>
<template>
  <AntModal :open="!!win" title="中奖海报" :width="460" class="lottery-share-modal" @cancel="emit('close')">
    <div class="lottery-poster-preview">
      <AntSpin v-if="busy" tip="正在生成海报" />
      <AntImage v-if="url" :src="url" alt="包含邮箱、用户名、中奖金额和累计中奖次数的中奖海报" />
    </div>
    <p class="lottery-muted lottery-share-notice">海报会展示完整邮箱和用户名，分享前请确认。</p>
    <template #footer
      ><AntButton :disabled="!url" @click="save">
        <template #icon><DownloadOutlined aria-hidden="true" /></template>保存海报</AntButton
      ><AntButton
        type="primary"
        :disabled="!url"
        @click="copy"
      >
        <template #icon><CopyOutlined aria-hidden="true" /></template>复制图片
      </AntButton></template
    >
  </AntModal>
</template>
