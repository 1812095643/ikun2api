import { onScopeDispose, ref } from 'vue'

export function useErrorCodeConfirmation() {
  const pendingErrorCode = ref<number | null>(null)
  let finish: ((accepted: boolean) => void) | undefined

  function resolveErrorCode(accepted: boolean) {
    pendingErrorCode.value = null
    finish?.(accepted)
    finish = undefined
  }

  function confirmErrorCode(code: number) {
    if (finish) return Promise.resolve(false)
    pendingErrorCode.value = code
    return new Promise<boolean>(resolve => { finish = resolve })
  }

  onScopeDispose(() => resolveErrorCode(false))
  return { confirmErrorCode, pendingErrorCode, resolveErrorCode }
}
