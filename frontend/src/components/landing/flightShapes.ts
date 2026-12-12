// 以原插画的 1224 × 355 画幅为基准，同一张纸的折面按序对应，倒滚时不需要反播动画。
type Point = [number, number]
type Facet = [Point, Point, Point]
const plane: Facet[] = [
  [[485,167],[753,33],[546,188]], [[546,188],[753,33],[570,260]],
  [[570,260],[753,33],[575,201]], [[575,201],[753,33],[683,265]],
  [[575,201],[753,33],[586,201]], [[485,167],[753,33],[498,168]],
  [[753,33],[683,265],[678,256]], [[570,260],[575,201],[594,218]],
]
const book: Facet[] = [
  [[432,91],[612,120],[432,246]], [[432,246],[612,120],[612,279]],
  [[612,279],[612,120],[619,274]], [[612,120],[792,91],[612,279]],
  [[612,279],[792,91],[792,246]], [[432,91],[612,120],[503,74]],
  [[612,120],[792,91],[722,74]], [[678,208],[703,204],[699,279]],
]
const boat: Facet[] = [
  [[615,40],[736,213],[615,193]], [[614,40],[614,213],[480,213]],
  [[480,213],[614,40],[547,192]], [[457,219],[772,219],[535,282]],
  [[535,282],[772,219],[699,282]], [[615,36],[692,55],[615,69]],
  [[615,193],[736,213],[615,213]], [[604,57],[614,40],[614,212]],
]
const colors = [
  ['#ffffff','#86aeff','#5283de','#5189ee','#ffffff','#c9dcff','#355aab','#355aab'],
  ['#ffffff','#edf5ff','#4e78c0','#f7fbff','#dbeaff','#ffffff','#f7fbff','#ff935c'],
  ['#ffffff','#5abfb2','#228e89','#5288ee','#355aab','#ff9258','#b8d8ee','#305c9a'],
]
const blend = (a: number, b: number, t: number) => a + (b - a) * t

// 进弯和出弯的控制点沿同一切线放置，机身与尾迹共用这条航线。
const route: Point[] = [
  [-5, 267], [151, 146], [335, 346], [404, 174],
  [432, 104], [397, 62], [340, 64],
  [283, 66], [244, 111], [270, 179],
  [326, 325], [466, 255], [562, 184],
]
const samples = 64
const smallPlaneScale = 0.2
const track = Array.from({ length: samples * 4 + 1 }, (_, i): Point => {
  const segment = Math.min(3, Math.floor(i / samples))
  const t = i / samples - segment
  const u = 1 - t
  const p = segment * 3
  const axis = (k: 0 | 1) => u ** 3 * route[p][k] + 3 * u * u * t * route[p + 1][k]
    + 3 * u * t * t * route[p + 2][k] + t ** 3 * route[p + 3][k]
  return [axis(0), axis(1)]
})

function ease(from: number, to: number, value: number) {
  const t = Math.max(0, Math.min(1, (value - from) / (to - from)))
  return t * t * (3 - 2 * t)
}

// 每段三次曲线的时间与控制点间距匹配，回环处比直飞更慢。
function flightPose(arrival: number, viewport: number) {
  const entry = 0.11
  const turnStart = 0.33
  const lastCurve = 0.61
  const approach = Math.max(0, 1 - arrival / entry)
  // 飞过回环交点后才拉近，入场和绕圈时与两侧小飞机保持相同比例。
  const settle = ease(0.68, 1, arrival)
  const index = samples * (arrival < turnStart ? Math.max(0, (arrival - entry) / (turnStart - entry))
    : arrival < lastCurve ? 1 + 2 * (arrival - turnStart) / (lastCurve - turnStart)
      : 4 - ((1 - arrival) / (1 - lastCurve)) ** 1.45)
  const i = Math.min(track.length - 2, Math.floor(index))
  const fraction = index - i
  const point = (offset: number, axis: 0 | 1) => {
    const j = Math.max(0, Math.min(track.length - 2, i + offset))
    return blend(track[j][axis], track[j + 1][axis], fraction)
  }
  const heading = Math.atan2(point(5, 1) - point(-5, 1), point(5, 0) - point(-5, 0))
  const leadIn = Math.max(0, viewport / 2 - 612 + 42) * approach
  return {
    index,
    x: point(0, 0) - leadIn + 50 * settle,
    y: point(0, 1) + Math.min(100, leadIn * 0.75) - 6 * settle,
    heading: blend(heading, -noseAngle, settle),
    size: blend(smallPlaneScale, 1, settle),
  }
}

const noseAngle = Math.atan2(145, 141)

export function drawFlight(ctx: CanvasRenderingContext2D, progress: number, arrival: number, viewport: number) {
  const pose = arrival < 1 ? flightPose(arrival, viewport) : null
  const index = progress < 1 ? 0 : 1
  const shapes = [plane, book, boat]
  const t = progress - index
  const fold = Math.sin(t * Math.PI)
  ctx.lineJoin = 'round'
  ctx.lineCap = 'round'
  const triangle = (points: Facet, color: string) => {
    ctx.beginPath()
    points.forEach(([x,y], i) => i ? ctx.lineTo(x,y) : ctx.moveTo(x,y))
    ctx.closePath()
    ctx.fillStyle = color
    ctx.fill()
  }
  const trail = (opacity: number, draw: () => void) => {
    if (opacity <= 0) return
    ctx.save()
    ctx.globalAlpha = opacity
    ctx.lineWidth = 2.5
    ctx.strokeStyle = '#699adb'
    ctx.beginPath()
    draw()
    ctx.stroke()
    ctx.restore()
  }
  const reading = 1 - Math.abs(progress - 1)
  trail(.65 * Math.max(0, 1 - progress), () => {
    ctx.setLineDash([8, 11])
    ctx.moveTo(...track[0])
    const end = pose ? Math.floor(pose.index) : track.length - 1
    for (let i = 1; i <= end; i++) ctx.lineTo(...track[i])
  })
  trail(.68 * Math.max(0,progress-1), () => {
    for (let j=0; j<3; j++) {
      const x = 270 + 64*j, y = 277 + j*18
      ctx.moveTo(x,y)
      for (let k=0; k<10-2*j; k++) ctx.quadraticCurveTo(x+34+k*68,y+(k%2 ? -12 : 12),x+68+k*68,y)
    }
  })
  ctx.save()
  if (pose) {
    ctx.translate(pose.x, pose.y)
    ctx.rotate(pose.heading + noseAngle)
    ctx.scale(pose.size, pose.size)
  } else {
    ctx.translate(612 + (index ? -64 : 64) * fold, 178 - fold * 28)
    ctx.rotate((index ? -.14 : .14) * fold)
    ctx.scale(1 - .18 * fold, 1 - .38 * fold)
  }
  ctx.translate(-612,-178)
  trail(reading * .92, () => {
    ctx.lineWidth = 10
    ctx.strokeStyle = '#4e79c7'
    ctx.moveTo(424,102); ctx.lineTo(424,255); ctx.lineTo(612,288); ctx.lineTo(800,255); ctx.lineTo(800,102)
  })
  shapes[index].forEach((facet, i) => {
    const next = shapes[index+1][i]
    const points = facet.map(([x,y], j) => [blend(x,next[j][0],t), blend(y,next[j][1],t)]) as Facet
    triangle(points, colors[index][i])
    if (t > 0) {
      ctx.globalAlpha = t
      triangle(points, colors[index+1][i])
      ctx.globalAlpha = 1
    }
  })
  trail(Math.max(0,reading*5-4)*.75, () => {
    ctx.strokeStyle = '#80a6dc'
    ctx.lineWidth = 5
    for (const side of [-1,1]) for (let n=0; n<4; n++) {
      const y = 156 + 22*n
      ctx.moveTo(612+side*29,y)
      ctx.lineTo(612+side*(n===3 ? 66 : 141),y-(n===3 ? 7 : 19))
    }
  })
  ctx.restore()
  ctx.save()
  ctx.globalAlpha = ease(0.82, 1, arrival)
  for (const side of [-1,1]) {
    ctx.save()
    ctx.translate(612+side*(313+fold*50),122+side*9+Math.sin(progress*Math.PI/2)*61)
    ctx.rotate(progress*side*.55)
    ctx.scale(smallPlaneScale, smallPlaneScale)
    ctx.translate(-612,-178)
    triangle(plane[0],side===1?'#ffdeba':'#a5f0de')
    triangle(plane[3],side===1?'#ff925a':'#35b6ac')
    triangle(plane[1],side===1?'#d16a42':'#267785')
    ctx.restore()
  }
  for (const [x,y,r] of [[438,68,9],[814,200,11],[855,91,5],[977,162,6],[200,200,5],[405,273,4]]) {
    ctx.fillStyle = 'rgba(86,136,220,.66)'
    ctx.beginPath(); ctx.moveTo(x,y-r); ctx.quadraticCurveTo(x,y,x+r,y); ctx.quadraticCurveTo(x,y,x,y+r)
    ctx.quadraticCurveTo(x,y,x-r,y); ctx.quadraticCurveTo(x,y,x,y-r); ctx.fill()
  }
  ctx.restore()
}
