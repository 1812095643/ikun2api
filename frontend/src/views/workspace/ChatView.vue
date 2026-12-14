<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import AntDropdown from 'ant-design-vue/es/dropdown'
import AntMenu from 'ant-design-vue/es/menu'
import AntModal from 'ant-design-vue/es/modal'
import AntDrawer from 'ant-design-vue/es/drawer'
import AntAvatar from 'ant-design-vue/es/avatar'
import ChatIcon from '@/components/workspace/chat/ChatIcon.vue'
import ChatModelDialog from '@/components/workspace/chat/ChatModelDialog.vue'
import { useMenuLabels } from '@/composables/useMenuLabels'
import { useMenuVisibility } from '@/composables/useMenuVisibility'
import { useAuthStore } from '@/stores/auth'
import { imageStudioUrl } from '@/router/workspace'
import { useAppStore } from '@/stores/app'
import { setLocale } from '@/i18n'
import { useLandingTheme } from '@/composables/useLandingTheme'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'
import { useChat } from '@/composables/workspace/chat/useChat'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import { clone } from '@/composables/workspace/chat/useChatHistory'
import { saveThreads } from '@/utils/chat/database'
import { defaults, type Attachment, type Message, type Conversation } from '@/utils/chat/thread'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import ChatComposer from '@/components/workspace/chat/ChatComposer.vue'
import ChatAnswer from '@/components/workspace/chat/ChatAnswer.vue'
import ChatMessageActions from '@/components/workspace/chat/ChatMessageActions.vue'
import ChatThinking from '@/components/workspace/chat/ChatThinking.vue'
import ChatPending from '@/components/workspace/chat/ChatPending.vue'
import { modelOfferSummary } from '@/components/workspace/models/modelOfferPricing'
import ModelOfferPricing from '@/components/workspace/models/ModelOfferPricing.vue'
import '@/styles/chat.css'

const app = useAppStore(), { tr, notices, zh, rateLabel } = useChatText(), { isDark, toggleTheme } = useLandingTheme(), { copyToClipboard } = useClipboard()
const { local, favorites, busy, uncertain, loaded, catalog, empty, picker, retry, editing, settings, offer, path, notice, hint, chooseAndRetry, navigate, branch, send, stop, action, cancelEdit, applySettings, returnToConsole, refreshCatalog, favorite, putHash } = useChat()
const { db, current, prefs, temporary, draft, list, limit, search, conflict, memory } = local
const auth = useAuthStore()
const { menuVisible } = useMenuVisibility()
const { menuLabel } = useMenuLabels()
const canvasLabel = computed(() => menuLabel(imageStudioUrl, tr('无限画布','Infinite Canvas')))
const displayName = computed(() => auth.user?.username || auth.user?.email?.split('@')[0] || tr('我的账户', 'My account'))
const logo = computed(() => sanitizeUrl(app.siteLogo || '', { allowRelative:true, allowDataUrl:true }))
const composer = ref<InstanceType<typeof ChatComposer>>(), scroller = ref<HTMLElement>(), searchBox = ref<HTMLInputElement>(), fileInput = ref<HTMLInputElement>()
const phone = useMediaQuery('(max-width: 760px)'), mobileOpen = ref(false), follow = ref(true), searching = ref(false)
const params = ref(false), form = ref(defaults()), storage = ref(false), used = ref(''), preview = ref<Attachment>()
const answers = new Map<string, InstanceType<typeof ChatAnswer>>()
const sidebar = computed(() => phone.value ? mobileOpen.value : !prefs.value.collapsed)
const refreshing = ref(false)
const pricing = ref(false)
const sidebarToggle = ref<HTMLButtonElement>()
const effort = computed(() => {
  if (!offer.value?.efforts?.length) return ''
  const levels: Record<string, string> = { low: tr('低','Low'), medium: tr('中','Medium'), high: tr('高','High') }
  return levels[settings.value.effort ?? ''] ?? tr('默认','Default')
})
async function refreshModels() {
  if (refreshing.value) return
  refreshing.value = true
  try { await refreshCatalog() } finally { refreshing.value = false }
}
function closePicker() {
  picker.value = false
  retry.value = undefined
  void nextTick(() => composer.value?.modelButton?.focus({ preventScroll: true }))
}
function closeSearch() {
  searching.value = false
  search.value = ''
}
// 目录为空时工具条已说明原因，避免再次提示用户选择一个不存在的方案。
const showNotice = computed(() => memory.value || conflict.value || (notice.value && !(empty.value && ['OFFER','CHOOSE'].includes(notice.value))))
const first = computed(() => !path.value.length)
const seen = computed(() => {
  const result = new Map<string, Message[]>()
  for (const row of current.value?.messages || []) {
    if (!result.has(row.parent)) result.set(row.parent,[])
    result.get(row.parent)!.push(row)
  }
  return result
})
const sections = computed(() => {
  const day = new Date(); day.setHours(0,0,0,0)
  const today = day.getTime(); day.setDate(day.getDate()-1)
  const labels = [tr('置顶','Pinned'),tr('今天','Today'),tr('昨天','Yesterday'),tr('更早','Earlier')]
  return labels.map((label,index) => ({ label, items:list.value.filter(({info:c}) => (c.pinned ? 0 : c.updatedAt>=today ? 1 : c.updatedAt>=day.getTime() ? 2 : 3)===index) })).filter(s=>s.items.length)
})
const examples = computed(() => [
  ['SquareCode',tr('帮我读懂一段代码','Walk me through some code'),tr('请解释下面这段代码，并指出值得注意的地方。\n\n','Explain this code and highlight anything worth noting.\n\n')],
  ['Mail',tr('帮我润色一封邮件','Polish an email draft'),tr('请帮我把这封邮件写得更清晰自然。\n\n','Please make this email clear and natural.\n\n')],
  ['NotebookCheck',tr('整理会议纪要和待办事项','Summarize meeting notes and action items'),tr('请将以下内容整理成会议纪要，列出决定和待办事项。\n\n','Summarize the following meeting, highlighting decisions and next steps.\n\n')]
] as const)
const funding = computed(() => !offer.value ? tr('计费方式','Billing') : offer.value.funding_source==='balance' ? tr('余额','Balance') : tr('通用订阅','Subscription'))
const price = computed(() => {
  const o=offer.value
  if (!o) return ''
  const s=modelOfferSummary({...o.group,user_rate_multiplier:o.rate},o.model)
  return ('unit' in s ? `${s.unit}${tr(' / 次',' / call')}` : `${tr('输入','In')} ${s.input} · ${tr('输出','Out')} ${s.output} / 1M`) + (s.hasLevels ? tr(' 起',' +') : '')
})
function focus() { if (!phone.value) void nextTick(()=>composer.value?.focus()) }
function latest() {
  follow.value=true
  if (scroller.value) scroller.value.scrollTop=scroller.value.scrollHeight
}
function scroll() {
  const el=scroller.value
  if (el) follow.value=el.scrollHeight-el.scrollTop-el.clientHeight<64
}
watch([() => path.value.at(-1)?.text, () => path.value.at(-1)?.thinking, () => path.value.at(-1)?.status], () => { if (follow.value) latest() },{flush:'post'})
watch(busy, value=>{if (value) { follow.value=true;focus() }})
watch(loaded,()=>{focus();void nextTick(latest)})
function toggleSidebar() {
  if (phone.value) mobileOpen.value=!mobileOpen.value
  else {prefs.value.collapsed=!prefs.value.collapsed;local.persistPrefs()}
}
async function go(id?:string,temp=false,hit?:string) {
  try {
    if (!await navigate(id,temp,hit)) return
    mobileOpen.value=false; searching.value=false; follow.value=!hit
    await nextTick()
    if (hit) document.getElementById('m-'+hit)?.scrollIntoView({block:'center'})
    else latest()
    focus()
  } catch(e){local.problem(e)}
}
async function historyAction(c:Conversation, key:string) {
  if (busy.value || temporary.value) return
  let name=''
  if (key==='remove' && !confirm(tr('删除这段对话、全部版本和附件？使用记录将保留。','Delete the chat, all versions and files? Usage records are kept.'))) return
  if (key==='rename') {name=prompt(tr('对话名称','Chat title'),c.title)?.trim().slice(0,100) || '';if(!name)return}
  try { await local.action(c,key as Parameters<typeof local.action>[1],name);await putHash() } catch(e){local.problem(e)}
}
function handleAction(type:string,row:Message) {
  if (type==='copy-plain') {void copyToClipboard(answers.get(row.id)?.plain() || row.text);return}
  void action(type,row).then(()=>{if(type==='edit' || type==='quote') composer.value?.focus()})
}
function openSettings() {
  if (busy.value || !loaded.value) return
  form.value = clone(settings.value)
  params.value = true
}
function updateSettings(){
  const numeric = (n: unknown) => typeof n==='number' && Number.isFinite(n) ? n : undefined
  const cfg = form.value
  applySettings({system:cfg.system,rounds:cfg.rounds,effort:cfg.effort||undefined,max_output:numeric(cfg.max_output),temperature:numeric(cfg.temperature),top_p:numeric(cfg.top_p)})
  params.value=false
}
async function showStorage() {
  storage.value=true
  try {const size=await navigator.storage.estimate();used.value=((size.usage??0)/1024/1024).toFixed(1)+' MB'}catch {used.value=''}
}
async function download(all=false) {
  try {
    const backup=await import('@/utils/chat/backup')
    if (!all && current.value) backup.exportBranch(current.value)
    else if (db.value) await backup.exportAll(db.value,memory.value?current.value:undefined)
    else if (current.value) backup.saveBackup([current.value])
  }catch{notice.value='FILE_SIZE';storage.value=false}
}
async function restoreFile(event:Event) {
  const el=event.target as HTMLInputElement, file=el.files?.[0];el.value=''
  if(!file || !db.value)return
  try {
    const rows=await (await import('@/utils/chat/backup')).importBackup(file)
    if (!confirm(tr(`导入 ${rows.length} 段对话？将保留已有记录。`,`Import ${rows.length} chats alongside your current history?`))) return
    await saveThreads(db.value,rows);await local.refresh();storage.value=false
  }catch{notice.value='IMPORT';storage.value=false}
}
async function clearAll(){
  if (!confirm(tr('仅清空当前账号在此浏览器中的对话、偏好与附件？此操作无法撤销。','Clear all local chats, settings and files for this account? This cannot be undone.')))return
  try {await local.reset();await go();storage.value=false}catch(e){local.problem(e)}
}
function keydown(e: KeyboardEvent) {
  if (e.defaultPrevented || e.isComposing || picker.value || pricing.value || params.value || preview.value || storage.value) return
  if (e.key === 'Escape') {
    if (searching.value) closeSearch()
    else if (mobileOpen.value) mobileOpen.value = false
    else cancelEdit()
  }
  if (e.key.toLowerCase() === 'k' && (e.metaKey || e.ctrlKey)) {
    e.preventDefault()
    openSearch()
  }
}
function openSearch() {
  if (!sidebar.value) toggleSidebar()
  searching.value = true
  void nextTick(() => searchBox.value?.focus())
}
watch(mobileOpen, open => {
  void nextTick(() => {
    if (open && !searching.value) sidebarToggle.value?.focus()
    if (!open && !picker.value) document.querySelector<HTMLButtonElement>('.chat-header .mobile-toggle')?.focus()
  })
})
watch(phone, () => { mobileOpen.value = false })
const height=ref('100dvh')
function viewport(){height.value=`${window.visualViewport?.height ?? window.innerHeight}px`}
onMounted(()=>{viewport();window.visualViewport?.addEventListener('resize',viewport);window.addEventListener('keydown',keydown)})
onBeforeUnmount(()=>{window.visualViewport?.removeEventListener('resize',viewport);window.removeEventListener('keydown',keydown)})
</script>

<template>
  <main class="chat-shell" :style="{ height }" :class="{ 'rail-compact': !phone && !sidebar }">
    <button v-if="phone && mobileOpen" class="chat-shade" tabindex="-1" :aria-label="tr('收起侧栏','Close sidebar')" @click="mobileOpen=false" />
    <aside v-show="!phone || sidebar" class="chat-sidebar" :aria-label="tr('对话历史','Chat history')">
      <div class="chat-brand">
        <img v-if="sidebar" :src="logo || '/logo.svg'" alt="">
        <strong v-if="sidebar" :title="app.siteName">{{ app.siteName }}</strong>
        <button ref="sidebarToggle" class="chat-icon" :aria-expanded="sidebar" :title="sidebar ? tr('收起侧栏','Close sidebar') : tr('展开侧栏','Show sidebar')" @click="toggleSidebar">
          <ChatIcon :name="phone ? 'X' : 'Sidebar'" :size="21" />
        </button>
      </div>
      <nav class="rail-links" :aria-label="tr('对话工具','Chat tools')">
        <button class="rail-btn" :class="{ selected:first && !searching && !temporary }" :title="tr('新对话','New chat')" :disabled="busy || !loaded" @click="go()">
          <ChatIcon name="ComposeEditSquare"/><span>{{ tr('新对话','New chat') }}</span>
        </button>
        <button v-if="!searching || !sidebar" class="rail-btn" :title="tr('搜索对话','Search chats') + ' (Ctrl K)'" @click="openSearch">
          <ChatIcon name="Search"/><span>{{ tr('搜索对话','Search chats') }}</span><kbd>Ctrl K</kbd>
        </button>
        <label v-else class="chat-search"><ChatIcon name="Search" :size="18"/><input ref="searchBox" v-model="search" :placeholder="tr('搜索标题和正文','Search titles and messages')"><button class="chat-icon" :aria-label="tr('关闭搜索','Close search')" @click="closeSearch"><ChatIcon name="X" :size="17"/></button></label>
        <a v-if="menuVisible(imageStudioUrl)" class="rail-btn canvas-link" :href="imageStudioUrl" target="_blank" rel="noopener noreferrer" :title="canvasLabel" :aria-label="canvasLabel">
          <ChatIcon name="Images"/><span>{{ canvasLabel }}</span><ChatIcon name="ArrowUpRight" :size="16" class="rail-aux"/>
        </a>
        <button class="rail-btn" :disabled="busy || !loaded || empty" :title="tr('选择模型与分组','Models and groups')" @click="mobileOpen=false;picker=true">
          <ChatIcon name="Cube"/><span>{{ tr('模型与分组','Models and groups') }}</span>
        </button>
        <button class="rail-btn" :disabled="busy || temporary" :title="tr('本机数据','Local data')" @click="showStorage"><ChatIcon name="DataControls"/><span>{{ tr('本机数据','Local data') }}</span></button>
      </nav>
      <div v-show="sidebar" class="chat-history">
        <h3 v-if="!sections.length">{{ tr('最近对话','Recents') }}</h3>
        <template v-for="section in sections" :key="section.label">
          <h3>{{ section.label }}</h3>
          <div v-for="row in section.items" :key="row.info.id" class="history-item" :class="{ selected:row.info.id===current?.info.id }">
            <button :title="row.info.title" :disabled="busy" @click="go(row.info.id,false,row.hit)"><ChatIcon v-if="row.info.pinned" name="Pin" :size="15"/><span>{{ row.info.title }}</span></button>
            <AntDropdown :trigger="['click']" :disabled="busy || temporary" overlay-class-name="work-menu">
              <button :aria-label="tr('管理对话','Manage chat')"><ChatIcon name="DotsHorizontalMoreMenu"/></button>
              <template #overlay><AntMenu :selectable="false" @click="({ key })=>historyAction(row.info,String(key))">
                <AntMenu.Item key="pin"><ChatIcon :name="row.info.pinned ? 'Unpin':'Pin'"/>{{ row.info.pinned ? tr('取消置顶','Unpin') : tr('置顶','Pin') }}</AntMenu.Item>
                <AntMenu.Item key="rename"><ChatIcon name="EditPencil"/>{{ tr('重命名','Rename') }}</AntMenu.Item>
                <AntMenu.Item key="remove" danger><ChatIcon name="Trash"/>{{ tr('删除','Delete') }}</AntMenu.Item>
              </AntMenu></template>
            </AntDropdown>
          </div>
        </template>
        <p v-if="loaded && !sections.length" class="chat-empty">{{ search ? tr('没有找到对话','No matching chats') : tr('暂无对话','No chats yet') }}</p>
        <button v-if="!search && local.history.value.length===limit" class="rail-btn" @click="limit+=60;local.refresh()">{{ tr('加载更多','Load more') }}</button>
      </div>
      <div class="rail-bottom">
        <button class="rail-btn rail-back" :title="tr('返回控制台','Back to console')" @click="returnToConsole"><ChatIcon name="ArrowLeft"/><span>{{ tr('返回控制台','Back to console') }}</span></button>
        <AntDropdown :trigger="['click']" placement="topLeft" overlay-class-name="work-menu">
          <button class="rail-account" :title="displayName" :aria-label="tr('账户和偏好设置','Account and preferences')">
            <AntAvatar :size="29" :src="auth.user?.avatar_url?.trim() || undefined">{{ displayName.slice(0,1).toUpperCase() }}</AntAvatar>
            <span class="account-name">{{ displayName }}</span><ChatIcon name="Settings" :size="19" class="rail-aux"/>
          </button>
          <template #overlay><AntMenu :selectable="false">
            <AntMenu.Item v-if="menuVisible('/profile')" key="profile" @click="$router.push('/profile')"><ChatIcon name="Settings"/>{{ tr('个人资料','Profile') }}</AntMenu.Item>
            <AntMenu.Item key="lang" @click="setLocale(zh?'en':'zh')"><ChatIcon name="Language"/>{{ zh?'English':'中文' }}</AntMenu.Item>
            <AntMenu.Item key="theme" @click="toggleTheme"><ChatIcon :name="isDark ? 'Sun' : 'Moon'"/>{{ isDark?tr('浅色模式','Light mode'):tr('深色模式','Dark mode') }}</AntMenu.Item>
          </AntMenu></template>
        </AntDropdown>
      </div>
    </aside>
    <section class="chat-stage" :inert="phone && mobileOpen">
      <header class="chat-header">
        <button v-if="phone" class="chat-icon mobile-toggle" :title="tr('展开侧栏','Show sidebar')" @click="toggleSidebar"><ChatIcon name="SidebarMenuMobile" :size="24"/></button>
        <span v-if="current || temporary" class="thread-title">{{ temporary ? tr('临时对话','Temporary chat') : current?.info.title }}</span>
        <span class="spacer" />
        <button v-if="phone && !first" class="chat-icon" :disabled="busy" :title="tr('新对话','New chat')" @click="go()"><ChatIcon name="ComposeEditSquare" :size="22"/></button>
        <button class="chat-icon temp-btn" :aria-pressed="temporary" :disabled="busy || !loaded" :title="temporary ? tr('退出临时对话','Leave temporary chat') : tr('临时对话','Temporary chat')" @click="go(undefined,!temporary)">
          <ChatIcon :name="temporary ? 'ChatDashedCheckedTemp' : 'ChatDashedTemp'" :size="23" />
        </button>
        <AntDropdown v-if="!first" :trigger="['click']" placement="bottomRight" overlay-class-name="work-menu">
          <button class="chat-icon" :title="tr('更多操作','More actions')"><ChatIcon name="DotsHorizontalMoreMenu" :size="22"/></button>
          <template #overlay><AntMenu :selectable="false">
            <AntMenu.Item key="settings" :disabled="busy" @click="openSettings()"><ChatIcon name="SettingsSlider"/>{{ tr('对话设置','Chat settings') }}</AntMenu.Item>
            <AntMenu.Item v-if="current && !temporary" key="md" @click="download()"><ChatIcon name="Download"/>{{ tr('导出当前版本','Export branch') }}</AntMenu.Item>
            <AntMenu.Item key="back" @click="returnToConsole"><ChatIcon name="ArrowLeft"/>{{ tr('返回控制台','Back to console') }}</AntMenu.Item>
          </AntMenu></template>
        </AntDropdown>
      </header>
      <div v-if="showNotice" class="chat-alert" role="alert">
        <span>{{ notices[conflict?'CONFLICT':memory?'MEMORY':notice] || notices.FILE }}</span>
        <RouterLink v-if="uncertain && notice==='INTERRUPTED'" class="chat-link" :to="{path:'/usage',query:{api_key_id:-1,request_id:uncertain}}" target="_blank" rel="noopener noreferrer">{{ tr('查看使用记录','View usage') }} ↗</RouterLink>
        <button v-if="conflict" @click="go(current?.info.id)">{{ tr('重新打开','Reopen') }}</button>
        <button v-else-if="memory" @click="download(true)">{{ tr('导出','Export') }}</button>
        <button v-else-if="notice==='AUTH'" @click="$router.push({path:'/login',query:{redirect:'/chat'}})">{{ tr('重新登录','Sign in') }}</button>
        <button v-else :title="tr('关闭','Close')" @click="notice='' "><ChatIcon name="X" :size="17"/></button>
      </div>
      <div v-show="!first" ref="scroller" class="chat-stream" @scroll="scroll">
        <div class="chat-transcript">
          <article v-for="m in path" :id="'m-'+m.id" :key="m.id" :class="['chat-row',m.role]">
            <template v-if="m.role==='user'">
              <div v-if="m.files.length" class="chat-files"><button v-for="file in m.files" :key="file.id" class="file-pill" @click="preview=file"><img v-if="file.kind==='image'" :src="file.value" alt=""><ChatIcon v-else name="FileDocument"/>{{ file.name }}</button></div>
              <div v-if="m.text" class="chat-bubble">{{ m.text }}</div>
            </template>
            <template v-else>
              <div class="answer-model"><PlatformBrandIcon :platform="m.selection.platform" :size="18"/>{{ m.selection.name }}</div>
              <ChatThinking v-if="m.thinking" :text="m.thinking" :active="m.status==='writing' && !m.text" :duration="m.thinkingMs"/>
              <ChatAnswer v-if="m.text" :ref="el=>{if(el) answers.set(m.id,el as InstanceType<typeof ChatAnswer>);else answers.delete(m.id)}" :text="m.text" :writing="m.status==='writing'"/>
              <ChatPending v-else-if="m.status==='writing' && !m.thinking"/>
              <span v-if="m.status==='length' || m.status==='interrupted'" class="muted">{{ m.status==='length' ? tr('达到输出长度','Output limit reached') : tr('回答已中断','Answer interrupted') }}</span>
            </template>
            <ChatMessageActions v-if="m.status!=='writing'" :disabled="busy" :message="m" :siblings="seen.get(m.parent) || []" @action="handleAction" @version="branch"/>
          </article>
        </div>
      </div>
      <div class="compose-area" :class="{first}">
        <button v-if="!first && !follow" class="chat-icon to-latest" :title="tr('回到最新','Jump to latest')" @click="latest"><ChatIcon name="ArrowDown"/></button>
        <div class="compose-wrap">
          <h1 v-if="first">{{ temporary ? tr('临时对话','Temporary chat') : tr('今天想一起完成什么？','What should we work on?') }}</h1>
          <p v-if="hint && !first" class="chat-hint">{{ hint }}</p>
          <ChatComposer ref="composer" v-model="draft" :first="first" :busy="busy" :locked="!loaded || empty" :disabled="!loaded || empty || conflict"
            :vision="!!offer?.model.metadata?.capabilities?.includes('vision')" :editing="!!editing" :model="offer?.model.name" :platform="offer?.model.platform" :effort="effort" :picker-open="picker"
            @notice="notice=$event" @picker="picker=true" @preview="preview=$event" @settings="openSettings()" @send="send()" @stop="stop" @cancel="cancelEdit"/>
          <div class="work-strip">
            <template v-if="!loaded"><span class="chat-spinner"/>{{ tr('正在加载模型','Loading models') }}</template>
            <template v-else-if="empty">
              <span v-if="!catalog">{{ tr('暂时无法加载模型','Could not load models') }}</span>
              <span v-else>{{ catalog.enabled ? tr('暂无可用模型，请检查权限和额度','Check model access and available credit') : tr('本站暂未开放网页对话','Web chat is not available yet') }}</span>
              <RouterLink v-if="catalog?.enabled && menuVisible('/purchase')" to="/purchase">{{ tr('充值 / 订阅','Top up') }}</RouterLink>
              <button class="strip-end" :disabled="refreshing" @click="refreshModels"><ChatIcon name="ArrowRotateCw" :size="17" :class="{ 'is-spinning':refreshing }"/>{{ tr('刷新','Refresh') }}</button>
            </template>
            <template v-else>
              <button class="strip-group" :disabled="busy" :title="offer?.group.name || tr('选择分组','Choose group')" @click="picker=true">
                <ChatIcon name="Folder" :size="17"/><span>{{ offer?.group.name || tr('选择分组','Choose group') }}</span>
                <b v-if="offer" class="chat-rate">{{ rateLabel(offer.rate) }}</b><ChatIcon name="ChevronDownMd" :size="14"/>
              </button>
              <button v-if="offer" class="strip-funding" :disabled="busy" @click="picker=true"><ChatIcon name="CreditCard" :size="18"/>{{ funding }}</button>
              <button v-else-if="menuVisible('/model-square')" class="strip-end" @click="$router.push('/model-square')"><ChatIcon name="Cube" :size="17"/>{{ tr('模型广场','Model square') }}</button>
              <button v-if="price" class="strip-end strip-price" :title="price" @click="pricing=true"><span>{{ price }}</span><ChatIcon name="InfoCircle" :size="16"/></button>
            </template>
          </div>
          <div v-if="first" class="suggestion-space">
            <div v-if="!draft.text && !draft.files.length && !draft.quote && !temporary && !empty" class="chat-examples">
              <button v-for="[icon,label,prompt] in examples" :key="label" @click="draft.text=prompt;composer?.focus()">
                <ChatIcon :name="icon" :size="19"/>{{ label }}<ChatIcon name="ArrowUpRight" :size="17" class="example-arrow"/>
              </button>
            </div>
          </div>
        </div>
      </div>
      <footer class="chat-note">{{ temporary ? tr('临时对话不保存历史，使用记录保留费用。','Temporary chats leave no history. Usage is still billed.') : tr('对话仅保存在此浏览器。发送时将所需内容交给模型处理，按所选方案计费。','Chats stay in this browser. Sent content goes to the model and is billed at the selected rate.') }}</footer>
    </section>
  </main>
  <ChatModelDialog v-if="picker" :anchor="composer?.modelButton" :mobile="phone" :offers="catalog?.offers || []" :disabled="busy"
    :selection="!first ? current?.info.selection : undefined" :active="offer?.offer_id" :recent="prefs.recent" :favorites="favorites" :retrying="!!retry" :refreshing="refreshing"
    @choose="chooseAndRetry" @favorite="favorite" @refresh="refreshModels" @close="closePicker" />
  <AntDrawer root-class-name="chat-sheet" v-model:open="params" :title="tr('对话设置','Chat settings')" :placement="phone?'bottom':'right'" :width="440" height="85dvh">
    <form class="chat-settings" @submit.prevent="updateSettings">
      <label>{{ tr('系统提示词','System instructions') }}<textarea v-model="form.system" rows="4" :placeholder="tr('可选，指定回答风格或角色','Optional style or role')"/></label>
      <label>{{ tr('携带的历史','History') }}<select v-model="form.rounds"><option value="auto">{{ tr('自动','Auto') }}</option><option :value="0">{{ tr('仅本轮','Current turn only') }}</option><option v-for="n in [2,4,8,16,32]" :key="n" :value="n">{{ tr(`最近 ${n} 轮`,`Last ${n} turns`) }}</option></select></label>
      <label>{{ tr('最大输出 Token','Maximum output tokens') }}<input v-model.number="form.max_output" type="number" min="1" :max="offer?.model.metadata?.max_output_tokens || undefined" :placeholder="tr('不限','No extra limit')"></label>
      <label v-if="offer?.efforts?.length">{{ tr('推理强度','Reasoning effort') }}<select v-model="form.effort"><option :value="undefined">{{ tr('模型默认','Model default') }}</option><option v-for="level in offer.efforts" :key="level" :value="level">{{ level }}</option></select></label>
      <template v-if="offer?.sampling">
        <label>{{ tr('温度','Temperature') }}<input v-model.number="form.temperature" type="number" min="0" max="2" step="0.01" :placeholder="tr('模型默认','Model default')"></label>
        <label>Top P<input v-model.number="form.top_p" type="number" min="0.01" max="1" step="0.01" :placeholder="tr('模型默认','Model default')"></label>
      </template>
      <div><button type="button" @click="form=defaults()">{{ tr('恢复默认','Reset') }}</button><button type="submit" class="primary" :disabled="busy"><ChatIcon name="CheckMd"/> {{ tr('保存','Save') }}</button></div>
      <button v-if="offer" type="button" class="price-details-btn" @click="pricing=true"><ChatIcon name="InfoCircle" :size="17"/>{{ tr('分组价格与计费规则','Pricing') }}</button>
    </form>
  </AntDrawer>
  <AntModal wrap-class-name="chat-modal" v-model:open="pricing" :title="tr('分组价格与计费规则','Pricing')" centered :footer="null">
    <div v-if="offer" class="chat-pricing">
      <div><PlatformBrandIcon :platform="offer.model.platform" :size="20"/><strong>{{ offer.model.name }}</strong></div>
      <p>{{ offer.group.name }} · {{ funding }}</p>
      <ModelOfferPricing :offer="offer" :effective-rate="offer.rate" currency="usd" />
    </div>
  </AntModal>
  <AntModal wrap-class-name="chat-modal" v-model:open="storage" :title="tr('本机数据','Local data')" centered :footer="null">
    <div class="chat-data">
      <p>{{ tr('清除浏览器数据、更换设备或域名后，原对话可能无法恢复。备份包含正文和附件，请妥善保管。','Clearing this browser or changing devices can remove access. Protect backups as they include messages and attachments.') }}</p>
      <small v-if="used">{{ tr('本站本机占用','Storage used by this site') }} · {{ used }}</small>
      <button v-if="current" @click="download()">{{ tr('导出当前版本为 Markdown','Export current branch as Markdown') }}</button>
      <button @click="download(true)">{{ tr('导出全部对话及附件','Back up all chats and attachments') }}</button>
      <input ref="fileInput" type="file" accept=".json" hidden @change="restoreFile">
      <button :disabled="!db" @click="fileInput?.click()">{{ tr('导入备份','Import backup') }}</button>
      <button class="destructive" :disabled="!db" @click="clearAll">{{ tr('清空当前账号的本机数据','Clear local data for this account') }}</button>
    </div>
  </AntModal>
  <AntModal wrap-class-name="chat-modal" :open="!!preview" :title="preview?.name" :footer="null" centered @cancel="preview=undefined">
    <img v-if="preview?.kind==='image'" class="max-h-[65dvh] mx-auto" :src="preview.value" alt=""><pre v-else class="max-h-[65dvh] overflow-auto whitespace-pre-wrap break-words">{{ preview?.value }}</pre>
  </AntModal>
</template>
