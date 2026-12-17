<script setup lang="ts">
import { shallowRef, onMounted, onBeforeUnmount } from 'vue'
import AntButton from 'ant-design-vue/es/button'
import { EyeInvisibleOutlined, EyeOutlined } from '@ant-design/icons-vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
const props = defineProps<{ id: string; field: string; present: boolean; read: (id: string, field: string) => Promise<string> }>()
const value = shallowRef(''), busy = shallowRef(false)
let timer: ReturnType<typeof setTimeout> | undefined
let alive = true
const { copyToClipboard } = useClipboard(), app = useAppStore()
function clear() { value.value = ''; if (timer) clearTimeout(timer) }
async function act(copy: boolean) {
 if (busy.value || !props.present) return
 if (!copy && value.value) { clear(); return }
 busy.value = true
 try {
  const text = await props.read(props.id, props.field)
  if (!alive || document.hidden) return
  if (copy) { if (await copyToClipboard(text)) app.showSuccess('已复制') }
  else { value.value = text; timer = setTimeout(clear, 60000) }
 } catch { /* 由统一验证流程提示。 */ }
 finally { busy.value = false }
}
function visibility() { if (document.hidden) clear() }
onMounted(() => document.addEventListener('visibilitychange', visibility))
onBeforeUnmount(() => { alive = false; clear(); document.removeEventListener('visibilitychange', visibility) })
</script>
<template>
  <div v-if="present" class="vault-secret">
    <AntButton type="text" size="small" :disabled="busy" :aria-label="'复制 ' + field" title="复制" @click="act(true)">{{ value || '••••••' }}</AntButton>
    <AntButton type="text" size="small" :loading="busy" :aria-label="(value ? '隐藏 ' : '查看 ') + field" :title="value ? '隐藏' : '查看 60 秒'" @click="act(false)">
      <template #icon><EyeInvisibleOutlined v-if="value" /><EyeOutlined v-else /></template>
    </AntButton>
  </div>
  <span v-else class="vault-muted">—</span>
</template>

<style scoped>
.vault-secret { display: inline-flex; align-items: center; min-width: 82px; max-width: 170px; }
.vault-secret .ant-btn:first-child { padding-inline: 3px; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.vault-secret .ant-btn:last-child { flex: none; color: var(--ikun-muted); }
</style>
