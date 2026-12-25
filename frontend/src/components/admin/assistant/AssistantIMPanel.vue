<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Alert, Button, Checkbox, Empty, Input, InputNumber, Popconfirm, Select, Spin } from 'ant-design-vue'
import dayjs from 'dayjs'
import { ApiOutlined, ReloadOutlined, SafetyOutlined } from '@ant-design/icons-vue'
import { assistantIM, members, names, type IMBindings, type IMPair, type Member } from '@/api/admin/assistant'
import { assistant } from '@/api/admin/assistant'

const props = defineProps<{ room: string }>()
const emit = defineEmits<{ select: [id: string] }>()
const busy=ref(false),error=ref(''),data=ref<IMBindings>({channels:[],bindings:[]}),pair=ref<IMPair>(),pairChannel=ref(''),proof=ref('')
const mode=ref('notify'),agent=ref<Member>('meijiaoyang'),minutes=ref(120),web=ref(true),amounts=ref(false)
const group = ref(false), groupAmounts = ref(false)
const canGroup = computed(() => mode.value !== 'notify' && data.value.channels.some(c => c.platform === 'feishu_app'))
const connected= computed(()=>data.value.channels.find(v=>v.id===pairChannel.value))
async function load(){busy.value=true;error.value='';try{data.value=await assistantIM.list()}catch(e){error.value=(e as Error).message||'无法读取机器人接入状态'}finally{busy.value=false}}
async function begin(id:string){
 busy.value=true;error.value=''
 try{
  let room=props.room
  if(!room){room=(await assistant.create('企业 IM 助理')).id;emit('select',room)}
  const channel = data.value.channels.find(c => c.id === id)
  const enableGroup = channel?.platform === 'feishu_app' && canGroup.value && group.value
  const showAmounts = !!channel?.amounts && amounts.value
  const out = await assistantIM.begin({
    channel: id, room, mode: mode.value, agent: agent.value, minutes: minutes.value, web: web.value,
    amounts: showAmounts, group: enableGroup, group_amounts: enableGroup && showAmounts && groupAmounts.value
  })
  pair.value=out;pairChannel.value=id;proof.value=''
 }
 catch(e){error.value=(e as Error).message||'未能开始绑定'}
 finally{busy.value=false}
}
async function confirm(){
 if(!pair.value)return
 busy.value=true;error.value=''
 try{await assistantIM.confirm(pair.value.id,proof.value.trim().toUpperCase());pair.value=undefined;proof.value='';await load()}
 catch(e){error.value=(e as Error).message||'请核对机器人私聊中的 8 位配对码'}
 finally{busy.value=false}
}
async function revoke(id:string){
 busy.value=true;error.value=''
 try{await assistantIM.revoke(id);await load()}
 catch(e){error.value=(e as Error).message||'撤销遇到问题，请刷新后重试'}
 finally{busy.value=false}
}
onMounted(load)
</script>

<template>
 <div class="im-panel">
  <Alert type="info" show-icon message="使用官方应用长连接接收指令。飞书可接入管理群，群 Webhook 只发通知。" />
  <RouterLink to="/admin/settings?tab=email&section=channels" class="im-settings"><ApiOutlined /> 管理机器人应用与接收能力 →</RouterLink>
  <Spin v-if="busy && !data.channels.length" />
  <Alert v-if="error" type="warning" show-icon :message="error" />
  <section class="im-section">
   <header><strong>已连接应用</strong><Button type="text" aria-label="刷新接入状态" :loading="busy" @click="load"><ReloadOutlined /></Button></header>
   <Empty v-if="!data.channels.length" description="先在通知渠道中配置官方应用并接入 AI 助理" />
   <article v-for="channel in data.channels" :key="channel.id">
    <div class="im-ident"><span class="dot" :class="{ online:channel.ready }" /><div><b>{{channel.name}}</b><small>{{({feishu_app:'飞书自建应用',dingtalk:'钉钉企业应用',wecom_bot:'企业微信智能机器人'} as Record<string,string>)[channel.platform] || channel.platform}} · {{channel.ready?'长连接在线':'运行环境未就绪'}}</small></div></div>
    <Button type="primary" size="small" :disabled="!channel.ready || !!pair || busy || (mode === 'approve' && !channel.cards)" @click="begin(channel.id)">{{ channel.platform === 'feishu_app' && canGroup && group ? '绑定私聊与管理群' : '绑定私聊' }}</Button>
   </article>
  </section>
  <section class="im-section im-policy">
   <strong>绑定前设置权限</strong>
   <label>消息权限<Select v-model:value="mode" :disabled="!!pair" :options="[{value:'notify',label:'仅私聊通知，不接收指令'},{value:'request',label:'允许派任务和补充，不批准操作'},{value:'approve',label:'额外允许在私聊核对并批准安全范围内的公告'}]" /></label>
   <div class="im-grid"><label>默认助理<Select v-model:value="agent" :disabled="!!pair" :options="members.map(id=>({value:id,label:names[id]}))" /></label><label>有效期<InputNumber v-model:value="minutes" :min="5" :max="480" addon-after="分钟" :disabled="!!pair" /></label></div>
   <Checkbox v-model:checked="web" :disabled="!!pair">推送站内任务的补问、待确认和结果摘要</Checkbox>
   <Checkbox v-if="data.channels.some(c => c.amounts)" v-model:checked="amounts" :disabled="!!pair">允许在本人私聊显示支付及扣费金额（需应用侧允许）</Checkbox>
   <small v-if="mode === 'approve' && data.channels.some(c => !c.cards)">未开通卡片回调的应用请选择「允许派任务和补充」。</small>
   <div v-if="canGroup" class="group-policy">
    <Checkbox v-model:checked="group" :disabled="!!pair">允许我在一个飞书管理群 @机器人派任务</Checkbox>
    <template v-if="group">
     <small>私聊验证后，首次 @机器人派任务的群将成为管理群。每位管理员需独立绑定，回复对群成员可见，审批回站内。</small>
     <Checkbox v-if="amounts && data.channels.some(c => c.platform === 'feishu_app' && c.amounts)" v-model:checked="groupAmounts" :disabled="!!pair">同时允许在该群显示支付及扣费金额</Checkbox>
    </template>
   </div>
   <small>绑定仅对当前管理员、当前登录会话和指定对话生效。换设备重新授权；退出、降权、解绑或应用配置变化都会撤销。</small>
  </section>
  <section v-if="pair" class="im-pair">
   <div class="step"><span>1</span><div><strong>私聊应用发送绑定码</strong><small>打开“{{connected?.name}}”，发送下方文字；不要转发给其他人。</small><code>绑定 {{pair.challenge}}</code><small>有效至 {{dayjs(pair.deadline).format('MM-DD HH:mm:ss')}}</small></div></div>
   <div class="step"><span>2</span><div><strong>输入机器人私聊回复的配对码</strong><Input v-model:value="proof" :maxlength="8" placeholder="输入 8 位配对码" autocomplete="one-time-code" /><Button type="primary" :disabled="proof.trim().length!==8 || busy" :loading="busy" @click="confirm">确认绑定</Button></div></div>
   <Button type="link" @click="pair=undefined;proof=''">取消本次绑定</Button>
  </section>
  <section class="im-section">
   <strong>当前绑定</strong><Empty v-if="!data.bindings.length" description="尚未绑定个人 IM 私聊" />
   <article v-for="binding in data.bindings" :key="binding.id">
    <div><b>{{data.channels.find(c=>c.id===binding.options.channel)?.name || binding.platform}}</b><small>{{binding.active?'已验证':'等待网页确认'}} · {{({notify:'只通知',request:'任务和补充',approve:'有限公告确认'} as Record<string,string>)[binding.options.mode]}} · 至 {{dayjs(binding.expires).format('MM-DD HH:mm')}}</small><small v-if="binding.last_task">最近任务 {{binding.last_task.slice(0,8)}} · {{binding.delivery || '状态同步中'}}</small></div>
    <small v-if="binding.active && binding.options.group">{{ binding.group_linked ? '已绑定飞书管理群' : '等待首次群内 @ 派任务' }}{{ binding.options.group_amounts ? ' · 群内显示金额' : ' · 群内隐藏金额' }}</small>
    <Popconfirm title="撤销后会阻止后续指令并停止关联的私聊和群聊任务。已执行的业务操作不会回退。" ok-text="撤销绑定" cancel-text="保留" @confirm="revoke(binding.id)"><Button danger :disabled="busy"><SafetyOutlined />撤销</Button></Popconfirm>
   </article>
  </section>
  <section class="im-scope"><strong>可用指令</strong>
   <p>飞书在原卡片更新，可展开处理过程。钉钉、企业微信只推送关键节点。群内请先 @机器人。</p>
   <p>查看步骤：状态 编号 · 停止任务：取消 编号</p>
   <p>回答提问：选择 编号 序号 · 自由回复：补充 编号 内容</p>
   <p>管理群可以发起公告和抽奖草稿，必须回站内确认。仅授权私聊可批准部分公告。倍率、退款、余额、批量操作及设置不能在 IM 执行。</p>
  </section>
 </div>
</template>

<style scoped>
.group-policy{display:grid;gap:6px;padding-block:10px;border-block:1px solid var(--ikun-line)}.group-policy small{margin:0 0 0 24px}
.im-panel{display:grid;gap:16px;padding-bottom:16px}.im-settings{display:inline-flex;align-items:center;gap:7px;width:max-content;font-size:13px}.im-section,.im-pair,.im-scope{display:grid;gap:11px;border:1px solid var(--ikun-line);border-radius:12px;padding:14px}.im-section>header,.im-section article{display:flex;align-items:center;justify-content:space-between;gap:12px}.im-section article{border-top:1px solid var(--ikun-line);padding-top:10px}.im-ident{display:flex;align-items:center;gap:10px}.im-panel small{display:block;color:var(--ikun-muted);font-size:12px;line-height:1.55;margin-top:3px}.dot{width:8px;height:8px;border-radius:50%;background:#94a3b8}.dot.online{background:#22a06b;box-shadow:0 0 0 3px #22a06b22}.im-policy label{display:grid;gap:5px;font-size:13px}.im-grid{display:grid;grid-template-columns:1fr 1fr;gap:12px}.im-pair{background:var(--ikun-soft,#f7f8fa)}.step{display:grid;grid-template-columns:25px 1fr;gap:10px}.step>span{display:grid;place-items:center;width:24px;height:24px;border-radius:50%;background:var(--ikun-accent);color:white}.step>div{display:grid;gap:8px}.step code{padding:10px;border-radius:7px;background:var(--ikun-card);font-size:14px;word-break:break-all}.im-scope p{margin:0;color:var(--ikun-muted);font-size:12px;line-height:1.7}.im-panel :deep(.ant-btn){display:inline-flex;align-items:center;justify-content:center;gap:5px}.im-panel :deep(.ant-btn .anticon+span){margin:0}@media(max-width:520px){.im-grid{grid-template-columns:1fr}}
</style>
