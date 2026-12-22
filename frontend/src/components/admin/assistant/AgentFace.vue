<script setup lang="ts">
import { watch, ref } from 'vue'
import { assistant, type Member } from '@/api/admin/assistant'
import meijiaoyang from '@/assets/console/ai-assistant/meijiaoyang.png'
import zhengxiatou from '@/assets/console/ai-assistant/zhengxiatou.png'

const props = withDefaults(defineProps<{ id: Member; avatar?: string; size?: number; active?: boolean }>(), { size: 36 })
const preset = { meijiaoyang, zhengxiatou }
const url = ref('')
watch(() => props.avatar, async (id, _, cleanup) => {
  let alive = true
  url.value = ''
  cleanup(() => {
    alive = false
    if (url.value) URL.revokeObjectURL(url.value)
  })
  if (!id) return
  try {
    const blob = await assistant.avatar(id)
    if (alive && blob.type === 'image/png') url.value = URL.createObjectURL(blob)
  } catch { /* 历史头像不存在时回退到原图。 */ }
}, { immediate: true })
</script>

<template>
  <img class="agent-face" :class="{ working: active }" :style="{ width: size + 'px', height: size + 'px' }" :src="url || preset[id]" alt="" />
</template>

<style scoped>
.agent-face { flex: none; object-fit: cover; border-radius: 50%; display: block; }
@media (prefers-reduced-motion: no-preference) {
  .working { animation: thinking 2.2s ease-in-out infinite; transform-origin: 50% 80%; }
}
@keyframes thinking {
  0%, 65%, 100% { transform: none; }
  20% { transform: translateY(-2px) rotate(-8deg); }
  38% { transform: rotate(5deg); }
}
</style>
