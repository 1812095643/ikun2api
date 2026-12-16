import { Chart, Tooltip } from 'chart.js'
import { getConsoleFontFamily } from './consoleTypography'

const family = getConsoleFontFamily()
if (family) {
  Chart.defaults.font.family = family
  Chart.defaults.font.size = 14
  Chart.defaults.font.weight = 'normal'
  if (Tooltip.defaults) {
    Tooltip.defaults.titleFont = { weight: 'normal' }
    Tooltip.defaults.footerFont = { weight: 'normal' }
  }
}

export * from 'chart.js'
