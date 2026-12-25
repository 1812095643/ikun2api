<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CodeOutlined, RightOutlined, LoadingOutlined } from '@ant-design/icons-vue'
import dayjs from 'dayjs'
import { assistant, names, type Task, type TaskStep, type Receipt } from '@/api/admin/assistant'
import ChatAnswer from '@/components/workspace/chat/ChatAnswer.vue'

const props = defineProps<{ task: Task }>()
const complete = computed(() => props.task.runs.every(r => r.state === 'completed'))
const active = computed(() => props.task.runs.some(r => ['queued','running','executing'].includes(r.state)))
const expanded = ref(!complete.value)
const history = ref<TaskStep[]>([])
const more = ref(false)
const loading = ref(false)
const problem = ref(false)
const stages = { approval: '请求确认', question: '向你提问', supplement: '你的补充', handoff: '交接', note: '', phase: '', tool: '' }
const duration = computed(() => {
  const end = Math.max(...props.task.runs.map(r => r.updated_at_ms))
  const seconds = Math.max(1, Math.round((end - props.task.created_at_ms) / 1000))
  const parts = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
  return parts.map((n, i) => n ? n + ['小时','分','秒'][i] : '').filter(Boolean).join(' ')
})
const steps = computed(() => [...history.value, ...(props.task.steps || [])].filter(step => {
  const run = props.task.runs.find(r => r.agent === step.agent)
  return !(step.kind === 'question' && run?.state === 'waiting_input' && step.text === run.question)
}))
const groups = computed(() => {
  const result: TaskStep[][] = []
  for (const step of steps.value) {
    const prior = result.at(-1)
    if (step.kind === 'tool' && prior?.[0].kind === 'tool' && prior[0].agent === step.agent) prior.push(step)
    else result.push([step])
  }
  return result
})
const member = (step: TaskStep) => props.task.runs.length > 1 && step.kind !== 'supplement'
  ? (props.task.runs.find(r => r.agent === step.agent)?.name || names[step.agent]) + ' · ' : ''
const summary = (r: Receipt) => {
  const query = (r.parameters as { query?: unknown } | undefined)?.query
  if (r.tool === 'tool_search') return typeof query === 'string' ? '搜索工具 · ' + query : '搜索工具'
  if (r.tool === 'team_status') return '查看队友进度'
  if (r.tool === 'ask_admin') return '向你提问'
  if (r.tool === 'admin_user_balance_adjust') return '增加用户余额'
  if (r.tool === 'admin_usage_search_users') return '查找用户'
  if (r.tool === 'admin_usage_search_api_keys') return '查找 API 密钥'
  if (r.tool === 'admin_usage_stats') return '查询用量统计'
  if (r.tool === 'admin_announcement_draft') return '保存公告草稿'
  if (r.tool === 'assistant_memory_append') return '更新共享记忆'
  return r.label || r.tool
}

let revision = 0
async function load() {
  const before = history.value[0]?.seq ?? (props.task.history_seq || 0) + 1
  if (loading.value || before <= 1) return
  loading.value = true
  problem.value = false
  const current = revision
  try {
    const page = await assistant.steps(props.task.id, before)
    if (current !== revision) return
    history.value = [...page.items, ...history.value]
    more.value = page.more
  } catch {
    if (current === revision) problem.value = true
  } finally {
    if (current === revision) loading.value = false
  }
}
// 快照给出旧步骤的最大序号，后续事件直接追加。复联替换快照时不拼接两份相同记录。
watch(() => props.task.history_seq, () => {
  revision++
  history.value = []
  more.value = loading.value = problem.value = false
  if (expanded.value) void load()
}, { immediate: true })
watch(complete, done => { if (done) expanded.value = false })
watch(expanded, open => {
  if (open && !history.value.length) void load()
})
</script>

<template>
  <div v-if="task.history_seq || steps.length || active" class="process">
    <button type="button" class="process-toggle" :aria-expanded="expanded" @click="expanded = !expanded">
      <LoadingOutlined v-if="active" />
      {{ active ? '处理过程' : '用时 ' + duration }}<RightOutlined class="chevron" />
    </button>
    <div v-if="expanded" class="steps">
      <button v-if="problem || more" class="older" type="button" :disabled="loading" @click="load">{{ problem ? '重新加载过程' : '查看更早的步骤' }}</button>
      <span v-if="loading" class="loading"><LoadingOutlined /> 正在读取过程</span>
      <template v-for="group in groups" :key="group[0].seq">
        <div v-if="group[0].kind !== 'tool'" class="line" :class="group[0].kind">
          <span v-if="member(group[0]) || stages[group[0].kind]" class="by">{{ member(group[0]) }}{{ stages[group[0].kind] }}</span>
          <ChatAnswer v-if="group[0].kind === 'note'" :text="group[0].text || ''" :writing="false" disable-links />
          <span v-else>{{ group[0].text }}</span>
        </div>
        <component :is="group.length > 1 ? 'details' : 'div'" v-else class="tool-group" :open="group.length > 1 || undefined">
          <summary v-if="group.length > 1"><CodeOutlined />{{ member(group[0]) }}已调用 {{ group.length }} 个工具 <RightOutlined class="chevron" /></summary>
          <div :class="{ nested: group.length > 1 }">
            <template v-for="step in group" :key="step.seq">
              <details v-if="step.receipt" class="tool-call">
                <summary :class="{ issue: !step.receipt.ok }">
                  <CodeOutlined />
                  <span class="tool-name">{{ group.length === 1 ? member(step) : '' }}{{ step.receipt.ok ? '已调用' : '未完成' }} {{ summary(step.receipt) }}</span>
                  <span class="timing">{{ step.receipt.duration_ms }} ms</span>
                  <RightOutlined class="chevron" />
                </summary>
                <div class="receipt">
                  <div>{{ dayjs(step.created_at_ms).format('HH:mm:ss') }} · {{ step.receipt.tool }}{{ step.receipt.automatic ? ' · 完全访问' : step.receipt.operation_id ? ' · 已审批' : '' }}</div>
                  <template v-if="step.receipt.parameters && Object.keys(step.receipt.parameters).length">
                    <strong>参数</strong><pre>{{ JSON.stringify(step.receipt.parameters, null, 2) }}</pre>
                  </template>
                  <strong>结果</strong><pre>{{ step.receipt.result == null ? '无可展示的结果' : JSON.stringify(step.receipt.result, null, 2) }}</pre>
                </div>
              </details>
            </template>
          </div>
        </component>
      </template>
    </div>
  </div>
</template>

<style scoped>
.process { color: var(--ikun-muted); font-size: 13px; line-height: 1.65; min-width: 0; }
.process-toggle, summary, .older { display: flex; align-items: center; gap: 7px; min-height: 29px; color: inherit; cursor: pointer; text-align: left; border-radius: 5px; }
.process-toggle { font-weight: 500; }
summary { list-style: none; }
summary::-webkit-details-marker { display: none; }
.process-toggle:hover, summary:hover, .older:hover { color: var(--ikun-text); }
.process-toggle:focus-visible, summary:focus-visible, .older:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
.chevron { font-size: 10px; transition: transform .16s ease; }
.process-toggle[aria-expanded=true] .chevron, details[open] > summary .chevron { transform: rotate(90deg); }
.steps { display: grid; gap: 9px; padding: 9px 0 12px; min-width: 0; grid-template-columns: minmax(0, 1fr); }
.note { color: var(--ikun-text); font-size: 14px; }
.line, .receipt { overflow-wrap: anywhere; }
.by { color: var(--ikun-muted); font-size: 12px; margin-right: 6px; }
.nested { border-left: 1px solid var(--ikun-line); margin: 3px 0 0 7px; padding-left: 15px; }
.tool-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.timing { flex: none; font-size: 12px; font-variant-numeric: tabular-nums; }
.issue { color: var(--ant-color-error, #d96554); }
.receipt { background: var(--ikun-canvas); border-radius: 8px; padding: 10px 14px; margin: 4px 0 8px; font-size: 12px; }
.receipt strong { display: block; margin-top: 8px; font-weight: 500; }
pre { margin: 2px 0 0; color: var(--ikun-text); font: 12px/1.6 ui-monospace, Consolas, monospace; max-height: 300px; overflow: auto; white-space: pre-wrap; }
@media (prefers-reduced-motion: reduce) { .chevron { transition: none; } }
</style>
