<script setup lang="ts">
import { computed, reactive } from 'vue'
import { Button, Input } from 'ant-design-vue'
import { CheckCircleOutlined, LoadingOutlined, StopOutlined, FileSearchOutlined, ExclamationCircleOutlined } from '@ant-design/icons-vue'
import dayjs from 'dayjs'
import { imPlatforms, isVisual, names, type Task, type Run, type Member, type Message } from '@/api/admin/assistant'
import AgentFace from './AgentFace.vue'
import TicketVisualPreview from './TicketVisualPreview.vue'

const props = defineProps<{ task: Task; messages: Message[]; busy: string; reading: ReadonlySet<string>; enabled: boolean }>()
defineEmits<{
  stop: [id?: Member]
  resume: [run: Run, text: string]
  decide: [run: Run, approve: boolean, evidence?: string]
  inspect: []
}>()
const answers = reactive<Record<string, string>>({})
const evidence = reactive<Record<string, string>>({})
const reviewTool = 'admin_payment_easypay_first_recharge_review'
const previewReady = reactive<Record<string, boolean>>({})
function setPreviewReady(id: string, loaded: boolean) {
  if (loaded) previewReady[id] = true
  else delete previewReady[id]
}
const fieldNames: Record<string, string> = {
  vendor: '厂商', description_zh: '中文简介', description_en: '英文简介', capabilities: '能力',
  tags_zh: '中文标签', tags_en: '英文标签', context_window: '上下文', max_output_tokens: '最大输出',
  catalog_endpoints: '参考协议', mode: '模型类型', provider: '提供商', source: '价格来源',
  input_price: '输入', output_price: '输出', image_price: '图片单价', image_input_price: '图片输入',
  image_output_price: '图片输出', image_cache_read_price: '图片缓存读取', cache_storage_price: '缓存存储',
  cache_write_price: '缓存写入', cache_read_price: '缓存读取', cache_write_1h_price: '1 小时缓存写入',
  cache_write_12h_price: '12 小时缓存写入', fast_multiplier: '快速档倍率', threshold: '长上下文阈值',
  long_input_multiplier: '长输入倍率', long_output_multiplier: '长输出倍率', priority_input_price: '优先输入',
  priority_output_price: '优先输出', priority_read_price: '优先缓存读取', priority_write_price: '优先缓存写入',
  enabled: '启用活动', pay_percent: '首充实付比例', first_rebate_percent: '首充返利', repeat_rebate_percent: '续充返利',
  max_discount_usd: '最高优惠（美元）', all_inviters: '全部邀请人', inviter_ids: '邀请人编号',
  aff_first_rebate_percent: '专属首充返利', aff_repeat_rebate_percent: '专属续充返利',
  rebate_rate: '返利比例', freeze_hours: '冻结小时数', duration_days: '有效天数', per_invitee_cap: '每人封顶',
  admin_recharge: '管理员充值参与返利', promotion_template: '推广文案'
}
type ChangedField = { field: string; before: unknown; after: unknown }
function formatField(key: string, value: unknown): string {
  if (value == null || value === '') return '未设置'
  if (typeof value === 'boolean') return value ? '是' : '否'
  if (Array.isArray(value)) return value.join('、') || '无'
  if (key === 'source') return ({ catalog: '目录价', manual: '手动价', missing: '无基价' } as Record<string, string>)[String(value)] || String(value)
  if (key.endsWith('_percent') || key === 'rebate_rate') return String(value) + '%'
  return String(value)
}
const running = ['running', 'queued', 'executing']
const stoppable = ['queued', 'running', 'waiting_input', 'paused_auth', 'waiting_approval']
const labels: Record<string, string> = {
  report: '正在核对监控证据', queued: '排队中', preparing: '准备中', thinking: '思考中', checking: '查询中 · 正在核对业务数据', searching: '正在查找合适的工具',
  receipts: '查询中 · 核对各币种实收', usage: '查询中 · 核对请求与扣费', running: '运行中', waiting_input: '需要补充',
  paused_auth: '等待恢复授权', executing: '正在校验并提交', waiting_approval: '待确认', stopped: '已停止', failed: '未完成',
  review_required: '待核实', completed: '已完成'
}
const adminMessages = computed(() => props.messages.filter(m => !m.agent))
function changes(run: Run) {
  return run.approval?.preview['调价'] as { user_id: number; percent: number; base: string; changes: {group_name: string; group_id: number; public: string; current: string; after: number}[] } | undefined
}
</script>

<template>
  <article class="turn">
    <div v-if="adminMessages.length" class="user-text">{{ adminMessages[0].text }}</div>
    <div class="task">
      <header class="meta">
        <time>{{ dayjs(task.created_at_ms).format('MM-DD HH:mm') }}</time>
        <Button v-if="task.runs.filter(r => stoppable.includes(r.state)).length > 1" type="text" size="small" :disabled="!!busy" @click="$emit('stop')"><StopOutlined />停止全部</Button>
        <span v-if="task.platform">{{ imPlatforms[task.platform] }} · {{ task.id.slice(0, 8) }}</span>
        <template v-if="task.report">
          <strong>主动汇报</strong>
          <RouterLink :to="{ path:'/admin/ops', query:{ incident: task.report.incident_id } }">事件详情 · v{{ task.report.revision }}</RouterLink>
          <RouterLink v-if="task.report.account_id" :to="{ name:'AdminUsage', query:{ account_id:task.report.account_id, tab:'errors', error_phase:'account_upstream' }, hash:'#usage-records' }">上游错误</RouterLink>
        </template>
        <Button v-else type="text" size="small" @click="$emit('inspect')"><FileSearchOutlined />执行详情</Button>
      </header>
      <section v-for="run in task.runs" :key="run.agent" :class="{ live: running.includes(run.state) }">
        <AgentFace :id="run.agent" :avatar="run.avatar" :active="run.state === 'running'" />
        <div class="run">
          <div class="meta">
            <strong>{{ run.name || names[run.agent] }}</strong>
            <span class="stage" :class="run.state" role="status">
              <LoadingOutlined v-if="running.includes(run.state)" />
              <CheckCircleOutlined v-else-if="run.state === 'completed'" />
              <ExclamationCircleOutlined v-else-if="run.state !== 'stopped'" />
              {{ isVisual(run) && run.state === 'executing' ? run.detail : labels[run.phase] || labels[run.state] || run.state }}
            </span>
            <Button v-if="!task.report && (stoppable.includes(run.state) || (isVisual(run) && run.state === 'executing'))" class="stop" type="text" size="small" :disabled="!!busy" @click="$emit('stop', run.agent)">停止</Button>
          </div>
          <div v-if="run.detail && !['waiting_input','waiting_approval','executing'].includes(run.state)" class="detail">{{ run.detail }}</div>
          <template v-for="m in messages.slice(1)" :key="m.pos">
            <p v-if="m.agent === run.agent" class="prose">{{ m.text }}</p>
            <p v-else-if="!m.agent && messages[messages.indexOf(m)-1]?.agent === run.agent" class="prose supplement">补充：{{ m.text }}</p>
          </template>
          <p v-if="run.draft" class="prose">{{ run.draft }}</p>
          <div v-if="run.state === 'waiting_input'" class="action">
            <Input v-model:value="answers[run.agent]" :maxlength="2000" placeholder="补充信息后继续…" @press-enter="answers[run.agent]?.trim() && $emit('resume', run, answers[run.agent])" />
            <Button type="primary" :disabled="!!busy || !answers[run.agent]?.trim()" @click="$emit('resume', run, answers[run.agent])">继续</Button>
          </div>
          <Button v-if="run.state === 'paused_auth'" :disabled="!!busy || !enabled" @click="$emit('resume', run, '')">用当前登录恢复</Button>
          <div v-if="run.approval" class="review">
            <strong>{{ run.approval.title }}</strong>
            <TicketVisualPreview v-if="isVisual(run) && run.state === 'waiting_approval'" :key="run.approval.id"
              :approval="run.approval" @ready="setPreviewReady" />
            <template v-if="changes(run)">
              <p>下游 #{{ changes(run)?.user_id }} · 按{{ changes(run)?.base === 'public' ? '公开' : '当前' }}倍率 × {{ changes(run)?.percent }}%</p>
              <div v-for="rate in changes(run)?.changes" :key="rate.group_id" class="rate">
                <span>{{ rate.group_name }} #{{ rate.group_id }} · 公开 {{ Number(rate.public) }}</span>
                <b>{{ Number(rate.current) }} → {{ rate.after }}</b>
              </div>
            </template>
            <template v-else>
              <div v-for="(value, key) in run.approval.preview" :key="key" class="field">
                <template v-if="key === '变更' && Array.isArray(value)">
                  <div v-for="item in value as ChangedField[]" :key="item.field" class="delta">
                    <small>{{ fieldNames[item.field] || item.field }}</small>
                    <span>{{ formatField(item.field, item.before) }}</span>
                    <span aria-label="改为">→</span>
                    <strong>{{ formatField(item.field, item.after) }}</strong>
                  </div>
                </template>
                <template v-else>
                  <small>{{ key }}</small>
                  <p class="prose">{{ typeof value === 'object' ? JSON.stringify(value, null, 2) : value }}</p>
                </template>
              </div>
            </template>
            <label v-if="run.state === 'waiting_approval' && run.approval.tool === reviewTool" class="evidence">
              商户核对说明
              <Input v-model:value="evidence[run.approval.id]" :maxlength="240" :disabled="!!busy"
                placeholder="在商户后台核实单号和金额后填写（6–240 字，不含密钥）" />
            </label>
            <time>{{ run.approval.step_up ? '需要二次验证 · ' : '' }}{{ dayjs(run.approval.expires_at_ms).format('HH:mm:ss') }} 前有效</time>
            <div v-if="run.state === 'waiting_approval'" class="action">
              <Button :disabled="!!busy || !enabled || reading.has(run.approval.id)" @click="$emit('decide', run, false)">驳回</Button>
              <Button type="primary" :loading="busy === run.approval.id || reading.has(run.approval.id)"
                :disabled="!!busy || !enabled || reading.has(run.approval.id) || (isVisual(run) && !previewReady[run.approval.id]) || (run.approval.tool === reviewTool && (evidence[run.approval.id]?.trim().length || 0) < 6)"
                @click="$emit('decide', run, true, evidence[run.approval.id]?.trim())">{{ isVisual(run) ? '确认发送此图' : '确认执行' }}</Button>
            </div>
          </div>
        </div>
      </section>
    </div>
  </article>
</template>

<style scoped>
.turn { display: grid; gap: 18px; margin-block: 20px 34px; min-width: 0; }
.user-text { justify-self: end; max-width: 85%; border-radius: 15px 15px 4px 15px; background: color-mix(in srgb, var(--ikun-accent) 9%, var(--ikun-panel)); padding: 11px 16px; }
.task { border: 1px solid var(--ikun-line); border-radius: 14px; padding: 10px 16px 4px; min-width: 0; }
.meta, .action, .stage, .rate { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.meta, .detail, time, small { color: var(--ikun-muted); font-size: 12px; }
.meta time, .rate span { margin-right: auto; }
.meta strong { color: var(--ikun-text); font-size: 14px; }
.stage { gap: 4px; }
.running,.executing { color: var(--ikun-accent); }
.completed { color: #369570; }
.waiting_approval,.waiting_input,.review_required { color: #c58323; }
.stop { margin-left:auto; }
section { position: relative; display: flex; gap: 12px; padding-block: 14px; }
section + section { border-top: 1px solid var(--ikun-line); }
.run { min-width: 0; flex: 1; }
.prose,.user-text { white-space: pre-wrap; overflow-wrap: anywhere; line-height: 1.75; font-size: 14px; }
.prose, .detail { margin: 6px 0 0; }
.supplement { color: var(--ikun-accent); }
.action { margin-top: 12px; justify-content: flex-end; }
.action .ant-input { flex: 1; }
.review { background: var(--ikun-canvas); padding: 14px; margin-top: 10px; border-radius: 10px; }
.review .field,.rate { margin: 10px 0; }
.delta { display: grid; grid-template-columns: minmax(75px, 1fr) minmax(0, 2fr) auto minmax(0, 2fr); align-items: baseline; gap: 8px; padding: 6px 0; overflow-wrap: anywhere; font-size: 13px; font-variant-numeric: tabular-nums; }
.delta span { color: var(--ikun-muted); white-space: pre-wrap; }
.delta strong { white-space: pre-wrap; font-weight: 600; }
.evidence { display: grid; gap: 5px; margin: 10px 0; font-size: 13px; }
@media (max-width: 600px) {
  .delta { grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); }
  .delta small { grid-column: 1 / -1; }
}
.review p { font-size: 13px; margin: 4px 0; }
@media (max-width: 600px) {
  .task { padding-inline: 10px; }
  section { gap: 8px; }
  .review, .action { margin-left: -44px; }
  .review .action { margin-left: 0; }
}
</style>
