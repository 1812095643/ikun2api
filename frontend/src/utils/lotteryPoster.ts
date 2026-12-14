import { resolveSiteName } from '@/utils/branding'
import { getConsoleFontFamily } from '@/utils/consoleTypography'
import { paperPlane } from '@/utils/paperPlane'
import { sanitizeUrl } from '@/utils/url'
import { lotteryMoney, lotteryTime, prizeNames, type LotteryWin } from '@/api/lottery'

type Context = CanvasRenderingContext2D
const width = 1080
const skyHeight = 916
const ink = '#102c3c'
const paper = '#fffcf3'
const muted = '#576a71'
const gold = '#ffda85'

function wrap(ctx: Context, text: string, maxWidth: number) {
  const lines: string[] = []
  let line = ''
  for (const character of text) {
    if (line && ctx.measureText(line + character).width > maxWidth) {
      lines.push(line)
      line = ''
    }
    line += character
  }
  if (line) lines.push(line)
  return lines
}

function sparkle(ctx: Context, x: number, y: number, radius: number) {
  ctx.save()
  ctx.translate(x, y)
  ctx.beginPath()
  ctx.moveTo(0, -radius)
  for (let i = 0; i < 4; i++) {
    ctx.quadraticCurveTo(radius * .08, -radius * .08, radius, 0)
    ctx.rotate(Math.PI / 2)
  }
  ctx.fill()
  ctx.restore()
}

function drawSky(ctx: Context) {
  const sky = ctx.createLinearGradient(0, 0, 0, skyHeight)
  sky.addColorStop(0, '#0a1e31')
  sky.addColorStop(.46, '#0c3d53')
  sky.addColorStop(.77, '#23918e')
  sky.addColorStop(1, '#a6d9bc')
  ctx.fillStyle = sky
  ctx.fillRect(0, 0, width, skyHeight)
  const dawn = ctx.createRadialGradient(645, 914, 34, 645, 914, 385)
  dawn.addColorStop(0, '#ffdc85')
  dawn.addColorStop(.55, '#ffd98866')
  dawn.addColorStop(1, '#ffd98800')
  ctx.fillStyle = dawn
  ctx.fillRect(0, 510, width, skyHeight - 510)

  // 固定星群的位置，切换邮箱显示时保持同一张插画。
  ctx.fillStyle = '#fff4c9'
  for (let i = 1; i <= 124; i++) {
    const x = (i * 613) % width
    const y = 120 + (i * i * 17 + i * 131) % 690
    if (x > 220 && x < 860 && y < 540) continue
    ctx.globalAlpha = .25 + (i % 6) * .11
    if (i % 7 === 0) sparkle(ctx, x, y, 8 + i % 10)
    else ctx.fillRect(x, y, 2 + i % 3, 2 + i % 3)
  }
  ctx.globalAlpha = 1
  for (const [x, y, radius] of [[112, 274, 146], [981, 472, 162], [846, 198, 62]]) {
    ctx.save()
    ctx.translate(x, y)
    ctx.lineCap = 'round'
    for (let i = 0; i < 32; i++) {
      ctx.rotate(Math.PI / 16)
      ctx.strokeStyle = i % 2 ? '#ffe2a5a6' : '#9defdf80'
      ctx.lineWidth = i % 2 ? 3 : 2
      ctx.beginPath()
      ctx.moveTo(0, radius * .24)
      ctx.lineTo(0, radius * (i % 2 ? .82 : .57))
      ctx.stroke()
      if (i % 2) ctx.fillRect(-1.5, radius, 3, 6)
    }
    sparkle(ctx, 0, 0, 17)
    ctx.restore()
  }

  // 远山、日出与近景分层，给航迹和纸飞机留出天空。
  ctx.fillStyle = '#ffedb4'
  ctx.beginPath()
  ctx.arc(645, 872, 69, 0, Math.PI * 2)
  ctx.fill()
  const ridges = [
    ['#48988f', 'M0 791 Q114 740 251 814 T520 845 Q598 834 676 860 Q771 830 857 815 T1080 750'],
    ['#216879', 'M0 752 Q116 807 205 811 T432 864 Q516 854 589 877 Q714 900 831 840 T1080 795'],
    ['#114356', 'M0 803 Q80 764 237 840 T489 892 Q688 919 836 866 T1080 856'],
    ['#092b3e', 'M0 850 Q158 813 287 877 T590 904 Q711 912 891 878 T1080 832'],
  ]
  for (const [color, path] of ridges) {
    ctx.fillStyle = color
    ctx.fill(new Path2D(`${path} L1080 ${skyHeight} H0 Z`))
  }

  ctx.save()
  ctx.setLineDash([10, 14])
  ctx.lineCap = 'round'
  ctx.lineWidth = 4
  ctx.strokeStyle = '#ffefbf'
  ctx.stroke(new Path2D('M-10 732 C135 584 258 797 356 703 C463 597 272 555 288 675 C304 792 430 764 546 678'))
  ctx.restore()
  ctx.save()
  ctx.translate(621, 668)
  ctx.rotate(.18)
  ctx.scale(1.16, 1.16)
  ctx.translate(-612, -154)
  const folds = ['#fff5c5', '#ffbe4d', '#d5662e', '#ffda76', '#fffbed', '#ffe099', '#e78c36', '#a74722']
  paperPlane.forEach(([a, b, c], index) => {
    ctx.fillStyle = folds[index]
    ctx.beginPath()
    ctx.moveTo(...a)
    ctx.lineTo(...b)
    ctx.lineTo(...c)
    ctx.fill()
  })
  ctx.restore()
}

async function getLogo(src?: string) {
  const logo = new Image()
  logo.crossOrigin = 'anonymous'
  logo.src = sanitizeUrl(src || '', { allowRelative: true, allowDataUrl: true }) || '/logo.svg'
  try {
    await logo.decode()
    return logo
  } catch {
    return null
  }
}

function drawPrize(ctx: Context, win: LotteryWin, site: string, logo: HTMLImageElement | null, font: string) {
  ctx.save()
  ctx.beginPath()
  ctx.roundRect(66, 58, 64, 64, 16)
  ctx.clip()
  ctx.fillStyle = paper
  ctx.fill()
  if (logo) ctx.drawImage(logo, 66, 58, 64, 64)
  else {
    ctx.fillStyle = ink
    sparkle(ctx, 98, 90, 24)
  }
  ctx.restore()
  ctx.fillStyle = paper
  ctx.font = `34px ${font}`
  ctx.fillText(site, 148, 103, 570)
  ctx.textAlign = 'right'
  ctx.font = `26px ${font}`
  ctx.fillStyle = '#b9d8d9'
  ctx.fillText(`NO. ${String(win.id).padStart(6, '0')}`, 1014, 100, 265)

  ctx.textAlign = 'center'
  ctx.fillStyle = gold
  ctx.font = `64px ${font}`
  ctx.fillText(prizeNames[win.prize_key], 540, 247)
  for (const x of [397, 683]) sparkle(ctx, x, 223, 17)
  const amount = `$${lotteryMoney(win.amount)}`
  ctx.font = `200px ${font}`
  const size = Math.min(200, Math.floor(200 * 920 / ctx.measureText(amount).width))
  ctx.font = `${size}px ${font}`
  const metrics = ctx.measureText(amount)
  const foil = ctx.createLinearGradient(0, 298, 0, 468)
  foil.addColorStop(0, '#fffce5')
  foil.addColorStop(.58, '#ffe49c')
  foil.addColorStop(1, '#ffc05b')
  ctx.fillStyle = foil
  ctx.fillText(amount, 540, 375 + (metrics.actualBoundingBoxAscent - metrics.actualBoundingBoxDescent) / 2, 920)
  ctx.fillStyle = '#e0f5ed'
  ctx.font = `34px ${font}`
  ctx.fillText(win.claimed_at ? '奖金已存入账户余额' : '账户余额奖励 · 待领取', 540, 534)
}

function drawTicket(ctx: Context, win: LotteryWin, fullEmail: boolean, font: string) {
  const email = win.user_email?.trim() ?? ''
  const mask = (text: string) => fullEmail ? text : text.replace(/[^\s@]+@[^\s@]+/g, value => `${value[0]}***@${value.split('@')[1]}`)
  const username = mask(win.user_name?.trim() || '幸运用户')
  ctx.textAlign = 'left'
  ctx.fillStyle = ink
  ctx.font = `46px ${font}`
  const title = wrap(ctx, win.title, 936)
  const drawTitle = title.slice(0, 2)
  if (title.length > 2) drawTitle[1] = drawTitle[1].slice(0, -1) + '…'
  drawTitle.forEach((line, i) => ctx.fillText(line, 72, 1013 + i * 59, 936))
  const split = drawTitle.length > 1 ? 1124 : 1086
  ctx.save()
  ctx.strokeStyle = '#c3c9bd'
  ctx.lineWidth = 3
  ctx.setLineDash([12, 12])
  ctx.beginPath()
  ctx.moveTo(0, split)
  ctx.lineTo(width, split)
  ctx.stroke()
  ctx.restore()
  for (const x of [0, width]) {
    ctx.fillStyle = ink
    ctx.beginPath()
    ctx.arc(x, split, 21, 0, Math.PI * 2)
    ctx.fill()
  }
  ctx.fillStyle = muted
  ctx.font = `30px ${font}`
  ctx.fillText('获奖用户', 72, split + 76)
  ctx.textAlign = 'right'
  ctx.fillText('累计中奖', 1008, split + 76)
  ctx.fillStyle = ink
  ctx.font = `43px ${font}`
  ctx.fillText(`${win.win_count || 1} 次`, 1008, split + 140, 230)
  ctx.textAlign = 'left'
  const names = wrap(ctx, username, 675)
  names.forEach((name, i) => ctx.fillText(name, 72, split + 140 + i * 53))
  ctx.font = `31px ${font}`
  ctx.fillStyle = muted
  const emails = wrap(ctx, mask(email), 936)
  emails.forEach((text, i) => ctx.fillText(text, 72, split + 147 + names.length * 53 + i * 41))
  const bottom = ctx.canvas.height
  ctx.fillStyle = '#d8ded5'
  ctx.fillRect(72, bottom - 114, 936, 2)
  ctx.fillStyle = muted
  ctx.font = `30px ${font}`
  ctx.fillText('中奖时间', 72, bottom - 48)
  ctx.textAlign = 'right'
  ctx.fillStyle = ink
  ctx.font = `32px ${font}`
  ctx.fillText(lotteryTime(win.created_at), 1008, bottom - 48)
}

export async function createLotteryPoster(win: LotteryWin, siteName?: string, options: { logo?: string; fullEmail?: boolean } = {}): Promise<Blob> {
  const site = resolveSiteName(siteName)
  const font = getConsoleFontFamily() ?? 'sans-serif'
  const text = `${site}${win.title}${win.user_name ?? ''}${win.user_email ?? ''}${prizeNames[win.prize_key]}奖金已存入账户余额奖励待领取获奖用户累计中奖时间幸运用户次0123456789$：…`
  const [logo] = await Promise.all([getLogo(options.logo), document.fonts.load(`16px ${font}`, text).catch(() => [])])
  const canvas = document.createElement('canvas')
  canvas.width = width
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('当前浏览器无法生成海报，请换一个浏览器试试。')
  ctx.font = `43px ${font}`
  const nameLines = wrap(ctx, win.user_name || '幸运用户', 675).length
  ctx.font = `31px ${font}`
  const emailLines = wrap(ctx, win.user_email || '', 936).length
  canvas.height = 1440 + Math.max(0, nameLines - 1) * 53 + Math.max(0, emailLines - 1) * 41
  ctx.fillStyle = paper
  ctx.fillRect(0, 0, width, canvas.height)
  drawSky(ctx)
  drawPrize(ctx, win, site, logo, font)
  drawTicket(ctx, win, !!options.fullEmail, font)
  return new Promise((resolve, reject) => canvas.toBlob(
    blob => blob ? resolve(blob) : reject(new Error('海报生成未完成，请重试。')), 'image/png'
  ))
}
