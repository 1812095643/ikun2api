<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Button, Input, InputNumber, Select, Textarea, Popconfirm, Alert, Segmented } from 'ant-design-vue'
import { CameraOutlined, SaveOutlined } from '@ant-design/icons-vue'
import { assistant, names, type Member, type KeyChoice, type AgentConfig, type AssistantStatus } from '@/api/admin/assistant'
import { useAppStore } from '@/stores'
import AgentFace from './AgentFace.vue'

const props = defineProps<{ id: Member; config?: AgentConfig; status?: AssistantStatus }>()
const emit = defineEmits<{ refresh: []; saved: [] }>()
const app = useAppStore()
const draft = reactive<AgentConfig>({
  limits_version: 1,
  key_id: 0, group_id: 0, name: names[props.id], personality: '', address: '老板', model: '',
  context_tokens: 0, output_tokens: 0, max_steps: 0, timeout_seconds: 0, daily_tokens: 0, monthly_tokens: 0, permission: 'read'
})
if (props.config?.key_id) {
  Object.assign(draft, props.config)
  draft.name ||= names[props.id]
  draft.permission ||= 'read'
  if (!props.config.daily_tokens && !props.config.monthly_tokens) {
    draft.daily_tokens = 0
    draft.monthly_tokens = 0
  }
}
const keys = ref<KeyChoice[]>([])
const models = ref<import('@/api/admin/assistant').AssistantModel[]>([])
const modelsLoading = ref(false)
const page = ref(0)
const more = ref(false)
const busy = ref(false)
const imageFile = ref<HTMLInputElement>()
const problem = ref('')
const choices = computed(() => keys.value.map(k => ({ label: k.group + ' · ' + (k.name || 'Key #' + k.id), value: k.id })))
const selectedModel = computed(() => models.value.find(m => m.name === draft.model))
async function loadKeys() {
  try {
    const data = await assistant.choices(page.value + 1)
    keys.value.push(...data.items)
    more.value = data.more
    page.value++
  } catch (e) { problem.value = (e as Error).message }
}
function chooseModel(name: string) {
  draft.model = name
  const model = models.value.find(item => item.name === name)
  draft.context_tokens = model?.context_window || 0
  draft.output_tokens = model?.max_output_tokens ? Math.min(model.max_output_tokens, model.context_window || model.max_output_tokens) : 0
}
async function chooseKey(id: number, preserveConfig = false) {
  const previousModel = draft.model
  draft.key_id = id
  draft.model = ''
  models.value = []
  if (!id) return
  modelsLoading.value = true
  try {
    models.value = await assistant.models(id)
    const next = models.value.find(model => model.name === previousModel) || models.value[0]
    if (preserveConfig && next?.name === previousModel) draft.model = next.name
    else chooseModel(next?.name || '')
  } catch (e) { problem.value = (e as Error).message }
  finally { modelsLoading.value = false }
}
onMounted(async () => {
  if (!props.status?.ready) return
  await loadKeys()
  if (draft.key_id) await chooseKey(draft.key_id, true)
})
async function save() {
  if (busy.value || modelsLoading.value) return
  const key = keys.value.find(k => k.id === draft.key_id)
  if (key) draft.group_id = key.group_id
  if (!draft.name.trim() || !draft.key_id || !draft.model.trim()) {
    problem.value = '请填写名字、选择自己的 Key 并填写模型。'
    return
  }
  if (draft.output_tokens > 0 && draft.context_tokens > 0 && draft.output_tokens > draft.context_tokens || draft.daily_tokens > 0 && draft.monthly_tokens > 0 && draft.monthly_tokens < draft.daily_tokens) {
    problem.value = '输出上限不能超过上下文长度，月预算不能小于已设置的日预算。'
    return
  }
  busy.value = true
  try {
    problem.value = ''
    await assistant.save(props.id, { ...draft, model: draft.model.trim(), name: draft.name.trim() })
    app.showSuccess('助理设置已保存')
    emit('saved')
  } catch (e) { problem.value = (e as Error).message }
  finally { busy.value = false }
}
async function upload() {
  const input = imageFile.value
  const file = input?.files?.[0]
  if (!input || !file) return
  input.value = ''
  if (file.size > 2 * 1024 * 1024 || !['image/png', 'image/jpeg'].includes(file.type)) {
    problem.value = '请使用 2 MB 以内的 PNG 或 JPG 图片。'
    return
  }
  busy.value = true
  try {
    const pic = await createImageBitmap(file)
    const size = Math.min(pic.width, pic.height)
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 192
    canvas.getContext('2d')!.drawImage(pic, (pic.width - size) / 2, (pic.height - size) / 2, size, size, 0, 0, 192, 192)
    pic.close()
    const blob = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.92))
    if (blob) draft.avatar = await assistant.upload(blob)
  } catch { problem.value = '头像未保存，请检查图片格式或存储空间。' }
  finally { busy.value = false }
}
async function pause() {
  busy.value = true
  try { await assistant.control(props.id, !props.status?.paused?.[props.id]); emit('refresh') }
  catch (e) { problem.value = (e as Error).message }
  finally { busy.value = false }
}
const limits: [keyof Pick<AgentConfig, 'context_tokens' | 'output_tokens' | 'max_steps' | 'timeout_seconds' | 'daily_tokens' | 'monthly_tokens'>, string][] = [
  ['context_tokens', '上下文长度'], ['output_tokens', '单轮输出上限'],
  ['max_steps', '工具调用次数'], ['timeout_seconds', '活跃时限（秒）'],
  ['daily_tokens', '日预算 · Token'], ['monthly_tokens', '月预算 · Token']
]
function limitMax(field: keyof AgentConfig): number | undefined {
  if (field === 'context_tokens') return selectedModel.value?.context_window || undefined
  if (field === 'output_tokens') return selectedModel.value?.max_output_tokens || undefined
  return undefined
}
</script>

<template>
  <div class="agent-form">
    <div class="identity">
      <AgentFace :id="id" :avatar="draft.avatar" :size="56" />
      <input ref="imageFile" hidden type="file" accept="image/png,image/jpeg" @change="upload" />
      <Button :disabled="!status?.ready || busy" @click="imageFile?.click()"><CameraOutlined />更换头像</Button>
      <Button v-if="draft.avatar" type="text" @click="draft.avatar = ''">恢复原图</Button>
      <Popconfirm v-if="status?.enabled" :title="status.paused?.[id] ? '恢复接收新任务？' : '暂停将停止这位助理所有未完成的任务，已执行的操作不回退。'" ok-text="确定" cancel-text="取消" @confirm="pause">
        <Button class="pause" type="text">{{ status.paused?.[id] ? '恢复工作' : '暂停工作' }}</Button>
      </Popconfirm>
    </div>
    <div class="pairs">
      <label>助理名字<Input v-model:value="draft.name" :maxlength="24" /></label>
      <label>怎么称呼我<Input v-model:value="draft.address" :maxlength="24" placeholder="老板、站长…" /></label>
    </div>
    <label>性格与语气<Textarea v-model:value="draft.personality" :auto-size="{ minRows: 2, maxRows: 6 }" :maxlength="500" placeholder="例如：先给结论，再列出核对依据。" /></label>
    <label>工具权限
      <Segmented v-model:value="draft.permission" block :options="[{ label: '仅对话', value: 'chat' }, { label: '只读查询', value: 'read' }, { label: '审批执行', value: 'confirm' }, { label: '完全访问', value: 'full' }]" />
      <small v-if="draft.permission === 'full'" class="full-hint">站内敏感查询、识图和普通白名单写入将直接执行，包括发布公告和调整专属倍率。余额加款、调价等高风险操作仍需二次验证，不改变外部接入权限。</small>
      <small v-else>{{ draft.permission === 'chat' ? '不读取管理数据。' : draft.permission === 'confirm' ? '敏感查询和写入需逐次确认。' : '只允许查询，敏感查询需确认。' }}</small>
    </label>
    <label>站内分组与个人 Key
      <Select :value="draft.key_id || undefined" show-search option-filter-prop="label" placeholder="选择已绑定分组的个人 Key" :options="choices" :loading="modelsLoading" @change="v => chooseKey(Number(v))" />
      <Button v-if="more" size="small" @click="loadKeys">加载更多</Button>
      <small v-else-if="!choices.length && status?.ready">还没有可用的个人 Key？<RouterLink to="/keys">前往创建</RouterLink></small>
    </label>
    <label>模型
      <Select :value="draft.model || undefined" show-search option-filter-prop="label" placeholder="选择该分组可用的模型" :options="models.map(model => ({ value: model.name, label: model.name }))" :loading="modelsLoading" :disabled="!draft.key_id || !models.length" @change="v => chooseModel(String(v))" />
      <small v-if="!modelsLoading && !models.length">该 Key 所属分组暂无可用模型列表，请先检查分组与上游账号配置。</small>
    </label>
    <div class="pairs">
      <label v-for="[field, title] in limits" :key="field">{{ title }}
        <InputNumber v-model:value="draft[field]" :min="0" :max="limitMax(field)" :precision="0" style="width: 100%" />
        <small v-if="field === 'context_tokens' || field === 'output_tokens'">0 自动采用模型元数据上限</small>
        <small v-else-if="field === 'max_steps' || field === 'timeout_seconds'">0 不限</small>
        <small v-else>0 不限</small>
      </label>
    </div>
    <small>预算为模型调用预留的 Token 上限。修改模型或设置后，未完成任务需重新核对授权。</small>
    <Alert v-if="problem || !status?.ready" type="warning" show-icon :message="problem || '助理服务暂不可用，请在系统设置中重新检查。'" />
    <Popconfirm v-if="draft.permission === 'full' && config?.permission !== 'full'" title="允许该助理直接执行站内白名单操作？" ok-text="开启并保存" cancel-text="取消" @confirm="save">
      <Button type="primary" :disabled="!status?.ready" :loading="busy"><SaveOutlined />保存设置</Button>
    </Popconfirm>
    <Button v-else type="primary" :disabled="!status?.ready" :loading="busy" @click="save"><SaveOutlined />保存设置</Button>
  </div>
</template>

<style scoped>
.agent-form, .agent-form label { display: grid; min-width: 0; gap: 12px; }
.agent-form label { gap: 6px; font-size: 13px; }
.pairs { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.identity { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.pause { margin-left: auto; }
.agent-form small { font-size: 12px; opacity: .7; }
.agent-form .full-hint { opacity: 1; color: var(--ikun-text); line-height: 1.65; }
.agent-form :deep(.ant-btn) { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.agent-form :deep(.ant-btn > span) { margin: 0; }
.agent-form :deep(.ant-select) { min-width: 0; }
.agent-form :deep(.ant-segmented-item-label) { padding-inline: 5px; font-size: 13px; }
@media (max-width: 400px) {
  .agent-form :deep(.ant-segmented-group) { display: grid; grid-template-columns: repeat(2, 1fr); }
  .pairs { gap: 8px; }
  .agent-form label { font-size: 12px; }
}
</style>
