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
import { getConsoleFontFamily } from '@/utils/consoleTypography'
import { sanitizeUrl } from '@/utils/url'
import flightArt from '@/assets/landing/invitation-flight.webp'

const props = defineProps<{ code: string; url: string; offer?: FirstRechargeOffer }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const app = useAppStore()
const preview = ref('')
const loading = ref(false)
const error = ref(false)
let disposed = false

function loadImage(url: string, timeout: number): Promise<HTMLImageElement | null> {
  if (!url) return Promise.resolve(null)
  return new Promise(resolve => {
    const image = new Image()
    const timer = window.setTimeout(() => resolve(null), timeout)
    image.crossOrigin = 'anonymous'
    image.onload = () => { window.clearTimeout(timer); resolve(image) }
    image.onerror = () => { window.clearTimeout(timer); resolve(null) }
    image.src = url
  })
}

const ink = '#10284c'
const blue = '#125ee7'

function drawBrand(ctx: CanvasRenderingContext2D, logo: HTMLImageElement | null, font: string) {
  let left = 72
  if (logo?.naturalWidth && logo.naturalHeight) {
    const scale = Math.min(76 / logo.naturalWidth, 76 / logo.naturalHeight)
    const width = logo.naturalWidth * scale
    const height = logo.naturalHeight * scale
    ctx.save()
    ctx.beginPath()
    ctx.roundRect(left, 60, 76, 76, 18)
    ctx.clip()
    ctx.fillStyle = '#fff'
    ctx.fill()
    ctx.drawImage(logo, left + (76 - width) / 2, 98 - height / 2, width, height)
    ctx.restore()
    left += 96
  }
  ctx.fillStyle = ink
  ctx.font = `600 42px ${font}`
  ctx.fillText(app.siteName, left, 98, 790 - left)
  ctx.fillStyle = '#30629b'
  ctx.font = 'bold 28px Arial, sans-serif'
  ctx.textAlign = 'right'
  ctx.letterSpacing = '5px'
  ctx.fillText('INVITATION', 1053, 99)
  ctx.textAlign = 'left'
  ctx.letterSpacing = '0px'
  for (const [i, color] of ['#96c9ff', '#519bfa', blue].entries()) {
    ctx.save()
    ctx.translate(1078 + i * 20, 98)
    ctx.transform(1, 0, -.34, 1, 0, 0)
    ctx.fillStyle = color
    ctx.fillRect(-6, -16, 12, 32)
    ctx.restore()
  }
}

function drawOffer(ctx: CanvasRenderingContext2D, title: string, terms: string, font: string) {
  // 折扣数字与正文共用译文的顺序，中文折数和英文百分比都不截断。
  const parts = title.split(/(\d+(?:\.\d+)?%?)/).filter(Boolean).map(text => {
    const accent = /^\d/.test(text)
    ctx.font = accent ? 'italic 900 200px Arial, sans-serif' : `800 126px ${font}`
    return { text, font: ctx.font, width: ctx.measureText(text).width, accent }
  })
  const scale = Math.min(1, 1056 / parts.reduce((sum, part) => sum + part.width, 0))
  ctx.save()
  ctx.translate(72, terms ? 261 : 290)
  ctx.scale(scale, scale)
  for (const part of parts) {
    ctx.font = part.font
    ctx.fillStyle = part.accent ? blue : ink
    ctx.fillText(part.text, 0, part.accent ? 10 : 0)
    ctx.translate(part.width, 0)
  }
  ctx.restore()
  ctx.font = `500 40px ${font}`
  ctx.fillStyle = '#24486e'
  ctx.fillText(terms, 76, 398, 1050)
}

function drawTicket(ctx: CanvasRenderingContext2D, qrCanvas: HTMLCanvasElement, font: string) {
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 1160, 1200, 440)
  ctx.beginPath()
  for (let x = 0; x <= 1200; x += 32) {
    ctx.moveTo(x, 1160)
    ctx.arc(x, 1160, 16, Math.PI, Math.PI * 2)
  }
  ctx.fill()

  ctx.fillStyle = ink
  ctx.font = `700 62px ${font}`
  const scan = t('affiliate.poster.scan')
  ctx.fillText(scan, 76, 1279, 468)
  ctx.save()
  ctx.translate(112 + Math.min(468, ctx.measureText(scan).width), 1283)
  ctx.strokeStyle = blue
  ctx.lineWidth = 7
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  ctx.stroke(new Path2D('M0 14 Q60 -26 126 2 M102 -22 L126 2 L96 14'))
  ctx.restore()

  ctx.fillStyle = '#587394'
  ctx.font = `500 38px ${font}`
  ctx.fillText(t('affiliate.firstRecharge.referralCode'), 76, 1402, 610)
  ctx.fillStyle = blue
  ctx.font = 'bold 66px Consolas, Menlo, monospace'
  ctx.letterSpacing = '3px'
  ctx.fillText(props.code, 73, 1480, 620)
  ctx.letterSpacing = '0px'

  // 二维码保持原生像素和四模块静区，下载和预览使用同一份 PNG。
  ctx.drawImage(qrCanvas, 746, 1180)
  for (let i = 0; i < 17; i++) {
    ctx.fillStyle = i % 2 ? '#ffa582' : blue
    ctx.fill(new Path2D(`M${i * 76 - 24} 1600 l18 -18 h44 l-18 18 Z`))
  }
}

async function render() {
  loading.value = true
  error.value = false
  try {
    const font = getConsoleFontFamily() ?? 'sans-serif'
    const title = props.offer ? t('affiliate.firstRecharge.headline', {
      rate: props.offer.pay_percent / 10, saving: 100 - props.offer.pay_percent,
    }) : t('affiliate.poster.invitation')
    const terms = !props.offer ? '' : props.offer.max_discount_usd > 0
      ? t('affiliate.firstRecharge.cap', { amount: businessMoney(props.offer.max_discount_usd) })
      : t('affiliate.firstRecharge.uncapped')
    const logoUrl = sanitizeUrl(app.siteLogo || '', { allowRelative: true, allowDataUrl: true })
    const [{ default: qr }, art, logo] = await Promise.all([
      import('qrcode'), loadImage(flightArt, 12000), loadImage(logoUrl || '/logo.svg', 1800),
      document.fonts.load(`40px ${font}`, [app.siteName, title, terms, t('affiliate.poster.scan'), t('affiliate.firstRecharge.referralCode')].join('')).catch(() => []),
    ])
    if (disposed) return
    if (!art) throw new Error('Poster artwork is not available')
    const canvas = document.createElement('canvas')
    canvas.width = 1200
    canvas.height = 1600
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('Canvas is not available')
    const qrCanvas = await qr.toCanvas(props.url, { width: 392, margin: 4, errorCorrectionLevel: 'Q', color: { dark: ink } })
    ctx.drawImage(art, 0, 0, 1200, 1200)
    ctx.textBaseline = 'middle'
    drawBrand(ctx, logo, font)
    drawOffer(ctx, title, terms, font)
    drawTicket(ctx, qrCanvas, font)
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
:global(.affiliate-poster-drawer .ant-drawer-body) {
  display: grid;
  align-items: center;
  background: rgb(117 149 192 / .08);
  padding: clamp(14px, 4vw, 24px);
}
.poster-preview {
  display: block;
  width: min(100%, max(264px, calc((100dvh - 166px) * .75)));
  margin-inline: auto;
  border-radius: 12px;
  box-shadow: 0 0 0 1px rgb(18 53 97 / .05), 0 3px 8px rgb(18 53 97 / .07), 0 16px 32px rgb(18 53 97 / .1);
}
.poster-loading { display: grid; justify-items: center; gap: 14px; padding-block: 45px; }
.poster-download.ant-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.poster-download :deep(.anticon + span) { margin-inline-start: 0; }
</style>
