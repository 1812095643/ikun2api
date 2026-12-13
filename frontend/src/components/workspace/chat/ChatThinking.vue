<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useChatText } from '@/composables/workspace/chat/useChatText'
import ChatIcon from './ChatIcon.vue'
import ChatAnswer from './ChatAnswer.vue'

const props = defineProps<{ text: string; active: boolean; duration?: number }>()
const { tr } = useChatText()
const expanded = ref(props.active)
const scrollBox = ref<HTMLElement>()
const follow = ref(true)
const label = computed(() => {
  if (props.active) return tr('正在思考','Thinking')
  const seconds = Math.floor((props.duration ?? 0) / 1000)
  return seconds > 0 ? tr(`已思考 ${seconds} 秒`, `Thought for ${seconds}s`) : tr('思考过程','Thinking details')
})
function trackScroll() {
  const el = scrollBox.value
  if (el) follow.value = el.scrollHeight - el.clientHeight - el.scrollTop < 24
}
watch(() => props.active, active => { expanded.value = active })
watch(() => props.text, () => {
  const el = scrollBox.value
  if (el && props.active && follow.value) el.scrollTop = el.scrollHeight
}, { flush: 'post' })
</script>

<template>
  <section class="chat-thinking">
    <button type="button" :aria-expanded="expanded" @click="expanded = !expanded">
      <span :class="{ 'chat-wait':active }">{{ label }}<template v-if="active"><i/><i/><i/></template></span>
      <ChatIcon name="ChevronRight" :size="15"/>
    </button>
    <div v-if="expanded" ref="scrollBox" class="thought-body" @scroll="trackScroll">
      <ChatAnswer :text="text" :writing="active" />
    </div>
  </section>
</template>
