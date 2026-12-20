import { computed, shallowRef } from 'vue'
import { useMutationObserver } from '@vueuse/core'

export function usePaymentChartTheme() {
  const dark = shallowRef(document.documentElement.classList.contains('dark'))
  useMutationObserver(document.documentElement, () => { dark.value = document.documentElement.classList.contains('dark') }, { attributes: true, attributeFilter: ['class'] })
  return computed(() => ({
    text: dark.value ? '#cbd5e1' : '#586475',
    grid: dark.value ? 'rgba(148,163,184,0.16)' : 'rgba(148,163,184,0.22)',
    line: dark.value ? '#72cfc1' : '#137f72',
    fill: dark.value ? 'rgba(114,207,193,0.12)' : 'rgba(19,127,114,0.10)',
    labelFont: { size: 12 },
  }))
}
