<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, InputNumber, Modal, Segmented, Spin, Tabs, TabPane } from 'ant-design-vue'
import { SettingOutlined, SaveOutlined } from '@ant-design/icons-vue'
import { assistant, members, names, type AgentConfig, type AssistantStatus, type Member } from '@/api/admin/assistant'
import { useAppStore } from '@/stores'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'
import SettingsFeatureRow from '@/views/admin/settings/SettingsFeatureRow.vue'
import AssistantSettings from './AssistantSettings.vue'
import AgentFace from './AgentFace.vue'

const app = useAppStore()
const { t } = useI18n()
const state = ref<AssistantStatus>()
const busy = ref(false)
const problem = ref('')
const open = ref(false)
const loading = ref(false)
const configError = ref('')
const active = ref<Member | 'runtime'>(members[0])
const configs = ref<Partial<Record<Member, AgentConfig>>>({})
const slots = ref(2)
const days = ref(90)

async function refresh() {
  problem.value = ''
  try {
    state.value = await assistant.status()
    if (!state.value.ready) problem.value = '助理服务暂不可用，请检查数据目录权限及是否已有其他实例在运行。'
  } catch (e) {
    problem.value = (e as Error).message
  }
}
onMounted(refresh)

async function configure() {
  if (!state.value?.ready || loading.value) return
  slots.value = state.value.slots
  days.value = state.value.retention_days ?? 90
  active.value = members[0]
  configError.value = ''
  loading.value = open.value = true
  try {
    const [a, b] = await Promise.all(members.map(assistant.config))
    configs.value = { meijiaoyang: a, zhengxiatou: b }
  } catch (e) { configError.value = (e as Error).message }
  finally { loading.value = false }
}

async function saveLimits() {
  if (busy.value || !days.value) return
  busy.value = true
  try {
    await assistant.limits(slots.value, days.value)
    await refresh()
    app.showSuccess('运行设置已保存')
  } catch (e) { app.showError((e as Error).message) }
  finally { busy.value = false }
}

async function saved(id: Member) {
  try { configs.value[id] = await assistant.config(id) }
  catch (e) { app.showError((e as Error).message) }
}

function change(on: boolean) {
  if (on) return toggle(true)
  Modal.confirm({
    title: '停用 AI 助理？',
    content: '将停止所有排队和运行中的任务，清除未发送的工单草稿并解除外部私聊绑定。已提交的操作不会撤销。助理配置和对话历史保留。',
    okText: '停用', cancelText: '取消', okType: 'danger', onOk: () => toggle(false)
  })
}

async function toggle(on: boolean) {
  if (busy.value) return
  busy.value = true
  try {
    await assistant.enabled(on)
    await refresh()
    if (problem.value || state.value?.enabled !== on) return
    app.showSuccess(on ? '已开启 AI 助理' : '已关闭 AI 助理')
  } catch (e) { app.showError((e as Error).message); await refresh() }
  finally { busy.value = false }
}
</script>

<template>
  <SettingsFeatureRow id="assistant-master" :title="t('admin.settings.workspace.aiAssistant')" :model-value="!!state?.enabled" :disabled="!state?.ready || !!problem || busy"
    description="仅管理员可用。可先设置模型、权限和预算，再开启。停用立即中止未完成任务，不撤销已提交的操作。"
    :detail="problem"
    :to="{ name: 'AdminAssistant' }" link-text="前往 AI 助理" @update:model-value="change">
    <template #actions>
      <Button v-if="problem" type="link" size="small" class="config-link" @click="refresh">重新检查</Button>
      <Button v-else type="link" size="small" class="config-link" :disabled="!state?.ready || busy" @click="configure">
        <SettingOutlined />配置助理
      </Button>
    </template>
  </SettingsFeatureRow>
  <BusinessDrawer :open="open" title="配置 AI 助理" :width="540" :busy="busy" @close="open = false">
    <Spin v-if="loading" />
    <Alert v-else-if="configError" type="warning" show-icon :message="configError">
      <template #action><Button size="small" @click="configure">重试</Button></template>
    </Alert>
    <Tabs v-else v-model:active-key="active" size="small" class="assistant-tabs">
      <TabPane v-for="id in members" :key="id">
        <template #tab>
          <span class="member-label">
            <AgentFace :id="id" :size="23" :avatar="configs[id]?.avatar" />
            <span>{{ configs[id]?.name || names[id] }}</span>
          </span>
        </template>
        <AssistantSettings :id="id" :status="state" :config="configs[id]" @refresh="refresh" @saved="saved(id)" />
      </TabPane>
      <TabPane key="runtime" tab="运行设置">
        <div class="runtime-settings">
          <div>运行方式 · {{ state?.builtin ? '内置' : '独立 Pi Worker' }}
            <p>{{ state?.builtin ? '自动使用本地存储，无需单独安装进程。' : '使用当前站点的独立存储和隔离进程。' }}两位助理共用存储，业务操作受工具白名单和审批约束。</p>
          </div>
          <div>同时执行的任务
            <Segmented v-model:value="slots" block :options="[{ label: '单任务 · 排队执行', value: 1 }, { label: '双任务 · 并行执行', value: 2, disabled: state?.max_slots === 1 }]" />
            <p>全站共享，不随登录设备增加。请在任务空闲时切换。</p>
          </div>
          <div>对话保留时间
            <InputNumber v-model:value="days" aria-label="对话保留时间" :min="1" :max="90" :precision="0" addon-after="天" />
            <p>可设置 1–90 天。到期的已结束会话和旧工单草稿会自动清理，缩短期限也会影响已有记录。</p>
          </div>
          <Button type="primary" :loading="busy" :disabled="!days" @click="saveLimits"><SaveOutlined />保存运行设置</Button>
        </div>
      </TabPane>
    </Tabs>
  </BusinessDrawer>
</template>

<style scoped>
.config-link.ant-btn, .member-label, .runtime-settings .ant-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; }
.config-link.ant-btn { height: 22px; font-size: 13px; padding: 0; border: 0; }
.config-link.ant-btn :deep(> span), .runtime-settings .ant-btn :deep(> span) { margin: 0; }
.member-label > span { max-width: 8em; overflow: hidden; text-overflow: ellipsis; }
.assistant-tabs :deep(.ant-tabs-tab) { font-size: 13px; }
.assistant-tabs :deep(.ant-tabs-tab-btn) { display: flex; align-items: center; }
.runtime-settings { display: grid; gap: 22px; font-size: 13px; }
.runtime-settings > div { display: grid; gap: 8px; }
.runtime-settings p { margin: 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.65; }
</style>
