<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Alert, Button, Input, Segmented, Spin, Switch, Tabs } from 'ant-design-vue'
import { CheckCircleFilled, SaveOutlined } from '@ant-design/icons-vue'
import { assistant, members, type TicketSeatSettings } from '@/api/admin/assistant'
import { useAppStore } from '@/stores/app'
import AgentFace from '@/components/admin/assistant/AgentFace.vue'
import TicketKnowledge from './TicketKnowledge.vue'
import BusinessDrawer from '@/components/admin/business/BusinessDrawer.vue'

const emit = defineEmits<{ close: []; saved: [] }>()
const app = useAppStore()
const tab = ref('seat')
const loading = ref(false)
const saving = ref(false)
const problem = ref('')
const seat = ref<TicketSeatSettings>()
const avatars = ref<Record<string, string | undefined>>({})
const current = computed(() => seat.value?.profiles[seat.value.agent_id])
const blocked = computed(() => !seat.value?.runtime_ready || !current.value?.ready)
const identities = [{ value: 'team', label: '站点 Logo' }, { value: 'account', label: '管理员头像' }]

async function load() {
  loading.value = true
  problem.value = ''
  try {
    const settings = await assistant.supportSettings()
    seat.value = settings
    if (settings.runtime_ready) {
      await Promise.all(members.map(async id => {
        if (settings.profiles[id].ready) avatars.value[id] = (await assistant.config(id)).avatar
      }))
    }
  } catch (e) {
    problem.value = (e as Error).message || '暂时无法读取坐席，请刷新后重试。'
  } finally { loading.value = false }
}
onMounted(load)
watch(() => seat.value?.enabled, enabled => {
  if (seat.value && !enabled) seat.value.auto_reply_enabled = false
})
async function save() {
  if (!seat.value || saving.value || loading.value) return
  saving.value = true
  problem.value = ''
  try {
    await assistant.saveSupportSettings({ ...seat.value, team_name: seat.value.team_name.trim() || '支持团队' })
    app.showSuccess('工单坐席设置已保存')
    emit('saved')
  } catch (e) {
    problem.value = (e as Error).message || '设置尚未保存，请核对后再试。'
  } finally { saving.value = false }
}
</script>

<template>
  <BusinessDrawer open title="工单 AI 坐席" :width="560" :busy="saving" @close="emit('close')">
    <Tabs v-model:active-key="tab" class="seat-tabs">
      <Tabs.TabPane key="seat" tab="坐席设置">
        <Spin :spinning="loading">
          <div v-if="seat" class="seat-form">
            <div class="setting">
              <div><strong>AI 接待</strong><p>查价、接入和用量查询有内置指引。识图、匹配知识和起草回复会使用所选模型的额度。</p></div>
              <Switch v-model:checked="seat.enabled" aria-label="AI 接待" :disabled="saving || (!seat.enabled && blocked)" />
            </div>
            <div class="people" role="group" aria-label="选择接待坐席">
              <button v-for="id in members" :key="id" type="button" :aria-pressed="seat.agent_id === id"
                :disabled="saving" @click="seat.agent_id = id">
                <AgentFace :id="id" :size="40" :avatar="avatars[id]" />
                <span>
                  <strong>{{ seat.profiles[id].name }}</strong>
                  <small v-if="seat.runtime_ready">{{ seat.profiles[id].ready ? '可接待' : '暂不可用' }}</small>
                </span>
                <CheckCircleFilled v-if="seat.agent_id === id" />
              </button>
            </div>
            <Alert v-if="blocked || seat.other_owner" type="info" show-icon>
              <template #message>
                <template v-if="!seat.runtime_ready">AI 助理尚未就绪，可先整理知识库。</template>
                <template v-else-if="!current?.ready">请确认该助理已恢复工作，并配置可用模型。</template>
                <template v-else>当前由 {{ seat.assigned.name }} 接待。保存后将改用你名下的模型和预算。</template>
                <RouterLink to="/admin/ai-assistant">前往 AI 助理</RouterLink>
              </template>
            </Alert>
            <div class="setting">
              <div>
                <strong>自动答复常见问题</strong>
                <p>坐席可理解口语问法，组合已获准的答复和站内指引。关闭后只生成草稿。账务争议和账号安全问题由人工处理。</p>
              </div>
              <Switch v-model:checked="seat.auto_reply_enabled" aria-label="自动答复常见问题" :disabled="!seat.enabled || saving || blocked" />
            </div>
            <div class="human">
              <strong>人工回复署名</strong>
              <Segmented v-model:value="seat.admin_identity_mode" block :options="identities" />
              <label v-if="seat.admin_identity_mode === 'team'">客服名称
                <Input v-model:value="seat.team_name" :maxlength="96" placeholder="支持团队" />
              </label>
              <p v-else>使用回复人的账号名和站内头像，未上传时显示客服图标。</p>
            </div>
          </div>
          <div v-if="problem" class="notice">
            <Alert type="warning" show-icon :message="problem" />
            <Button @click="load">重新读取</Button>
          </div>
        </Spin>
      </Tabs.TabPane>
      <Tabs.TabPane key="knowledge" tab="知识库">
        <TicketKnowledge />
      </Tabs.TabPane>
    </Tabs>
    <template v-if="tab === 'seat'" #footer>
      <div class="buttons">
        <Button :disabled="saving" @click="emit('close')">取消</Button>
        <Button type="primary" :loading="saving" :disabled="loading || !seat || (seat?.admin_identity_mode === 'team' && !seat.team_name.trim()) || (seat?.enabled && blocked)" @click="save">
          <template #icon><SaveOutlined /></template>保存设置
        </Button>
      </div>
    </template>
  </BusinessDrawer>
</template>

<style scoped>
.seat-tabs { margin-block-start: -16px; color: var(--ikun-text); font-family: var(--ikun-font-ui); }
.seat-form, .human, .notice, label { display: grid; gap: 12px; min-width: 0; font-size: 13px; }
.seat-form { padding-block: 6px; }
.setting, .buttons, .people button { display: flex; align-items: center; gap: 12px; }
.setting { justify-content: space-between; }
.setting :deep(.ant-switch) { flex-shrink: 0; }
.setting + .people { margin-top: 2px; }
.setting:not(:first-child), .human { margin-top: 7px; padding-top: 18px; border-top: 1px solid var(--ikun-line); }
.seat-form strong { font-size: 14px; font-weight: 550; }
.seat-form p, .seat-form small { margin: 4px 0 0; color: var(--ikun-muted); font-size: 12px; line-height: 1.65; }
.seat-form a { margin-inline-start: 4px; color: var(--ikun-accent); white-space: nowrap; }
.people { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.people button { padding: 12px; text-align: left; border-radius: var(--ikun-radius); border: 1px solid var(--ikun-line); color: inherit; background: var(--ikun-panel); cursor: pointer; transition: background-color .18s, border-color .18s; }
.people button:hover { background: var(--ikun-nav-hover); }
.people button[aria-pressed=true] { border-color: var(--ikun-accent); background: color-mix(in srgb, var(--ikun-accent) 6%, var(--ikun-panel)); }
.people button > span:not(.anticon) { display: grid; min-width: 0; flex: 1; overflow-wrap: anywhere; }
.people .anticon { margin-inline-start: auto; color: var(--ikun-accent); }
label { gap: 6px; }
.notice { margin-top: 12px; }
.buttons { justify-content: flex-end; gap: 8px; padding: 4px 0; }
.seat-form .people > button { min-width: 0; }
.seat-form .people > button:focus-visible { outline: 2px solid var(--ikun-accent); outline-offset: 2px; }
@media(max-width: 450px) { .people { grid-template-columns: 1fr; } .people button { padding: 8px 12px; } }
</style>
