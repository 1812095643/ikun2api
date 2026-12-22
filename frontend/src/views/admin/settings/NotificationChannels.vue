<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Tag, Spin, Popconfirm } from 'ant-design-vue'
import { isStepUpBlocked, isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { ApiOutlined, EditOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { notificationsAPI, type ChannelList, type NotificationChannel } from '@/api/admin/notifications'
import { assistant, assistantIM, type IMChannel } from '@/api/admin/assistant'
import NotificationChannelDialog from './NotificationChannelDialog.vue'

const { t } = useI18n()
const data = ref<ChannelList>({ channels: [], targets: [], kinds: [] })
const busy = ref(false)
const peers = ref<Record<string, IMChannel>>({})
const error = ref('')
const selected = ref<NotificationChannel | null>(null)
const open = ref(false)
const items = computed(() => data.value.channels.map(channel => {
  const targets = data.value.targets.filter(t => t.channel_id === channel.id)
  const refs = new Set(targets.flatMap(target => data.value.usage?.[target.id] ?? []))
  if (channel.id === 'system-smtp') refs.add('原有邮件告警')
  return { channel, recipients: targets.map(t => t.name).join('、'), references: [...refs] }
}))
function edit(channel: NotificationChannel | null) { selected.value = channel; open.value = true }
async function load() {
  error.value = ''
  busy.value = true
  try {
    data.value = await notificationsAPI.channels()
    peers.value = {}
    if (data.value.channels.some(c => c.settings.assistant_im && c.enabled) && (await assistant.status().catch(() => null))?.ready) {
      const im = await assistantIM.list().catch(() => null)
      if (im) peers.value = Object.fromEntries(im.channels.map(c => [c.id, c]))
    }
  }
  catch { error.value = '暂时无法读取通知渠道，请刷新重试。' }
  finally { busy.value = false }
}
const step = useStepUp()
async function remove(channel: NotificationChannel) {
  try {
    await step.run(() => notificationsAPI.remove(channel))
    await load()
  } catch (e: any) {
    if (!isStepUpCancelled(e)) error.value = isStepUpBlocked(e) ? t('stepUp.notEnabled') : e?.message || '请刷新后重试'
  }
}
onMounted(load)
</script>

<template>
  <Card class="settings-ant-card" :bordered="false">
    <section id="settings-notification-channels" class="channel-list">
      <header>
        <h3>{{ t('admin.settings.workspace.notificationChannels') }}</h3>
        <Button type="text" aria-label="刷新通知渠道" :loading="busy" @click="load"><ReloadOutlined /></Button>
        <Button type="primary" @click="edit(null)"><PlusOutlined />添加渠道</Button>
      </header>
      <p>{{ t('admin.settings.workspace.channelsHint') }} <RouterLink to="/admin/ops?tab=incidents&open_notifications=1">配置运维规则 ↗</RouterLink></p>
      <Alert v-if="error" type="warning" show-icon :message="error" />
      <Spin v-else-if="busy" />
      <div v-else-if="!items.length" class="empty">
        <ApiOutlined /><div><strong>还没有通知渠道</strong><p>飞书 / Lark、钉钉、企业微信、Telegram、QQ、邮件或 Webhook</p></div>
      </div>
      <article v-for="{ channel, recipients, references } in items" v-else :key="channel.id">
        <div class="identity">
          <strong>{{ channel.name }}</strong>
          <Tag :color="channel.enabled ? 'success' : 'default'">{{ channel.enabled ? '启用' : '停用' }}</Tag>
          <p>{{ t('admin.ops.enhanced.channels.' + channel.kind) }} · {{ channel.settings.assistant_im ? '可收发' : '仅发送' }}</p>
          <p v-if="channel.settings.assistant_im && channel.enabled">{{ peers[channel.id]?.ready ? '长连接在线' : '尚未连接' }} · {{ peers[channel.id]?.count || 0 }} 人绑定</p>
        </div>
        <div>
          <span>{{ recipients || (channel.settings.assistant_im ? '管理员本人私聊' : '未设置接收对象') }}</span>
          <p>{{ references.join('、') || '暂无规则引用' }}</p>
          <p v-if="channel.settings.allow_reports">允许助理汇报</p>
        </div>
        <div>
          {{ channel.last_state ? t('admin.ops.enhanced.deliveryState.' + channel.last_state) : '暂无投递' }}
          <p v-if="channel.last_error">{{ t('admin.ops.enhanced.deliveryError.' + channel.last_error) }}</p>
          <p v-if="peers[channel.id]?.received">最近收信：{{ new Date(peers[channel.id].received).toLocaleString() }}</p>
          <RouterLink v-if="channel.settings.assistant_im && channel.enabled" to="/admin/ai-assistant?open=im">绑定与测试收发 ↗</RouterLink>
          <p v-if="channel.last_accepted">平台接收：{{ new Date(channel.last_accepted).toLocaleString() }}</p>
        </div>
        <div v-if="channel.id !== 'system-smtp'" class="actions">
          <Button type="link" @click="edit(channel)"><EditOutlined />编辑</Button>
          <Popconfirm v-if="!channel.enabled && !references.length" :title="'移除渠道「' + channel.name + '」及其接收对象？'" ok-text="移除" cancel-text="取消" @confirm="remove(channel)">
            <Button type="text" danger>移除</Button>
          </Popconfirm>
        </div>
        <span v-else>系统内置</span>
      </article>
    </section>
  </Card>
  <NotificationChannelDialog v-if="open" :show="open" :channel="selected" :targets="data.targets"
    :references="items.find(item => item.channel.id === selected?.id)?.references" @close="open = false" @saved="load" />
  <TotpStepUpDialog :controller="step" drawer />
</template>

<style scoped>
.channel-list { padding:18px 24px; font-size:14px; container-type:inline-size }
header,.empty { display:flex; align-items:center; gap:8px }
header h3 { margin:0 auto 0 0; font-size:15px; font-weight:600 }
.channel-list :deep(.ant-btn) { display:inline-flex; align-items:center; justify-content:center; gap:6px }
.channel-list :deep(.ant-btn .anticon + span) { margin:0 }
.channel-list p { color:var(--ikun-muted); font-size:13px; margin:4px 0 0; line-height:1.6 }
.channel-list a { color:var(--ikun-accent); white-space:nowrap }
.channel-list > p { margin-bottom:16px }
.empty { padding:18px; border:1px dashed var(--ikun-line); border-radius:10px; gap:14px }
.empty .anticon { color:var(--ikun-accent); font-size:22px }
article { border-top:1px solid var(--ikun-line); display:grid; grid-template-columns:1fr 1.2fr 1fr auto; align-items:center; gap:12px; padding:16px 0; overflow-wrap:anywhere }
.actions { display:flex; flex-wrap:wrap; justify-content:flex-end }
.actions :deep(.ant-btn) { padding-inline:5px }
article strong { margin-right:6px }
@container (max-width:620px) {
  article { grid-template-columns:1fr auto; gap:8px }
  article > div { grid-column:1 }
  article > :last-child { grid-column:2; grid-row:1 }
}
@media (max-width:600px) { .channel-list { padding:14px } }
</style>
