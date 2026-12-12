import { onScopeDispose, ref } from 'vue'

export function useResendCountdown() {
  const countdown = ref(0)
  let timer: ReturnType<typeof setInterval> | undefined
  let disposed = false
  function startCountdown(seconds: number) {
    if (disposed) return
    clearInterval(timer)
    const end = Date.now() + seconds * 1000
    countdown.value = seconds
    timer = setInterval(() => {
      countdown.value = Math.max(0, Math.ceil((end - Date.now()) / 1000))
      if (!countdown.value) clearInterval(timer)
    }, 1000)
  }
  onScopeDispose(() => {
    disposed = true
    clearInterval(timer)
  })
  return { countdown, startCountdown }
}
