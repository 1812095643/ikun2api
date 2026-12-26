import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { ChatError, chatCatalog, chatReceipt, sendChat, type ChatOffer, type Catalog, type ChatRequest } from '@/api/chat'
import { activate, contextFor, defaults, draftText, fork, newDraft, newId, newThread, pathTo, removeBranch, selectOffer, type ChatSettings, type Draft, type Message, type Selection } from '@/utils/chat/thread'
import { clone, useChatHistory } from './useChatHistory'
import { useChatText } from './useChatText'

export function useChat() {
  const auth = useAuthStore(), router = useRouter(), route = useRoute(), { tr } = useChatText()
  const app = useAppStore()
  const user = auth.user!, scope = `${user.id}.${user.created_at}`
  const notice = ref(''), hint = ref(''), loaded = ref(false), busy = ref(false), picker = ref(false)
  const local = useChatHistory(scope, notice)
  const { current, prefs, temporary, draft, conflict } = local
  const catalog = shallowRef<Catalog>(), selected = ref<Selection>(), settings = ref<ChatSettings>(defaults())
  const offer = computed(() => catalog.value?.offers.find(o => o.offer_id === selected.value?.id && o.pricing_version === selected.value?.version))
  const path = computed(() => current.value ? pathTo(current.value.messages,current.value.info.leaf) : [])
  const uncertain = ref('')
  const editing = ref<Message>(), retry = ref<Message>()
  const previousDraft = ref<Draft>()
  const temporaryFavorites = ref<string[]>([])
  const favorites = computed(() => temporary.value ? temporaryFavorites.value : prefs.value.favorites)
  const lifecycle = new AbortController()
  let controller: AbortController | undefined, catalogVersion = 0, disposed = false
  const initial = { model: route.query.model, group: Number(route.query.group), id: route.hash.match(/^#c\/([0-9a-f-]{36})$/)?.[1] }
  const back = window.history.state?.back as string | undefined
  const putHash = () => router.replace({ path: '/chat', hash: current.value && !temporary.value ? `#c/${current.value.info.id}` : '' })
  const token = () => auth.user?.id === user.id && auth.token && auth.token === localStorage.getItem('auth_token') ? auth.token : ''
  const empty = computed(() => loaded.value && !catalog.value?.offers.length)
  // 选择新分组、恢复历史和刷新报价都要校验档位，不能把旧分组的强度带进请求。
  function reconcileSettings(o?: ChatOffer) {
    if (!o) return
    const cfg = { ...settings.value }
    if (cfg.effort && !o.efforts?.includes(cfg.effort)) delete cfg.effort
    if (!o.sampling) {
      delete cfg.temperature
      delete cfg.top_p
    }
    const meta = o.model.metadata
    const context = meta?.context_window || meta?.catalog_context
    if (cfg.max_output && ((meta?.max_output_tokens && cfg.max_output > meta.max_output_tokens) || (context && cfg.max_output >= context))) delete cfg.max_output
    if (Object.keys(cfg).length !== Object.keys(settings.value).length) {
      settings.value = cfg
      notice.value = 'PARAMS'
    }
  }
  function restore(value?: Selection) {
    selected.value = value
    if (value && !offer.value) notice.value = 'OFFER'
    const choices = catalog.value?.offers ?? []
    if (!value && choices.length && choices.every(o => o.group.id === choices[0].group.id && o.model.name === choices[0].model.name)) {
      selected.value = selectOffer(choices.find(o => o.funding_source === 'universal_subscription') ?? choices[0])
    }
    reconcileSettings(offer.value)
  }
  function handleDisabled(error: unknown) {
    if ((error as { code?: string } | null)?.code !== 'CHAT_DISABLED') return false
    if (app.cachedPublicSettings) app.cachedPublicSettings.web_chat_enabled = false
    return true
  }
  // 旧标签页收到关闭状态后先让当前回复和草稿落盘，再退出对话。
  watch([() => app.cachedPublicSettings?.web_chat_enabled, busy, loaded], ([enabled, sending, ready]) => {
    if (enabled !== false || sending || !ready || disposed) return
    picker.value = false
    catalog.value = undefined
    void router.replace(auth.isAdmin ? '/admin/dashboard' : '/dashboard')
  })
  async function refreshCatalog() {
    const seq = ++catalogVersion
    try {
      const data = await chatCatalog(lifecycle.signal)
      if (seq !== catalogVersion || disposed) return
      catalog.value = data
      if (selected.value && !offer.value) notice.value = 'OFFER'
      else if (notice.value === 'UNAVAILABLE') notice.value = ''
      reconcileSettings(offer.value)
    } catch (error) {
      if (!disposed && seq === catalogVersion && !handleDisabled(error)) notice.value = 'UNAVAILABLE'
    }
  }
  function choose(o: ChatOffer) {
    if (busy.value) return
    notice.value = ''
    hint.value = ''
    selected.value = selectOffer(o)
    reconcileSettings(o)
    if (current.value) {
      current.value.info.selection = selected.value
      current.value.info.settings = clone(settings.value)
      void local.save()
    }
    picker.value = false
  }
  function favorite(id: string) {
    const saved = favorites.value
    const next = saved.includes(id) ? saved.filter(v => v !== id) : [id,...saved]
    if (temporary.value) temporaryFavorites.value = next
    else { prefs.value.favorites = next; local.persistPrefs() }
  }
  const canDiscard = () => !temporary.value || (!current.value && !draft.value.text && !draft.value.files.length) || confirm(tr('离开后将清除临时对话及附件，继续吗？','Leave and discard this temporary chat?'))
  function cancelEdit() {
    if (previousDraft.value) draft.value = previousDraft.value
    editing.value = undefined; previousDraft.value = undefined
  }
  async function navigate(id?: string, temp = false, hit?: string) {
    if (busy.value || !canDiscard()) return false
    if (local.memory.value && !temporary.value && (current.value || draft.value.text || draft.value.files.length) && !confirm(tr('当前对话尚未保存。离开将丢失未导出的内容，确定继续？','Unsaved chat. Leave and discard unexported content?'))) return false
    temporaryFavorites.value = temp ? [...prefs.value.favorites] : []
    cancelEdit(); notice.value = ''; hint.value = ''
    if (id) {
      if (!await local.open(id)) return false
      if (hit && current.value) activate(current.value,hit)
    } else await local.display(undefined,temp,conflict.value && !temp && !current.value)
    settings.value = clone(current.value?.info.settings ?? prefs.value.settings)
    restore(current.value?.info.selection ?? prefs.value.selected)
    await putHash()
    return true
  }
  function branch(id: string) {
    if (!current.value || busy.value) return
    cancelEdit(); activate(current.value,id)
    void local.save()
  }
  async function poll(row: Message) {
    if (!row.requestId || row.receipt?.status === 'settled' || disposed) return
    const thread = current.value
    for (const delay of [0,650,1600,3500]) {
      if (delay) await new Promise(resolve => setTimeout(resolve,delay))
      if (!thread || thread !== current.value || disposed) return
      try {
        const receipt = await chatReceipt(row.requestId,lifecycle.signal)
        if (receipt.status === 'settled' && thread === current.value) {
          row.receipt = receipt
          await local.checkpoint(thread,row)
          return
        }
      } catch (error) { if (disposed || handleDisabled(error)) return }
    }
  }
  function errorCode(e: unknown) {
    if (e instanceof ChatError) {
      if (e.status === 401) return 'AUTH'
      if (e.code === 'OFFER' || e.code === 'DUPLICATE' || e.code === 'BUSY') return e.code
      if ([402,403].includes(e.status)) return 'FUNDS'
      if (e.status === 409) return 'OFFER'
      if (e.status === 413) return 'TOO_LARGE'
      if (e.status === 429) return 'RATE'
      if (e.status === 400) return 'INPUT'
      if (e.status >= 500) return 'UNAVAILABLE'
    }
    return 'INTERRUPTED'
  }
  function stop() { controller?.abort() }
  async function send(kind: 'send'|'retry'|'continue' = 'send', target?: Message) {
    if (!loaded.value || busy.value || disposed) return
    if (conflict.value) { notice.value = 'CONFLICT'; return }
    const o = offer.value, authToken = token()
    if (!authToken) { notice.value = 'AUTH'; return }
    if (!o) { notice.value = 'CHOOSE'; picker.value = true; return }
    const old = current.value, consume = kind === 'send', input = clone(draft.value), choice = selectOffer(o)
    const prior = kind === 'retry' ? old?.messages.find(m => m.id === target?.parent) : undefined
    if (kind === 'retry' && !prior) return
    const text = kind === 'continue' ? tr('请从上次中断的位置继续，不要重复前文。','Continue where you stopped, without repeating previous text.') : draftText(input)
    const files = consume ? input.files : []
    if (!prior && !text && !files.length) return
    const thread = old ?? newThread(text || `${tr('附件','Attachment')} · ${new Date().toLocaleDateString()}`,choice,settings.value)
    const parent = editing.value?.parent ?? target?.id ?? thread.info.leaf
    // 从提问处新建分支时，该问题仍等待回答，不能拼出两条连续的用户消息。
    const previous = thread.messages.find(m => m.id === parent)
    const base = previous?.role === 'user' ? previous.parent : parent
    const question: Message = prior ?? { id:newId(), conversationId:thread.info.id, parent:base, role:'user', text, files, status:'complete', createdAt:Date.now(), selection:choice, continued:kind==='continue' }
    if (question.files.some(f => f.kind === 'image') && !o.model.metadata?.capabilities?.includes('vision')) { notice.value = 'IMAGES'; return }
    const history = pathTo(thread.messages,question.parent)
    const options = clone(settings.value)
    if ((history.length && history[history.length - 1].selection.platform !== choice.platform && (options.rounds !== 0 || kind === 'continue')) || (prior?.files.length && prior.selection.platform !== choice.platform)) {
      if (!confirm(tr('这次将向另一厂商发送选中分支的历史文本和本轮附件。确定携带历史？取消将仅发送本轮。','Share earlier text with a different provider? Cancel to send only this turn.'))) {
        if (kind === 'continue' || prior?.files.length) return
        options.rounds = 0
      }
    }
    if (kind === 'continue' && options.rounds === 0) options.rounds = 1
    let context
    try { context = contextFor(history,question,options,o,catalog.value!.max_bytes) }
    catch { notice.value = 'TOO_LARGE'; return }
    if (kind === 'continue' && !context.rounds) { notice.value = 'TOO_LARGE'; return }
    const { system: _sys, rounds: _rounds, ...generation } = options
    const request: ChatRequest = { offer_id:o.offer_id, pricing_version:o.pricing_version, funding_source:o.funding_source, options:generation, messages:context.messages, attempt_id:newId() }
    if (new Blob([JSON.stringify(request)]).size > catalog.value!.max_bytes) {notice.value='TOO_LARGE';return}
    notice.value = ''; uncertain.value = ''; busy.value = true
    hint.value = context.rounds * 2 < history.length ? tr(`本次带入最近 ${context.rounds} 轮完整问答`,`Using ${context.rounds} recent turns`) : ''
    const abort = new AbortController(); controller = abort
    // 先同步切出下一条输入，再等待本机写锁，避免用户快速输入时被延迟清空。
    const draftWrite = local.flush()
    if (consume && !temporary.value) local.holdDraft()
    if (consume) local.replaceDraft(newDraft())
    let accepted = false
    const run = async () => {
      await draftWrite
      if (disposed || abort.signal.aborted || conflict.value || !token()) return
      const info = clone(thread.info), length = thread.messages.length
      const answer: Message = { id:newId(), conversationId:info.id, role:'assistant', parent:question.id, files:[], status:'writing', text:'', createdAt:Date.now(), selection:choice }
      if (!prior) thread.messages.push(question)
      thread.messages.push(answer); thread.info.updatedAt=Date.now(); thread.info.selection=choice; thread.info.settings=clone(settings.value)
      activate(thread,answer.id); current.value=thread
      const row = current.value.messages[current.value.messages.length-1]
      let firstSave = Promise.resolve()
      let buffer = '', thought = '', frame = 0, savedAt = Date.now()
      let thinkingStart: number | undefined
      function finishThinking() {
        if (thinkingStart == null) return
        row.thinkingMs = (row.thinkingMs ?? 0) + Math.round(performance.now() - thinkingStart)
        thinkingStart = undefined
      }
      function draw() {
        frame=0
        if (thought) { row.thinking = (row.thinking ?? '') + thought; thought = '' }
        if (buffer) { row.text += buffer; buffer = '' }
        if (!disposed && Date.now()-savedAt>=500) {savedAt=Date.now();void local.checkpoint(thread,row)}
      }
      try {
        const limited = await sendChat(request,authToken,abort.signal,(id) => {
          accepted = true
          if (disposed) return
          row.requestId=id
          if (consume && editing.value) {
            if (draft.value.text || draft.value.files.length || draft.value.quote) {
              const previous = previousDraft.value
              if (previous) draft.value = { text:[previous.text,draft.value.text].filter(Boolean).join('\n'), quote:draft.value.quote || previous.quote, files:[...previous.files,...draft.value.files] }
              previousDraft.value = undefined
            }
            cancelEdit()
          }
          void putHash()
          if (!temporary.value) {
            prefs.value.selected=choice; prefs.value.recent=[choice.id,...prefs.value.recent.filter(v=>v!==choice.id)].slice(0,8)
            local.persistPrefs()
            firstSave = local.save().then(() => local.accepted(!old,consume))
          }
        }, text => {
          finishThinking()
          buffer += text
          if (!frame) frame = requestAnimationFrame(draw)
        }, text => {
          thinkingStart ??= performance.now()
          thought += text
          if (!frame) frame = requestAnimationFrame(draw)
        })
        row.status=limited?'length':'complete'
      } catch (e) {
        if (disposed) return
        if (!accepted) {
          thread.info=info;thread.messages.splice(length);current.value=old
        }
        row.status='interrupted'
        if (!abort.signal.aborted && !handleDisabled(e)) {
          notice.value=errorCode(e)
          if (e instanceof ChatError && e.requestId && (e.status >= 500 || e.code === 'DUPLICATE')) {
            uncertain.value = e.requestId
            notice.value = 'INTERRUPTED'
          }
          if (notice.value==='OFFER' || notice.value==='FUNDS') await refreshCatalog()
        }
      } finally {
        if (frame) cancelAnimationFrame(frame)
        if (accepted && !disposed) {
          finishThinking()
          draw()
          if (!row.text.trim() && row.status !== 'length') row.status='interrupted'
          await firstSave
          await local.save()
          void poll(row)
        }
      }
    }
    try {
      if ('locks' in navigator && !temporary.value) await navigator.locks.request(`ikun.chat.${scope}.${thread.info.id}`,{ifAvailable:true},async lock => {
        if (!lock) { notice.value='BUSY';return }
        await local.pendingWrites()
        if (old && local.db.value && !local.memory.value && (await local.db.value.get('conversations',old.info.id))?.revision!==old.info.revision) {conflict.value=true;notice.value='CONFLICT';return}
        await run()
      })
      else await run()
    } catch (error) { local.problem(error) }
    finally {
      if (!accepted && consume && !disposed) {
        local.resumeDraft()
        draft.value={text:[input.text,draft.value.text].filter(Boolean).join('\n'),quote:input.quote || draft.value.quote,files:[...input.files,...draft.value.files]}
      }
      busy.value=false;controller=undefined
    }
  }
  async function action(type:string,m:Message) {
    if (!current.value || busy.value) return
    if (type==='receipt') {void poll(m);return}
    if (type==='quote') {draft.value.quote=window.getSelection()?.toString().trim() || m.text;return}
    if (type==='edit') {
      if (!editing.value) previousDraft.value=clone(draft.value)
      editing.value=m;draft.value={text:m.text,files:clone(m.files),quote:''};return
    }
    cancelEdit()
    if (type==='retry' || type==='continue') await send(type,m)
    if (type==='model') {retry.value=m;picker.value=true}
    if (type==='fork' && (!temporary.value || canDiscard())) {
      const row=fork(current.value,m.id)
      await local.display(row,temporary.value);await local.save();await putHash()
      if (m.role==='user') {
        editing.value=current.value!.messages[current.value!.messages.length-1]
        draft.value={text:m.text,files:clone(m.files),quote:''}
      }
    }
    if (type==='remove' && confirm(tr('删除这一版及其全部后续消息？','Delete this version and its replies?'))) {
      removeBranch(current.value,m);await local.save()
    }
  }
  async function chooseAndRetry(o: ChatOffer) {
    if (busy.value || disposed) return
    const target = retry.value
    choose(o)
    retry.value = undefined
    if (target) await send('retry',target)
  }
  function applySettings(value:ChatSettings) {
    settings.value=clone(value)
    if (temporary.value) return
    if (current.value) {current.value.info.settings=clone(value);void local.save()}
    else {prefs.value.settings=clone(value);local.persistPrefs()}
  }
  function returnToConsole() {
    if (back && /^\/(?!\/|chat|login|register|home)/.test(back)) router.back()
    else void router.push('/dashboard')
  }
  function beforeExit(e: BeforeUnloadEvent) {
    void local.flush()
    if (busy.value || (temporary.value || local.memory.value) && (current.value || draft.value.text || draft.value.files.length)) {e.preventDefault();e.returnValue=''}
  }
  function handleStorage(event: StorageEvent) {
    if (event.key === 'auth_user' || event.key === 'auth_token' || event.key === null) {
      try { if (JSON.parse(localStorage.getItem('auth_user') ?? 'null')?.id === user.id && localStorage.getItem('auth_token')) return } catch { /* 登录信息被清空 */ }
      stop();local.dispose();window.location.reload()
    }
  }
  onMounted(async () => {
    window.addEventListener('beforeunload',beforeExit);window.addEventListener('storage',handleStorage)
    try {
      const me=await auth.refreshUser()
      if (me.id!==user.id || disposed || me.created_at!==user.created_at) { if(!disposed) window.location.reload();return }
      await Promise.all([local.init(),refreshCatalog()])
      if (disposed || app.cachedPublicSettings?.web_chat_enabled === false) return
      if (initial.id) await local.open(initial.id)
      settings.value=clone(current.value?.info.settings ?? prefs.value.settings)
      if (!current.value && (initial.model || initial.group)) {
        const found=catalog.value?.offers.find(o=>o.model.name===initial.model && o.group.id===initial.group)
        if (found) choose(found)
        else notice.value='OFFER'
      } else restore(current.value?.info.selection ?? prefs.value.selected)
      await putHash()
      for (const row of path.value.slice(-4)) if (row.requestId && !row.receipt) void poll(row)
    } catch {notice.value='AUTH'}
    finally {loaded.value=true}
  })
  watch(() => auth.isAuthenticated,ok=>{if(!ok){stop();local.dispose()}},{flush:'sync'})
  onBeforeRouteLeave(() => {
    if (busy.value && !confirm(tr('停止生成并离开？已产生的用量仍会计费。','Stop and leave? Usage may still be billed.'))) return false
    if (!canDiscard()) return false
    stop();return true
  })
  onBeforeUnmount(()=>{disposed=true;stop();lifecycle.abort();window.removeEventListener('beforeunload',beforeExit);window.removeEventListener('storage',handleStorage)})
  return { local, favorites, busy, uncertain, loaded, catalog, empty, picker, retry, editing, settings, offer, selected, path, notice, hint, chooseAndRetry, navigate, branch, send, stop, action, cancelEdit, applySettings, returnToConsole, refreshCatalog, favorite, putHash }
}
