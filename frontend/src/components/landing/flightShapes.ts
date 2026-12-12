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

export function drawFlight(ctx: CanvasRenderingContext2D, progress: number) {
  const index = progress < 1 ? 0 : 1
  const shapes = [plane, book, boat]
  const t = progress - index
  const fold = Math.sin(t * Math.PI)
  ctx.setTransform(ctx.canvas.width / 1224, 0, 0, ctx.canvas.height / 355, 0, 0)
  ctx.clearRect(0,0,1224,355)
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
  trail(.65 * Math.max(0,1-progress), () => {
    ctx.setLineDash([8,11])
    ctx.moveTo(-5,267)
    ctx.bezierCurveTo(177,103,299,339,370,204)
    ctx.bezierCurveTo(409,127,290,129,320,222)
    ctx.bezierCurveTo(366,349,469,214,562,184)
  })
  trail(.68 * Math.max(0,progress-1), () => {
    for (let j=0; j<3; j++) {
      const x = 270 + 64*j, y = 277 + j*18
      ctx.moveTo(x,y)
      for (let k=0; k<10-2*j; k++) ctx.quadraticCurveTo(x+34+k*68,y+(k%2 ? -12 : 12),x+68+k*68,y)
    }
  })
  ctx.save()
  ctx.translate(612 + (index ? -64 : 64)*fold, 178 - fold*28)
  ctx.rotate((index ? -.14 : .14)*fold)
  ctx.scale(1 - .18*fold, 1 - .38*fold)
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
  for (const side of [-1,1]) {
    ctx.save()
    ctx.translate(612+side*(313+fold*50),122+side*9+Math.sin(progress*Math.PI/2)*61)
    ctx.rotate(progress*side*.55)
    ctx.scale(.2,.2)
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
}
