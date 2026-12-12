<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import AntModal from 'ant-design-vue/es/modal'
import AntButton from 'ant-design-vue/es/button'
import AntImage from 'ant-design-vue/es/image'
import AntSpin from 'ant-design-vue/es/spin'
import AntSwitch from 'ant-design-vue/es/switch'
import { CopyOutlined, DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { createLotteryPoster } from '@/utils/lotteryPoster'
import { useAppStore } from '@/stores/app'
import type { LotteryWin } from '@/api/lottery'
const props = defineProps<{ win: LotteryWin | null }>()
const emit = defineEmits<{ close: [] }>()
const appStore = useAppStore()
const url = ref('')
const busy = ref(false)
const fullEmail = ref(false)
const errorMessage = ref('')
let blob: Blob | null = null
let generation = 0
function revoke() {
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
  blob = null
}
async function renderPoster() {
  const current = ++generation
  revoke()
  errorMessage.value = ''
  const win = props.win
  if (!win) return
  busy.value = true
  try {
    const image = await createLotteryPoster(win, appStore.siteName, {
      logo: appStore.siteLogo,
      fullEmail: fullEmail.value,
    })
    if (current !== generation) return
    blob = image
    url.value = URL.createObjectURL(image)
  } catch (error) {
    if (current === generation) errorMessage.value = error instanceof Error ? error.message : '海报暂时无法生成。'
  } finally {
    if (current === generation) busy.value = false
  }
}

watch(() => props.win, () => {
  fullEmail.value = false
  void renderPoster()
}, { immediate: true })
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
  <AntModal :open="!!win" title="中奖海报" :width="420" centered class="lottery-share-modal" @cancel="emit('close')">
    <div class="lottery-poster-preview" :aria-busy="busy">
      <AntSpin v-if="busy" aria-label="正在生成海报" />
      <AntImage v-else-if="url" :src="url" :alt="`${win?.title} 中奖纪念票`" />
      <div v-else-if="errorMessage" role="alert">
        <p>{{ errorMessage }}</p>
        <AntButton @click="renderPoster"><template #icon><ReloadOutlined /></template>重新生成</AntButton>
      </div>
    </div>
    <div v-if="win?.user_email" class="lottery-share-privacy">
      <label for="lottery-full-email">显示完整邮箱</label>
      <AntSwitch id="lottery-full-email" v-model:checked="fullEmail" size="small" :disabled="busy" @change="renderPoster" />
    </div>
    <template #footer>
      <div class="lottery-share-actions">
        <AntButton :disabled="!url" @click="save">
          <template #icon><DownloadOutlined aria-hidden="true" /></template>保存海报
        </AntButton>
        <AntButton type="primary" :disabled="!url" @click="copy">
          <template #icon><CopyOutlined aria-hidden="true" /></template>复制图片
        </AntButton>
      </div>
    </template>
  </AntModal>
</template>
