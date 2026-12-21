import { onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { isAuthenticated } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { existingImage, hasSetup, prepare, type Ready } from './access'
import { imagePrompt, importLink } from './delivery'
import { downloadPackage, identity, loadProfile, SetupError, verify, type Client, type Session } from './profile'

type Stage = 'start' | 'resume' | 'confirm' | 'connect' | 'image'

export function useAssistant(initial?: Client) {
  const auth = useAuthStore()
  const { copyToClipboard } = useClipboard()
  const stage = ref<Stage>(initial ? 'confirm' : 'start')
  const client = ref<Client>(initial || 'ccswitch')
  const session = shallowRef<Session>()
  const ready = shallowRef<Ready>()
  const model = ref('')
  const launched = ref(false)
  const busy = ref(false)
  const error = ref('')
  const returning = ref(false)
  const checkedModel = ref('')
  const plaintext = ref('')
  const copied = ref(false)
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function hide() {
    clearTimeout(timer)
    plaintext.value = ''
  }

  function go(next: Stage) {
    hide()
    copied.value = false
    error.value = ''
    launched.value = false
    checkedModel.value = ''
    if (next !== 'connect') ready.value = undefined
    stage.value = next
  }

  function reset() {
    generation++
    session.value = undefined
    busy.value = returning.value = false
    model.value = ''
    go(initial ? 'confirm' : 'start')
  }

  function fail(cause: unknown) {
    const status = (cause as {status?: number})?.status
    const code = cause instanceof SetupError ? cause.message
      : status === 409 ? 'changed' : status === 403 ? 'permission' : status === 429 ? 'limit' : 'failed'
    if (['account', 'changed', 'site'].includes(code)) reset()
    error.value = code
  }

  async function init() {
    reset()
    const id = generation
    busy.value = true
    try {
      const [profile, user] = await Promise.all([loadProfile(), identity()])
      if (id !== generation) return
      if (!profile) throw new SetupError('site')
      const current = () => id === generation && isAuthenticated() && auth.user?.id === user.id
      if (!current()) throw new SetupError('account')
      const pending = { profile, user, current }
      session.value = pending
      if (!initial) {
        // Discovery never creates, imports or tests a key. Explicit actions report errors.
        const found = await hasSetup(pending).catch(() => false)
        if (found && current() && stage.value === 'start') {
          returning.value = true
          go('resume')
        }
      }
    } catch (cause) {
      if (id === generation) fail(cause)
    } finally {
      if (id === generation) busy.value = false
    }
  }

  async function run(fn: (context: Session) => Promise<void>) {
    if (busy.value) return
    const context = session.value
    if (!context?.current()) return fail(new SetupError('account'))
    error.value = ''
    busy.value = true
    try {
      await fn(context)
    } catch (cause) {
      if (context === session.value) fail(cause)
    } finally {
      if (context === session.value) busy.value = false
    }
  }

  function connect(checkOnly = false) {
    return run(async context => {
      const result = await prepare(context, client.value, checkOnly)
      if (!context.current()) return
      if (checkOnly) {
        checkedModel.value = result.model
        return
      }
      ready.value = result
      model.value = result.model
      returning.value = true
      go('connect')
    })
  }

  function launch() {
    return run(async context => {
      await verify(context)
      if (!ready.value || !context.current()) return
      const url = importLink(client.value, ready.value, model.value)
      try {
        window.open(url, '_self')
        launched.value = true
      } catch {
        throw new SetupError('open')
      }
    })
  }

  function deliver(show: boolean) {
    return run(async context => {
      hide()
      const text = existingImage(context).then(art => {
        if (!context.current() || stage.value !== 'image') throw new SetupError('account')
        return imagePrompt(context.profile, art)
      })
      if (show) {
        const message = await text
        if (context.current()) {
          plaintext.value = message
          timer = setTimeout(hide, 120000)
        }
      } else {
        // Pass a promise now to preserve the Safari click gesture during verification.
        const ok = await copyToClipboard(text)
        if (context.current()) copied.value = ok
        if (!ok) throw new SetupError('copy')
      }
    })
  }

  function storage(event: StorageEvent) {
    if (event.key === 'auth_user' && event.newValue) {
      try {
        if (JSON.parse(event.newValue).id === session.value?.user.id && isAuthenticated()) return
      } catch { /* Malformed identity data invalidates the current flow. */ }
    } else if (event.key !== null && event.key !== 'auth_user' && isAuthenticated()) return
    fail(new SetupError('account'))
  }
  function restore(event: PageTransitionEvent) {
    if (event.persisted) void init()
  }
  watch(model, () => { launched.value = false })
  onMounted(() => {
    window.addEventListener('storage', storage)
    window.addEventListener('pagehide', reset)
    window.addEventListener('pageshow', restore)
    void init()
  })
  onUnmounted(() => {
    reset()
    window.removeEventListener('storage', storage)
    window.removeEventListener('pagehide', reset)
    window.removeEventListener('pageshow', restore)
  })
  return { stage, client, session, ready, model, launched, busy, error, returning, checkedModel,
    plaintext, copied, hide, init, go, connect, launch, deliver, download: () => run(downloadPackage) }
}
