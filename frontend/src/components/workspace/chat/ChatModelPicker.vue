<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import type { Selection } from '@/utils/chat/thread'
import type { ChatOffer, Funding } from '@/api/chat'
import ChatIcon from './ChatIcon.vue'
import ChatModelOption from './ChatModelOption.vue'

const props = defineProps<{
  offers: ChatOffer[]; selection?: Selection; active?: string; favorites: string[]; recent: string[]; disabled: boolean
  mobile: boolean; retrying: boolean; refreshing: boolean; showRoutes?: boolean
}>()
const emit = defineEmits<{ choose: [offer: ChatOffer]; favorite: [id: string]; refresh: []; close: [] }>()
const { tr, rateLabel, fundingLabel, offerPrice } = useChatText()
const search = ref('')
const input = ref<HTMLInputElement>()
const list = ref<HTMLElement>()
const pending = shallowRef<ChatOffer>()
const cancelButton = ref<HTMLButtonElement>()
let opener: HTMLButtonElement | undefined
function changesRoute(o: ChatOffer) {
  const previous = props.selection
  if (!previous) return false
  const sameGroup = previous.groupId != null ? previous.groupId === o.group.id : previous.group === o.group.name
  return !sameGroup || previous.name !== o.model.name || previous.platform !== o.model.platform
}
function requestChoice(o: ChatOffer, event: MouseEvent) {
  if (props.disabled || props.refreshing) return
  if (!props.retrying && !changesRoute(o)) {
    emit('choose',o)
    return
  }
  opener = event.currentTarget as HTMLButtonElement
  pending.value = o
  void nextTick(() => cancelButton.value?.focus({ preventScroll:true }))
}
function cancelChoice() {
  pending.value = undefined
  void nextTick(() => opener?.focus({ preventScroll:true }))
}
function back() {
  if (pending.value) cancelChoice()
  else if (showGroups.value) showGroups.value = false
  else emit('close')
}
defineExpose({ back })

type Scope = 'all' | 'favorites' | 'recent' | number
const scope = ref<Scope>('all')
const showGroups = ref(false)
const source = ref<Funding>()
const sources = computed(() => [...new Set(props.offers.map(o => o.funding_source))])
const scopes = computed(() => [
  { key:'all', icon:'Cube', label:tr('全部模型','All models'), short:tr('全部','All') },
  { key:'favorites', icon:'Star', label:tr('我的收藏','Favorites'), short:tr('收藏','Saved') },
  { key:'recent', icon:'History', label:tr('最近使用','Recent'), short:tr('最近','Recent') },
] as const)
const modelKey = (o: ChatOffer) => `${o.model.platform}/${o.model.name}`
const activeOffer = props.offers.find(o => o.offer_id === props.active)
const expanded = ref(props.showRoutes && activeOffer ? modelKey(activeOffer) : '')
// 打开时确定排序。点星标不能让手指下的报价跳到另一条计费线路。
const pinned = new Set(props.favorites)
const groups = computed(() => {
  const entries = new Map<number, { id: number; name: string; platform: string; models: Set<string> }>()
  for (const o of props.offers) {
    const { id, name, platform } = o.group
    if (!entries.has(id)) entries.set(id, { id, name, platform, models: new Set() })
    entries.get(id)!.models.add(modelKey(o))
  }
  return entries
})
const selectedGroup = computed(() => typeof scope.value === 'number' ? groups.value.get(scope.value) : undefined)

// 同一模型可有多条分组和扣费来源。先筛选真实报价再归并，不能将不同厂商或计费方式互换。
const normalize = (text: string) => text.toLowerCase().replace(/[\s._-]+/g, '')
const entries = computed(() => props.offers.map(offer => ({
  offer, key: modelKey(offer),
  text: [offer.model.name, offer.model.platform, offer.model.metadata?.vendor, offer.group.name, fundingLabel(offer.funding_source)]
    .map(value => normalize(value ?? '')).join(' '),
})))
const models = computed(() => {
  const terms = search.value.trim().split(/\s+/).map(normalize)
  const byModel = new Map<string, { key: string; offers: ChatOffer[]; rank: number }>()
  const saved = new Set(props.favorites)
  const recent = new Map(props.recent.map((id, i) => [id, i]))
  const priority = (o: ChatOffer) => {
    if (scope.value !== 'recent') {
      if (o.offer_id === props.active) return -2
      if (pinned.has(o.offer_id)) return -1
    }
    return recent.get(o.offer_id) ?? recent.size
  }
  for (const { offer, key, text } of entries.value) {
    if (typeof scope.value === 'number' && offer.group.id !== scope.value) continue
    if (scope.value === 'favorites' && !saved.has(offer.offer_id)) continue
    if (scope.value === 'recent' && !recent.has(offer.offer_id)) continue
    if (source.value && offer.funding_source !== source.value) continue
    if (!terms.every(term => text.includes(term))) continue
    const row = byModel.get(key) ?? { key, offers: [], rank: recent.size }
    row.rank = Math.min(row.rank, priority(offer))
    if (offer.offer_id === props.active) row.offers.unshift(offer)
    else row.offers.push(offer)
    byModel.set(key, row)
  }
  return Array.from(byModel.values()).sort((a, b) => a.rank - b.rank)
})
function filterBy(value: Scope) {
  scope.value = value
  showGroups.value = false
}
watch([scope, source, search], () => {
  expanded.value = ''
  if (list.value) list.value.scrollTop = 0
})
watch(() => props.offers, () => {
  if (typeof scope.value === 'number' && !selectedGroup.value) scope.value = 'all'
  if (source.value && !sources.value.includes(source.value)) source.value = undefined
  if (pending.value) cancelChoice()
})
watch(() => props.mobile, () => { showGroups.value = false })
function toggle(key: string) {
  expanded.value = expanded.value === key ? '' : key
  if (!expanded.value) return
  void nextTick(() => {
    const row = list.value?.querySelector<HTMLElement>('.model-option.expanded')
    if (!row || !list.value) return
    const target = row.offsetHeight > list.value.clientHeight ? row.firstElementChild : row
    target?.scrollIntoView({ block:'nearest' })
  })
}
function step(e: KeyboardEvent) {
  if (e.isComposing || !(e.target instanceof HTMLElement)) return
  const fromSearch = e.target === input.value
  if (!fromSearch && !list.value?.contains(e.target)) return
  const nodes = Array.from(list.value?.querySelectorAll<HTMLButtonElement>('.chat-offer:not(:disabled)') ?? [])
  if (!nodes.length) return
  if (e.key === 'Enter' && fromSearch) {
    e.preventDefault()
    nodes[0].focus()
    nodes[0].click()
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const i = nodes.indexOf(e.target as HTMLButtonElement)
    const next = e.key === 'ArrowDown' ? i + 1 : (i < 0 ? nodes.length - 1 : i - 1)
    if (next < 0) input.value?.focus()
    else nodes[next % nodes.length].focus()
  }
}
</script>

<template>
  <section v-if="pending" class="chat-picker switch-choice" aria-live="polite">
    <strong>{{ retrying ? tr('重新回答？','Regenerate response?') : tr('切换模型或分组？','Switch model or group?') }}</strong>
    <div class="choice-target">
      <PlatformBrandIcon :platform="pending.model.platform" :size="20" />
      <div><strong>{{ pending.model.name }}</strong>
        <div>{{ pending.group.name }} <b class="chat-rate">{{ rateLabel(pending.rate) }}</b> · {{ fundingLabel(pending.funding_source) }}</div>
        <small>{{ offerPrice(pending) }}</small>
      </div>
    </div>
    <p v-if="changesRoute(pending)">{{ tr('切换后，模型可能需要重新建立上下文缓存。对话越长，下一次回复的费用可能越高。','Switching may rebuild the context cache. Longer conversations can make the next reply more expensive.') }}</p>
    <p v-if="retrying">{{ tr('确认后将立即重新回答，并按所选方案计费。','Confirming immediately starts a new billed response.') }}</p>
    <footer>
      <button ref="cancelButton" @click="cancelChoice">{{ tr('取消','Cancel') }}</button>
      <button class="confirm-choice" :disabled="disabled || refreshing" @click="emit('choose',pending)">{{ retrying ? tr('重新回答','Regenerate') : tr('确认切换','Switch') }}</button>
    </footer>
  </section>
  <section v-show="!pending" class="chat-picker model-browser" @keydown="step">
    <header class="picker-head">
      <strong>{{ retrying ? tr('换模型回答','Regenerate with') : tr('模型与分组','Models and groups') }}</strong>
      <div class="chat-search" role="search">
        <ChatIcon name="Search" :size="18" />
        <input ref="input" v-model="search" :autofocus="!mobile" :aria-label="tr('搜索模型、厂商或分组','Find a model, provider or group')"
          :placeholder="tr('搜索模型、厂商或分组','Find a model, provider or group')" @input="showGroups = false">
        <button v-if="search" class="chat-icon" :aria-label="tr('清空搜索','Clear search')" @click="search=''; input?.focus()"><ChatIcon name="X" :size="16" /></button>
      </div>
      <button class="chat-icon" :disabled="refreshing" :title="tr('刷新模型和价格','Refresh models and prices')" @click="emit('refresh')">
        <ChatIcon name="ArrowRotateCw" :class="{ 'is-spinning': refreshing }" :size="18" />
      </button>
      <button class="chat-icon" :autofocus="mobile" :aria-label="tr('关闭','Close')" @click="emit('close')"><ChatIcon name="X" /></button>
    </header>
    <div class="picker-body">
      <nav class="picker-nav" :aria-label="tr('筛选模型','Filter models')">
        <div class="picker-scopes">
          <button v-for="item in scopes" :key="item.key" :aria-pressed="!showGroups && item.key === scope" @click="filterBy(item.key)">
            <ChatIcon v-if="!mobile" :name="item.icon" :size="18" />{{ mobile ? item.short : item.label }}
          </button>
          <button v-if="mobile" class="mobile-groups" :aria-expanded="showGroups" :aria-pressed="!!selectedGroup || showGroups" @click="showGroups = !showGroups">
            <span>{{ selectedGroup?.name ?? tr('分组','Groups') }}</span><ChatIcon name="ChevronDownMd" :size="16" />
          </button>
        </div>
        <div v-if="!mobile || showGroups" class="picker-groups">
          <h3 v-if="!mobile">{{ tr('分组','Groups') }}</h3>
          <button v-for="group in groups.values()" :key="group.id" :aria-pressed="group.id === scope" :title="group.name" @click="filterBy(group.id)">
            <PlatformBrandIcon :platform="group.platform" :size="17" />
            <span class="group-label">{{ group.name }}</span><small>{{ group.models.size }}</small>
          </button>
        </div>
      </nav>
      <div v-show="!showGroups" class="chat-picker-results">
        <div class="chat-picker-summary">
          <span aria-live="polite">{{ tr(`${models.length} 个模型`, models.length === 1 ? '1 model' : `${models.length} models`) }}</span>
          <div v-if="sources.length > 1" class="picker-funding" role="group" :aria-label="tr('计费方式','Billing')">
            <button :aria-pressed="!source" @click="source = undefined">{{ tr('全部方式', 'All') }}</button>
            <button v-for="fund in sources" :key="fund" :aria-pressed="source === fund" @click="source = fund">{{ fundingLabel(fund) }}</button>
          </div>
        </div>
        <div ref="list" class="offers-list" :aria-busy="refreshing">
          <ChatModelOption v-for="row in models" :key="row.key" :offers="row.offers" :active="active" :expanded="row.key === expanded"
            :favorites="favorites" :disabled="disabled || refreshing" @choose="requestChoice" @favorite="emit('favorite',$event)" @toggle="toggle(row.key)" />
          <div v-if="!models.length" class="picker-empty">
            <p v-if="!search && !source && scope === 'favorites'">{{ tr('点亮计费方案旁的星标，就能在这里快速找到它。','Star an offer to find it here.') }}</p>
            <p v-else-if="!search && !source && scope === 'recent'">{{ tr('使用过的模型会出现在这里。','Models you use will appear here.') }}</p>
            <p v-else>{{ tr('没有匹配的可用模型','No matching models') }}</p>
            <button v-if="scope !== 'all' || source || search" @click="filterBy('all'); source = undefined; search = ''">{{ tr('查看全部模型','View all models') }}</button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
