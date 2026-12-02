<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import QRCode from 'qrcode'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import type { LotteryActivity } from '@/api/lottery'

const props = defineProps<{ activity: LotteryActivity }>()
const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const app = useAppStore()
const { copyToClipboard } = useClipboard()
const link = computed(() => new URL(router.resolve({
  name: 'WorkspaceLottery', query: { activity: String(props.activity.id) },
}).href, window.location.origin).href)
const image = shallowRef<{ png: Blob; url: string }>()
const failed = shallowRef(false)
const copying = shallowRef(false)
const copyFailed = shallowRef(false)

function clearImage() {
  if (image.value) URL.revokeObjectURL(image.value.url)
  image.value = undefined
}

watch(link, async (value, _, onCleanup) => {
  let cancelled = false
  onCleanup(() => { cancelled = true })
  clearImage()
  failed.value = false
  copyFailed.value = false
  try {
    const canvas = await QRCode.toCanvas(value, { width: 360, margin: 3, errorCorrectionLevel: 'M' })
    const png = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('Unable to generate PNG')), 'image/png')
    })
    if (!cancelled) image.value = { png, url: URL.createObjectURL(png) }
  } catch {
    if (!cancelled) failed.value = true
  }
}, { immediate: true })
onBeforeUnmount(clearImage)

async function copyImage() {
  if (!image.value || copying.value) return
  copying.value = true
  copyFailed.value = false
  try {
    if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined') throw new Error('Image clipboard unavailable')
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': image.value.png })])
    app.showSuccess('报名二维码已复制')
  } catch {
    copyFailed.value = true
  } finally {
    copying.value = false
  }
}
</script>

<template>
  <BaseDialog show width="narrow" title="分享抽奖报名" :z-index="75" @close="emit('close')">
    <div class="space-y-4">
      <p class="break-words text-sm font-semibold text-gray-900 dark:text-dark-100">{{ activity.spec.title }}</p>
      <p v-if="activity.status === 'draft'" class="text-sm text-gray-600 dark:text-dark-300">可先保存这张二维码，活动发布后用户可通过同一链接报名。</p>
      <div class="flex min-h-44 items-center justify-center rounded-xl bg-gray-50 p-3 dark:bg-dark-700">
        <img v-if="image" :src="image.url" alt="抽奖报名二维码" width="200" height="200" class="rounded-lg bg-white" />
        <p v-else-if="failed" role="alert" class="text-sm text-gray-600 dark:text-dark-300">暂时无法生成二维码，请复制报名链接。</p>
        <p v-else role="status" class="text-sm text-gray-600 dark:text-dark-300">正在生成二维码…</p>
      </div>
      <label class="block space-y-1.5 text-sm font-medium text-gray-700 dark:text-dark-200">
        <span>报名链接</span>
        <input readonly :value="link" class="input text-sm" @focus="($event.target as HTMLInputElement).select()" />
      </label>
      <p v-if="copyFailed" class="text-sm text-gray-600 dark:text-dark-300" role="status">
        当前浏览器暂时无法复制图片，可
        <a v-if="image" :href="image.url" :download="`lottery-${activity.id}.png`" class="text-primary-600 underline dark:text-primary-300">保存二维码图片</a>。
      </p>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="copyToClipboard(link, '报名链接已复制')"><Icon name="copy" size="sm" />复制报名链接</button>
      <button type="button" class="btn btn-primary" :disabled="!image || copying" @click="copyImage"><Icon name="clipboard" size="sm" />复制二维码图片</button>
    </template>
  </BaseDialog>
</template>
