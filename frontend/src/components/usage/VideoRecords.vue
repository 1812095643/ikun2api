<script setup lang="ts">
import {ref,reactive} from 'vue'
import {Button,Drawer,Table,Input,InputNumber,Checkbox,Select,Modal,Tag,Alert} from 'ant-design-vue'
import {VideoCameraOutlined,ReloadOutlined} from '@ant-design/icons-vue'
import api from '@/api/client'
import { videoProviders } from '@/components/account/videoSettings'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
const props=defineProps<{admin?:boolean;report?:boolean}>()
const url=(props.admin?'/admin':'')+'/video-tasks'
const open=ref(false),busy=ref(false),error=ref(''),more=ref(false)
const rows=ref<Record<string,any>[]>([]),summary=ref<Record<string,number>>()
const fields=reactive({model:'',account_id:'',group_id:'',funds:undefined,phase:undefined,provider:undefined})
const names:Record<string,string>={prepared:'准备中',sending:'提交中',queued:'排队',running:'生成中',refresh:'刷新中',verifying:'确认交付',review:'待核对',settling:'待结算',releasing:'待释放',logging:'待补明细',completed:'完成',failed:'未生成',expired:'已过期',refunded:'已退款',reserved:'已预留',charged:'已扣费',released:'已释放',test:'测试'}
const choices=(s:string)=>s.split(' ').map(value=>({value,label:names[value]||value}))
const tariff=reactive({rate:undefined as number|undefined,included:0,other:0,both:false,budget:0})
const daily=ref<{day:string;ingress:number;egress:number}[]>([])
async function saveTariff(){try{await api.put(url+'/tariff',tariff);await load()}catch(e:any){error.value=e.message}}
const selected=ref<Record<string,any>>(),reason=ref(''),action=ref(''),remote=ref('')
function choose(row:Record<string,any>,op:string){selected.value=row;action.value=op;reason.value='';remote.value=''}
async function apply(){if(!selected.value||!reason.value.trim())return;try{await api.post(url+'/'+selected.value.id+'/reconcile',{action:action.value,reason:reason.value,remote:remote.value});selected.value=undefined;await load()}catch(e:any){error.value=e.message;selected.value=undefined}}
async function load(append=false){open.value=true;busy.value=true;error.value='';try{const {data}=await api.get(url,{params:{...fields,report:props.report?1:0,before:append?rows.value.at(-1)?.id:undefined}});rows.value=append?rows.value.concat(data.items):data.items;more.value=!!data.more;summary.value=data.report;daily.value=data.daily||[];if(data.tariff)Object.assign(tariff,data.tariff)}catch(e:any){error.value=e.message}finally{busy.value=false}}
const usd=(n?:number)=>n==null?'待核对':'$'+Number(n.toFixed(8))
const gb=(n:number)=>Number((n/1e9).toFixed(6))+' GB'
</script>
<template>
 <Button @click="load()"><VideoCameraOutlined/>{{report?'视频成本与流量':'视频任务'}}</Button>
 <Drawer v-model:open="open" :title="report?'本月视频成本与流量':'视频任务'" width="min(1140px,100vw)">
  <div class="toolbar"><Input v-model:value="fields.model" placeholder="模型名" allow-clear @press-enter="load()"/><Input v-model:value="fields.group_id" placeholder="分组 ID" allow-clear @press-enter="load()"/><Input v-if="admin" v-model:value="fields.account_id" placeholder="账号 ID" allow-clear @press-enter="load()"/>
   <Select v-if="admin" v-model:value="fields.provider" placeholder="供应商" :options="videoProviders" allow-clear @change="load()">
    <template #option="provider"><span class="inline-flex items-center gap-2"><PlatformBrandIcon :platform="provider.icon" :size="15" />{{ provider.label }}</span></template>
   </Select>
   <Select v-model:value="fields.phase" placeholder="任务状态" :options="choices('review prepared sending queued running verifying refresh settling releasing logging completed failed expired refunded')" allow-clear @change="load()"/>
   <Select v-model:value="fields.funds" placeholder="结算状态" :options="choices('reserved charged released refunded test')" allow-clear @change="load()"/>
   <Button :loading="busy" @click="load()"><ReloadOutlined/>查询</Button>
  </div>
  <details v-if="summary" class="mb-3"><summary class="cursor-pointer">流量费率与每日用量</summary>
    <div class="metrics mt-3"><label>美元 / GB <InputNumber v-model:value="tariff.rate" :min="0" placeholder="未设置"/></label><label>套餐内 GB <InputNumber v-model:value="tariff.included" :min="0"/></label><label>本月其他业务 GB <InputNumber v-model:value="tariff.other" :min="0"/></label><label>月预算 $ <InputNumber v-model:value="tariff.budget" :min="0"/></label><Checkbox v-model:checked="tariff.both">双向计费</Checkbox><Button @click="saveTariff">保存费率</Button></div>
    <div v-for="day in daily" :key="day.day" class="metrics"><span>{{day.day}}</span><span>入站 {{gb(day.ingress)}}</span><span>出站 {{gb(day.egress)}}</span></div>
  </details>
  <Alert v-if="summary?.over_budget" type="warning" message="本月视频代取费用已达到预算" class="mb-3" />
  <div v-if="summary" class="metrics"><span>实收 {{usd(summary.revenue)}}</span><span>已核实成本 {{usd(summary.cost)}}</span><span v-if="summary.traffic_cost!=null">流量增量估算 {{usd(summary.traffic_cost)}}</span><span>直链 {{summary.direct}} / {{summary.count}}</span><span>代取入站 {{gb(summary.ingress)}}</span><span>代取出站 {{gb(summary.egress)}}</span><span>每千笔出站 {{summary.count?gb(summary.egress*1000/summary.count):'—'}}</span><span>测试 {{usd(summary.tests)}}</span><span>退款 {{usd(summary.refunds)}}</span><span>成本待核对 {{summary.unknown}}</span></div>
  <Alert v-if="error" :message="error" type="warning"/>
  <Table size="small" row-key="id" :data-source="rows" :loading="busy" :pagination="false" :scroll="{x:840}">
   <Table.Column title="模型与任务号"><template #default="{record:r}">{{r.model}} · {{r.duration}}s · {{r.resolution}}<br/><small>{{r.id}}</small><br/><small>{{new Date(r.created_at).toLocaleString()}}</small></template></Table.Column>
   <Table.Column v-if="admin" title="上游账号"><template #default="{record:r}">{{r.account_name}}<br/><small>{{r.upstream_id}}</small></template></Table.Column>
   <Table.Column title="状态"><template #default="{record:r}"><Tag :color="r.status==='review'?'orange':undefined">{{names[r.status]}}</Tag>{{names[r.funds]}}<br/><small>{{r.message}}</small></template></Table.Column>
   <Table.Column title="金额"><template #default="{record:r}">{{usd(r.funds==='reserved'?r.hold:r.funds==='refunded'?0:r.amount)}}<br/><small v-if="admin">{{r.cost_source==='estimate'?'估算成本':'成本'}} {{usd(r.cost)}}</small></template></Table.Column>
   <Table.Column title="交付"><template #default="{record:r}">{{r.delivery_mode==='direct'?'直链':r.delivery_mode==='proxy'?'代取':'—'}}<small v-if="admin && r.egress"><br/>{{r.egress}} B</small></template></Table.Column>
   <Table.Column v-if="admin" title="核对"><template #default="{record:r}"><template v-if="r.status==='review'"><Button type="link" size="small" @click="choose(r,'retry')">重查</Button><Button v-if="r.funds==='reserved'" type="link" size="small" @click="choose(r,'release')">释放预留</Button></template><Button v-if="r.funds==='charged' && ['review','completed'].includes(r.status)" size="small" type="link" @click="choose(r,'refund')">原路退款</Button><small>{{r.note}}</small></template></Table.Column>
  </Table>
  <Button v-if="more" class="mt-3" @click="load(true)">加载更多</Button>
 </Drawer>
 <Modal :open="!!selected" :title="action==='refund'?'确认原路退款':action==='release'?'确认释放预留':'重新核查原任务'" :ok-button-props="{disabled:!reason.trim()}" @cancel="selected=undefined" @ok="apply"><Input v-if="action==='retry'&&!selected?.upstream_id" v-model:value="remote" placeholder="上游任务号"/><Input.TextArea v-model:value="reason" placeholder="核对依据"/></Modal>
</template>
<style scoped>
.toolbar,.metrics{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:16px}.toolbar>*:not(button){flex:1 1 124px}.metrics{gap:16px;font-variant-numeric:tabular-nums}small{color:var(--ikun-muted)}
</style>
