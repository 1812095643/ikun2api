<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import QRCode from 'qrcode'
import { CopyOutlined, DownloadOutlined, QrcodeOutlined } from '@ant-design/icons-vue'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntInput from 'ant-design-vue/es/input'
import AntSpin from 'ant-design-vue/es/spin'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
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
  <BusinessDrawer open title="分享抽奖报名" :width="460" @close="emit('close')">
    <div class="lottery-share-panel">
      <p class="lottery-share-title">{{ activity.spec.title }}</p>
      <AntAlert v-if="activity.status === 'draft'" type="info" show-icon message="可提前保存二维码；活动发布后，用户才可通过同一链接报名。" />
      <div class="lottery-share-qr">
        <img v-if="image" :src="image.url" alt="抽奖报名二维码" width="200" height="200" />
        <span v-else-if="failed" class="reward-note" role="alert">暂时无法生成二维码，请复制报名链接。</span>
        <AntSpin v-else aria-label="正在生成二维码" />
      </div>
      <label class="reward-field" for="lottery-registration-link">报名链接
        <AntInput id="lottery-registration-link" readonly :value="link" @focus="($event.target as HTMLInputElement).select()" />
      </label>
      <AntAlert v-if="copyFailed" type="warning" show-icon message="浏览器未允许复制图片，可以直接下载二维码。" />
    </div>
    <template #footer>
      <div class="lottery-registration-actions">
        <AntButton v-if="image" :href="image.url" :download="`lottery-${activity.id}.png`">
          <template #icon><DownloadOutlined aria-hidden="true" /></template>下载二维码
        </AntButton>
        <AntButton :disabled="!image" :loading="copying" @click="copyImage">
          <template #icon><QrcodeOutlined aria-hidden="true" /></template>复制二维码图片
        </AntButton>
        <AntButton type="primary" @click="copyToClipboard(link, '报名链接已复制')">
          <template #icon><CopyOutlined aria-hidden="true" /></template>复制报名链接
        </AntButton>
      </div>
    </template>
  </BusinessDrawer>
</template>
