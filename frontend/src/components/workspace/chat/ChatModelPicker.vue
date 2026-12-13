<script setup lang="ts">
import { computed, nextTick, ref, shallowRef } from 'vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { modelOfferSummary } from '@/components/workspace/models/modelOfferPricing'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import type { Selection } from '@/utils/chat/thread'
import type { ChatOffer } from '@/api/chat'
import ChatIcon from './ChatIcon.vue'

const props = defineProps<{
  offers: ChatOffer[]; selection?: Selection; active?: string; favorites: string[]; recent: string[]; disabled: boolean
  mobile: boolean; retrying: boolean; refreshing: boolean
}>()
const emit = defineEmits<{ choose: [offer: ChatOffer]; favorite: [id: string]; refresh: []; close: [] }>()
const { tr, rateLabel } = useChatText()
const search = ref('')
const input = ref<HTMLInputElement>()
const menu = ref<HTMLElement>()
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
const score = (o: ChatOffer) => props.favorites.includes(o.offer_id) ? -20 : props.recent.includes(o.offer_id) ? props.recent.indexOf(o.offer_id) - 10 : 0
const groups = computed(() => {
  const map = new Map<string, ChatOffer[]>()
  const term = search.value.trim().toLowerCase()
  for (const offer of [...props.offers].sort((a,b) => score(a) - score(b))) {
    const key = offer.model.platform + '/' + offer.model.name
    if (![key, offer.group.name, offer.model.metadata?.vendor, funding(offer)].join(' ').toLowerCase().includes(term)) continue
    if (!map.has(key)) map.set(key,[])
    map.get(key)!.push(offer)
  }
  return Array.from(map.values())
})
function funding(o: ChatOffer) {
  return o.funding_source === 'balance' ? tr('余额','Balance') : tr('通用订阅','Subscription')
}
function price(o: ChatOffer) {
  const summary = modelOfferSummary({ ...o.group, user_rate_multiplier: o.rate },o.model)
  const plus = summary.hasLevels ? tr(' 起',' +') : ''
  return ('unit' in summary ? `${summary.unit}${tr(' / 次',' / call')}` : `${tr('输入','In')} ${summary.input} · ${tr('输出','Out')} ${summary.output} / 1M`) + plus
}
function step(e: KeyboardEvent) {
  const nodes = Array.from(menu.value?.querySelectorAll<HTMLButtonElement>('.chat-offer:not(:disabled)') ?? [])
  if (!nodes.length) return
  const i = nodes.findIndex(node => node === document.activeElement)
  const next = e.key === 'ArrowDown' ? i + 1 : (i < 0 ? -1 : i - 1)
  nodes[(next + nodes.length) % nodes.length].focus()
}
</script>

<template>
  <section v-if="pending" class="chat-picker switch-choice" aria-live="polite">
    <strong>{{ retrying ? tr('重新回答？','Regenerate response?') : tr('切换模型或分组？','Switch model or group?') }}</strong>
    <div class="choice-target">
      <PlatformBrandIcon :platform="pending.model.platform" :size="20" />
      <div><strong>{{ pending.model.name }}</strong>
        <div>{{ pending.group.name }} <b class="chat-rate">{{ rateLabel(pending.rate) }}</b> · {{ funding(pending) }}</div>
        <small>{{ price(pending) }}</small>
      </div>
    </div>
    <p v-if="changesRoute(pending)">{{ tr('切换后，模型可能需要重新建立上下文缓存。对话越长，下一次回复的费用可能越高。','Switching may rebuild the context cache. Longer conversations can make the next reply more expensive.') }}</p>
    <p v-if="retrying">{{ tr('确认后将立即重新回答，并按所选方案计费。','Confirming immediately starts a new billed response.') }}</p>
    <footer>
      <button ref="cancelButton" @click="cancelChoice">{{ tr('取消','Cancel') }}</button>
      <button class="confirm-choice" :disabled="disabled || refreshing" @click="emit('choose',pending)">{{ retrying ? tr('重新回答','Regenerate') : tr('确认切换','Switch') }}</button>
    </footer>
  </section>
  <section v-show="!pending" ref="menu" class="chat-picker" @keydown.down.prevent="step" @keydown.up.prevent="step">
    <header class="picker-head">
      <strong>{{ retrying ? tr('换模型回答','Regenerate with') : tr('模型与分组','Models and groups') }}</strong>
      <button class="chat-icon" :disabled="refreshing" :title="tr('刷新模型和价格','Refresh models and prices')" @click="emit('refresh')">
        <ChatIcon name="ArrowRotateCw" :class="{ 'is-spinning': refreshing }" :size="18" />
      </button>
      <button v-if="mobile" class="chat-icon" :aria-label="tr('关闭','Close')" @click="emit('close')"><ChatIcon name="X" /></button>
    </header>
    <label class="chat-search">
      <ChatIcon name="Search" :size="18" />
      <input ref="input" v-model="search" :aria-label="tr('搜索模型、厂商或分组','Find a model, provider or group')" :placeholder="tr('搜索模型、厂商或分组','Find a model, provider or group')">
      <button v-if="search" class="chat-icon" :aria-label="tr('清空搜索','Clear search')" @click="search=''; input?.focus()"><ChatIcon name="X" :size="16" /></button>
    </label>
    <div class="offers-list">
      <section v-for="group in groups" :key="group[0].model.platform + '/' + group[0].model.name">
        <h3>
          <PlatformBrandIcon :platform="group[0].model.platform" :size="19" />
          <span>{{ group[0].model.name }}</span>
          <small v-if="group[0].model.metadata?.context_window || group[0].model.metadata?.catalog_context">{{ Math.round((group[0].model.metadata.context_window || group[0].model.metadata.catalog_context || 0) / 1000) }}K</small>
        </h3>
        <div v-for="o in group" :key="o.offer_id" class="offer-line" :class="{selected:o.offer_id===active}">
          <button class="chat-offer" :disabled="disabled || refreshing" :aria-pressed="o.offer_id===active" @click="requestChoice(o,$event)">
            <span>{{ o.group.name }} <b class="chat-rate">{{ rateLabel(o.rate) }}</b> · {{ funding(o) }}<small>{{ price(o) }}</small></span>
            <ChatIcon v-if="o.offer_id===active" name="CheckMd" />
          </button>
          <button class="chat-icon" :title="favorites.includes(o.offer_id) ? tr('取消收藏','Remove favorite') : tr('收藏','Favorite')"
            :aria-pressed="favorites.includes(o.offer_id)" @click="emit('favorite',o.offer_id)">
            <ChatIcon :name="favorites.includes(o.offer_id) ? 'StarFilled' : 'Star'" :size="17" />
          </button>
        </div>
      </section>
      <p v-if="!groups.length" class="picker-empty">{{ tr('没有匹配的可用方案','No matching offers') }}</p>
    </div>
  </section>
</template>
