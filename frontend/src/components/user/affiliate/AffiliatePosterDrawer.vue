<script setup lang="ts">
import { onMounted, onScopeDispose, ref } from 'vue'
import { DownloadOutlined } from '@ant-design/icons-vue'
import { useI18n } from 'vue-i18n'
import AntAlert from 'ant-design-vue/es/alert'
import AntButton from 'ant-design-vue/es/button'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntSpin from 'ant-design-vue/es/spin'
import { useAppStore } from '@/stores/app'
import type { FirstRechargeOffer } from '@/types/payment'
import { businessMoney } from '@/utils/business'

const props = defineProps<{ code: string; url: string; offer?: FirstRechargeOffer }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const preview = ref('')
const loading = ref(false)
const error = ref(false)
let disposed = false

function loadLogo(url: string): Promise<HTMLImageElement | null> {
  if (!url) return Promise.resolve(null)
  return new Promise(resolve => {
    const image = new Image()
    const timer = window.setTimeout(() => resolve(null), 1600)
    image.crossOrigin = 'anonymous'
    image.onload = () => { window.clearTimeout(timer); resolve(image) }
    image.onerror = () => { window.clearTimeout(timer); resolve(null) }
    image.src = url
  })
}

function centered(ctx: CanvasRenderingContext2D, value: string, y: number, width: number) {
  let text = value
  if (ctx.measureText(value).width > width) {
    const chars = Array.from(value)
    while (chars.length && ctx.measureText(chars.join('') + '…').width > width) chars.pop()
    text = chars.join('') + '…'
  }
  ctx.fillText(text, 320, y)
}

async function render() {
  loading.value = true
  error.value = false
  try {
    const [{ default: qr }, logo] = await Promise.all([import('qrcode'), loadLogo(app.siteLogo), document.fonts.ready])
    const canvas = document.createElement('canvas')
    canvas.width = 1280
    canvas.height = 1680
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('Canvas is not available')
    const qrCanvas = await qr.toCanvas(props.url, { scale: 12, margin: 4, errorCorrectionLevel: 'M' })
    ctx.scale(2, 2)
    ctx.fillStyle = '#f4f1e9'
    ctx.fillRect(0, 0, 640, 840)
    ctx.fillStyle = '#183b33'
    ctx.fillRect(0, 0, 640, 112)
    ctx.fillStyle = '#ffffff'
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'center'
    ctx.font = '500 24px "PingFang SC", "Microsoft YaHei", sans-serif'
    if (logo && logo.naturalWidth && logo.naturalHeight) {
      const scale = Math.min(42 / logo.naturalWidth, 42 / logo.naturalHeight)
      const w = logo.naturalWidth * scale
      const h = logo.naturalHeight * scale
      ctx.drawImage(logo, 320 - w / 2, 38 - h / 2, w, h)
      centered(ctx, app.siteName, 82, 540)
    } else {
      centered(ctx, app.siteName, 56, 540)
    }
    ctx.fillStyle = '#183b33'
    ctx.font = '600 48px "PingFang SC", "Microsoft YaHei", sans-serif'
    centered(ctx, props.offer ? t('affiliate.firstRecharge.headline', {
      rate: props.offer.pay_percent / 10, saving: 100 - props.offer.pay_percent,
    }) : t('affiliate.poster.invitation'), 206, 552)
    ctx.fillStyle = '#4b5e52'
    ctx.font = '400 24px "PingFang SC", "Microsoft YaHei", sans-serif'
    if (props.offer) centered(ctx, (props.offer.max_discount_usd > 0 ? t('affiliate.firstRecharge.cap', { amount: businessMoney(props.offer.max_discount_usd) }) : t('affiliate.firstRecharge.uncapped')), 263, 552)
    ctx.imageSmoothingEnabled = false
    ctx.drawImage(qrCanvas, 158, 317, 324, 324)
    ctx.fillStyle = '#183b33'
    centered(ctx, t('affiliate.poster.scan'), 682, 552)
    ctx.fillStyle = '#4b5e52'
    ctx.font = '500 20px "PingFang SC", "Microsoft YaHei", sans-serif'
    centered(ctx, t('affiliate.promoCode', { code: props.code }), 744, 552)
    ctx.fillStyle = '#c9d1c0'
    ctx.fillRect(240, 798, 160, 2)
    const blob = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/png'))
    if (!blob) throw new Error('Poster is not available')
    if (disposed) return
    if (preview.value) URL.revokeObjectURL(preview.value)
    preview.value = URL.createObjectURL(blob)
  } catch {
    if (!disposed) error.value = true
  } finally {
    if (!disposed) loading.value = false
  }
}

function download() {
  if (!preview.value) return
  const link = document.createElement('a')
  link.href = preview.value
  link.download = `invite-${props.code}.png`
  link.click()
}

onMounted(render)
onScopeDispose(() => {
  disposed = true
  if (preview.value) URL.revokeObjectURL(preview.value)
})
</script>

<template>
  <AntDrawer open :title="t('affiliate.poster.title')" width="min(100vw, 460px)" root-class-name="affiliate-poster-drawer" @close="emit('close')">
    <div v-if="loading" class="poster-loading" role="status"><AntSpin />{{ t('common.loading') }}</div>
    <AntAlert v-else-if="error" type="warning" show-icon :message="t('affiliate.poster.retry')">
      <template #action><AntButton type="link" @click="render">{{ t('common.refresh') }}</AntButton></template>
    </AntAlert>
    <img v-else-if="preview" class="poster-preview" :src="preview" :alt="t('affiliate.poster.title')" />
    <template #footer>
      <AntButton block type="primary" class="poster-download" :disabled="!preview || loading" @click="download">
        <template #icon><DownloadOutlined aria-hidden="true" /></template>{{ t('affiliate.poster.download') }}
      </AntButton>
    </template>
  </AntDrawer>
</template>

<style scoped>
:global(.affiliate-poster-drawer .ant-drawer-header-title) { flex-direction: row-reverse; gap: 8px; }
:global(.affiliate-poster-drawer .ant-drawer-close) { margin-inline-end: 0; }
.poster-preview { display: block; width: min(100%, 370px); margin-inline: auto; border-radius: 6px; }
.poster-loading { display: grid; justify-items: center; gap: 14px; padding-block: 45px; }
.poster-download.ant-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.poster-download :deep(.anticon + span) { margin-inline-start: 0; }
</style>
