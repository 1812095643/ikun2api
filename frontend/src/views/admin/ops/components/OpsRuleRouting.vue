<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Checkbox, InputNumber, Select, Switch } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { assistant, members, names, type Conversation } from '@/api/admin/assistant'
import type { MonitorConfig, MonitorRule, RuleSettings } from '@/api/admin/opsMonitor'
import type { NotificationChannel, NotificationTarget } from '@/api/admin/notifications'

const props = defineProps<{ config: MonitorConfig; rules: MonitorRule[]; channels: NotificationChannel[]; targets: NotificationTarget[] }>()
const { t } = useI18n()
const options = [
  { value: 'normal', label: '普通告警' }, { value: 'agent', label: '助理汇报' },
  { value: 'both', label: '普通告警 + 助理汇报' }, { value: 'off', label: '关闭通知' },
]
const agents = ref(members.map(value => ({ value, label: names[value] as string })))
const rooms = ref<Conversation[]>([])
const available = ref(false)
const routes = computed(() => props.rules.map(rule => ({ rule, setting: props.config.rules[rule.id] })))
const recipients = computed(() => props.targets.flatMap(target => {
  const c = props.channels.find(item => item.id === target.channel_id)
  return c?.enabled && target.enabled && c.settings.allow_reports === 'true'
    ? [{ value: target.id, label: c.name + ' · ' + target.name }] : []
}))
function setMode(setting: RuleSettings, mode: NonNullable<RuleSettings['mode']>) {
  setting.mode = mode
  // 原来的“仅记录”继续由旧规则负责；只有选定发送方式才由增强监控接管。
  if (mode !== 'off') setting.notification_owner = 'monitor'
  if (mode === 'agent' || mode === 'both') {
    setting.report ??= { agent: members[0], target_ids: [], escalation: false, recovery: false, repeat_minutes: 0 }
  } else delete setting.report
}
onMounted(async () => {
  try {
    const status = await assistant.status()
    if (!status.ready) return
    available.value = status.enabled && !status.paused?.all && !status.paused?.reports
    rooms.value = await assistant.list()
    await Promise.all(agents.value.map(async item => { item.label = (await assistant.config(item.value))?.name || item.label }))
  } catch { /* 助理不可用不能影响普通告警的配置 */ }
})
</script>
<template>
  <div class="rule-routing">
    <div class="section-heading">
      <strong>事件与告警方式</strong>
      <RouterLink to="/admin/settings?tab=email&section=channels">管理通知渠道 ↗</RouterLink>
    </div>
    <p v-if="config.shadow" class="!text-amber-600">当前全局仅记录，不发送普通告警或助理汇报。</p>
    <p>普通告警按发送规则投递。关闭通知仍记录事件，不修改独立的原有告警规则。</p>
    <template v-for="{ rule, setting } in routes" :key="rule.id">
      <div v-if="setting" class="rule-line">
        <div class="line-header">
          <Switch v-model:checked="setting.enabled" :aria-label="rule.title" />
          <span><small>{{ rule.id }}</small>{{ t('admin.ops.enhanced.rules.' + rule.id) }}</span>
          <span v-if="['L02','Q04'].includes(rule.id)" class="record">仅记录</span>
          <Select v-else :aria-label="rule.title + '告警方式'" :options="options"
            :value="setting.notification_owner === 'legacy' ? 'off' : setting.mode || 'normal'"
            @update:value="setMode(setting, $event as NonNullable<RuleSettings['mode']>)" />
        </div>
        <div v-if="rule.id === 'U04' && setting.enabled" class="parameters">
          <label>窗口（分钟）<InputNumber v-model:value="setting.window_minutes" :min="1" :max="10" :precision="0" /></label>
          <label>最少请求数<InputNumber v-model:value="setting.min_requests" :min="1" :max="10000" :precision="0" /></label>
          <label>错误率（%）<InputNumber v-model:value="setting.error_percent" :min="1" :max="100" :precision="0" /></label>
          <label>持续（分钟）<InputNumber v-model:value="setting.hold_minutes" :min="0" :max="(setting.window_minutes || 1) - 1" :precision="0" /></label>
          <p>按账号、请求去重，每分钟检查完整窗口。持续设为 0 时，首次达到阈值即触发。</p>
        </div>
        <div v-if="setting.report && ['agent','both'].includes(setting.mode || '')" class="report-options">
          <div class="parameters">
            <label>汇报人<Select v-model:value="setting.report.agent" :options="agents" /></label>
            <label>站内群聊<Select v-model:value="setting.report.room" allow-clear placeholder="选择我的群聊"
              :options="rooms.map(c => ({ label: c.title, value: c.id }))" /></label>
            <label>外部接收对象<Select v-model:value="setting.report.target_ids" mode="multiple" placeholder="选择已授权对象" :options="recipients" /></label>
          </div>
          <p v-if="available && !rooms.length">还没有可选群聊，先去 <RouterLink to="/admin/ai-assistant">AI 助理</RouterLink> 新建会话。</p>
          <p v-if="!available">当前不会生成汇报，请先在 <RouterLink to="/admin/ai-assistant">AI 助理</RouterLink> 启用或恢复助理。普通告警不受影响。</p>
          <p v-if="!setting.report.target_ids?.length && !setting.report.room">请至少选择一个站内群聊或外部接收对象。外发需先在通知渠道允许助理汇报。</p>
          <div class="triggers">
            <Checkbox checked disabled>首次确认</Checkbox>
            <Checkbox v-model:checked="setting.report.escalation">级别升级</Checkbox>
            <Checkbox v-model:checked="setting.report.recovery">恢复</Checkbox>
            <Checkbox :checked="!!setting.report.repeat_minutes" @change="setting.report.repeat_minutes = $event.target.checked ? 30 : 0">持续提醒</Checkbox>
            <label v-if="setting.report.repeat_minutes" class="repeat">每<InputNumber v-model:value="setting.report.repeat_minutes" :min="5" :max="1440" :precision="0" />分钟</label>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
<style scoped>
.rule-routing { container-type:inline-size; font-size:14px }
.section-heading,.triggers { display:flex; align-items:center; gap:10px; flex-wrap:wrap }
.section-heading { justify-content:space-between; margin-top:8px }
.rule-routing p, small, .record { color:var(--ikun-muted); font-size:13px }
.rule-routing p { margin:5px 0 8px; line-height:1.55 }
.rule-routing a { color:var(--ikun-accent) }
.rule-line { border-top:1px solid var(--ikun-line,rgba(128,128,128,.18)); padding:10px 0 }
.line-header { display:grid; grid-template-columns:auto minmax(0,1fr) 196px; align-items:center; gap:12px }
small { display:inline-block; font-variant-numeric:tabular-nums; min-width:40px }
.record { text-align:right; padding-right:12px }
.report-options,.parameters { margin:10px 0 }
.parameters { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:10px }
.parameters p { grid-column:1/-1; margin:0 }
.report-options .parameters { grid-template-columns:1fr 1.4fr 1.7fr }
.parameters label { display:grid; gap:5px; font-size:13px; min-width:0 }
.parameters :deep(.ant-input-number),.parameters :deep(.ant-select) { width:100%; min-width:0 }
.triggers { margin-top:12px; font-size:13px }
.repeat { display:inline-flex; align-items:center; gap:7px; white-space:nowrap; flex:none }
.repeat :deep(.ant-input-number) { width:88px }
.triggers :deep(.ant-checkbox-wrapper) { margin-inline-start:0 }
@container (max-width:530px) {
  .line-header { grid-template-columns:auto 1fr; gap:8px }
  .line-header > :last-child { grid-column:2; text-align:left }
  .triggers { display:grid; grid-template-columns:1fr 1fr }
  .repeat { grid-column:1/-1 }
  .parameters,.report-options .parameters { grid-template-columns:repeat(2,minmax(0,1fr)) }
  .report-options label:last-child { grid-column:1/-1 }
}
</style>
