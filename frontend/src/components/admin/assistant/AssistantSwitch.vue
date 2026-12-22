<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { assistant, type AssistantStatus } from '@/api/admin/assistant'
import { useAppStore } from '@/stores'
import SettingsFeatureRow from '@/views/admin/settings/SettingsFeatureRow.vue'
const app = useAppStore()
const state = ref<AssistantStatus>()
const busy = ref(false)
const problem = ref('')
onMounted(async () => {
  try { state.value = await assistant.status() }
  catch (e) { problem.value = (e as Error).message }
})
async function change(on: boolean) {
  busy.value = true
  try {
    await assistant.enabled(on)
    state.value = await assistant.status()
    app.showSuccess(on ? '已开启 AI 助理' : '已关闭 AI 助理')
  } catch (e) { app.showError((e as Error).message) }
  finally { busy.value = false }
}
</script>

<template>
  <SettingsFeatureRow id="assistant-master" title="AI 助理" :model-value="!!state?.enabled" :disabled="!state?.ready || busy"
    description="仅管理员可用。切换立即生效；关闭后停止排队及运行中的任务，不会撤销已提交的操作。"
    :detail="problem || (state && !state.ready ? '请先在服务器配置独立限额存储和隔离 Worker，并启用 AI_ASSISTANT_ENABLED。' : '')"
    :to="{ name: 'AdminAssistant' }" link-text="前往 AI 助理" @update:model-value="change" />
</template>
