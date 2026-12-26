<script setup lang="ts">
import { computed } from 'vue'
import type { ChatOffer } from '@/api/chat'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import ChatIcon from './ChatIcon.vue'

const props = defineProps<{
  offers: ChatOffer[]; expanded: boolean; active?: string; favorites: string[]; disabled: boolean
}>()
const emit = defineEmits<{ choose: [offer: ChatOffer, event: MouseEvent]; favorite: [id: string]; toggle: [] }>()
const { tr, rateLabel, fundingLabel, offerPrice } = useChatText()
const multiple = computed(() => props.offers.length > 1)
const selected = computed(() => props.offers.find(o => o.offer_id === props.active))
const first = computed(() => selected.value ?? props.offers[0])
const model = computed(() => first.value.model)
const context = computed(() => model.value.metadata?.context_window || model.value.metadata?.catalog_context)
const starred = computed(() => props.offers.some(o => props.favorites.includes(o.offer_id)))
const summary = computed(() => {
  const groups = new Map(props.offers.map(o => [o.group.id, o.group.name]))
  const names = [...groups.values()].slice(0, 2).join(' · ')
  const sources = [...new Set(props.offers.map(o => fundingLabel(o.funding_source)))]
  if (groups.size === 1) return `${names} · ${sources.join(' / ')}`
  return groups.size > 2 ? tr(`${names} 等 ${groups.size} 个分组`, `${names} + ${groups.size - 2} more`) : names
})
</script>

<template>
  <section class="model-option" :class="{ expanded }">
    <div v-if="multiple" class="offer-line model-line" :class="{ selected: selected && !expanded }">
      <button class="chat-offer" :aria-expanded="expanded" @click="emit('toggle')">
        <PlatformBrandIcon :platform="model.platform" :size="21" />
        <span class="offer-main">
          <span class="model-name">
            <strong>{{ model.name }}</strong><small v-if="context">{{ Math.round(context / 1000) }}K</small>
            <ChatIcon v-if="starred" name="StarFilled" class="starred" :size="14" />
          </span>
          <span v-if="selected" class="offer-meta">{{ selected.group.name }} · {{ rateLabel(selected.rate) }} · {{ fundingLabel(selected.funding_source) }}</span>
          <span v-else class="offer-meta" :title="summary">{{ summary }}</span>
        </span>
        <ChatIcon v-if="selected && !expanded" name="CheckMd" class="offer-check" :size="18" />
        <span class="offer-count">{{ tr(`${offers.length} 个方案`, `${offers.length} offers`) }}</span>
        <ChatIcon name="ChevronDownMd" :size="17" class="expand-mark" />
      </button>
    </div>
    <template v-if="!multiple || expanded">
      <div v-for="o in offers" :key="o.offer_id" class="offer-line" :class="{ selected: o.offer_id === active, 'offer-detail': multiple }">
        <button class="chat-offer" :disabled="disabled" :aria-pressed="o.offer_id === active" @click="emit('choose', o, $event)">
          <PlatformBrandIcon v-if="!multiple" :platform="model.platform" :size="21" />
          <span class="offer-main">
            <span v-if="!multiple" class="model-name">
              <strong>{{ model.name }}</strong><small v-if="context">{{ Math.round(context / 1000) }}K</small>
            </span>
            <span class="offer-route">
              <span :title="o.group.name">{{ o.group.name }}</span>
              <b class="chat-rate">{{ rateLabel(o.rate) }}</b>
              <span>{{ fundingLabel(o.funding_source) }}</span>
            </span>
          </span>
          <span class="offer-price">{{ offerPrice(o) }}</span>
          <ChatIcon v-if="o.offer_id === active" name="CheckMd" class="offer-check" :size="18" />
        </button>
        <button class="chat-icon" :aria-pressed="favorites.includes(o.offer_id)"
          :title="favorites.includes(o.offer_id) ? tr('取消收藏','Remove favorite') : tr('收藏','Favorite')"
          :aria-label="[tr('收藏','Favorite'), model.name, o.group.name, fundingLabel(o.funding_source)].join(' ')"
          @click="emit('favorite',o.offer_id)">
          <ChatIcon :name="favorites.includes(o.offer_id) ? 'StarFilled' : 'Star'" :size="17" />
        </button>
      </div>
    </template>
  </section>
</template>
