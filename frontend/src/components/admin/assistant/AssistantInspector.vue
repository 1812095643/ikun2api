<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Button, Input, Select, Textarea, Empty, Spin, Alert } from 'ant-design-vue'
import { assistant, imPlatforms, names, type Receipt, type Area, type ToolEntry, type Task } from '@/api/admin/assistant'
import { useAppStore } from '@/stores'
const props = defineProps<{ panel: 'receipts' | 'tools' | 'memory'; room: string; task?: Task; revision: number; ready: boolean }>()
const app = useAppStore()
const prefs = ref('')
const note = ref('')
const busy = ref(false)
const error = ref('')
const receipts = ref<Receipt[]>([])
const query = ref('')
const area = ref('')
const entries = ref<ToolEntry[]>([])
const areas = ref<Area[]>([])
const selected = computed(() => areas.value.find(a => a.page === area.value))
let generation = 0

async function load() {
  const turn = ++generation
  error.value = ''
  busy.value = true
  try {
    if (props.panel === 'memory') {
      if (!props.ready) return
      const [personal, local] = await Promise.all([assistant.memory('preferences'), props.room ? assistant.memory(props.room) : null])
      prefs.value = personal.content
      note.value = local?.content || ''
    } else if (props.panel === 'receipts' && props.task) {
      const all: Receipt[] = []
      for (let offset = 0; offset < 32; offset += 8) {
        const batch = await assistant.receipts(props.task.id, offset)
        if (generation !== turn) return
        all.push(...batch)
        if (batch.length < 8) break
      }
      receipts.value = all
    } else if (props.panel === 'tools') {
      const result = await assistant.tools(query.value.trim(), area.value)
      if (turn !== generation) return
      areas.value = result.coverage
      entries.value = result.tools.filter(e => !area.value || e.page === area.value)
    }
  } catch (e) { error.value = (e as Error).message }
  finally { if (turn === generation) busy.value = false }
}
async function remember() {
  busy.value = true
  try {
    await assistant.remember('preferences', prefs.value)
    if (props.room) await assistant.remember(props.room, note.value)
    app.showSuccess('记忆已更新')
    error.value = ''
  } catch (e) { error.value = (e as Error).message }
  finally { busy.value = false }
}
onMounted(load)
watch(() => props.revision, () => { if (props.panel === 'receipts') void load() })
watch([query, area], (_, __, cleanup) => {
  const timer = setTimeout(load, 220)
  cleanup(() => clearTimeout(timer))
})
</script>

<template>
  <div class="inspector">
    <Alert v-if="error" :message="error" type="warning" />
    <template v-if="panel === 'memory'">
      <label>两位助理共用的个人偏好<Textarea v-model:value="prefs" :disabled="!ready" :rows="6" placeholder="如：每日流水按币种分开，先报实收。" :maxlength="1024" /></label>
      <label v-if="room">本次会话摘要<Textarea v-model:value="note" :disabled="!ready" :rows="6" placeholder="只在这次对话里使用" :maxlength="1024" /></label>
      <small>清空后保存即可删除。不要记录密码或密钥。</small>
      <Button type="primary" :disabled="!ready" :loading="busy" @click="remember">保存记忆</Button>
    </template>
    <template v-else-if="panel === 'tools'">
      <Input v-model:value="query" placeholder="搜索工具，如：公告、倍率、流水" allow-clear @input="area = ''" />
      <Select v-model:value="area" show-search option-filter-prop="label" :options="[{ value: '', label: '全部页面' }, ...areas.map(a => ({ value: a.page, label: a.label }))]" @change="query = ''" />
      <div v-if="selected"><RouterLink :to="selected.route">前往{{ selected.label }} →</RouterLink>
        <p v-if="selected.manual_functions?.length">人工操作：{{ selected.manual_functions.join('、') }}</p>
      </div>
      <small>按审批执行档展示，实际权限仍受助理设置限制。最多显示 50 条。</small>
      <section v-for="tool in entries" :key="tool.name">
        <small>{{ areas.find(a => a.page === tool.page)?.label }} · {{ !tool.available ? '未开放' : tool.approval === 'none' ? '可直接查询' : tool.approval === 'step_up' ? '审批与二次验证' : '需确认' }}</small>
        <p>{{ tool.description }}</p><code>{{ tool.name }}</code>
      </section>
      <Empty v-if="!busy && !entries.length && !selected" description="未找到匹配的工具" />
    </template>
    <template v-else-if="task">
      <small>任务编号 · {{ task.id }}</small>
      <section v-for="r in receipts" :key="r.invocation_id">
        <strong>{{ task.runs.find(a => a.agent === r.agent)?.name || names[r.agent] }} · {{ r.ok ? '已完成' : '未确认成功' }}</strong>
        <small>管理员 #{{ r.actor_id }} · {{ r.approval_platform ? imPlatforms[r.approval_platform] + "私聊" : "站内" }} · {{ r.duration_ms }} ms</small>
        <code>{{ r.tool }}</code>
        <small v-if="r.operation_id">执行编号 · {{ r.operation_id }}</small>
        <pre v-if="r.parameters">{{ JSON.stringify(r.parameters, null, 2) }}</pre>
        <pre v-if="r.result">{{ JSON.stringify(r.result, null, 2) }}</pre>
      </section>
      <Empty v-if="!busy && !receipts.length" description="此任务尚无工具回执" />
    </template>
    <Spin v-if="busy" />
  </div>
</template>

<style scoped>
.inspector, label, section { display: grid; min-width: 0; gap: 12px; }
section { border-bottom: 1px solid #8883; padding-block: 10px 16px; gap: 6px; }
small, code { font-size: 12px; opacity: .75; overflow-wrap: anywhere; }
p { line-height: 1.65; margin: 4px 0; }
pre { margin: 0; border-radius: 8px; padding: 12px; background: #8881; font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 380px; }
</style>
