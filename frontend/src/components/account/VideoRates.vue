<script setup lang="ts">
import { AutoComplete,Button,Input,InputNumber,Select } from 'ant-design-vue'
import {DeleteOutlined,PlusOutlined} from '@ant-design/icons-vue'
import VideoTiers from './VideoTiers.vue'
import { miniMaxVideoModels } from './videoSettings'
import type { VideoRate } from './videoSettings'
const rows=defineModel<VideoRate[]>({required:true})
const props=defineProps<{cost?:boolean;multiplier:number;provider?:string}>()
const units=[{value:'second',label:'按秒'},{value:'request',label:'按次'},{value:'token',label:'百万 Token'}]
function preview(row:VideoRate){
 if(row.price==null && row.tiers?.length) return row.unit==='second'?'10 秒预览':row.unit==='token'?'百万 Token 预览':'每次预览'
 if(row.price==null) return props.cost?'继承账号统计价':'继承渠道或默认价'
 const unit=row.unit==='second'?'10 秒':row.unit==='token'?'百万 Token':'每次'
 return unit+' · $'+Number((row.price*(row.unit==='second'?10:1)*props.multiplier).toFixed(8))
}
</script>
<template>
 <section class="space-y-2">
  <div class="flex items-center justify-between"><span class="input-label">{{cost?'视频成本价':'视频售价'}} · USD</span><Button size="small" @click="rows.push({model:'',unit:'second',tiers:[]})"><PlusOutlined/>添加模型</Button></div>
  <div v-for="(row,i) in rows" :key="i" class="rate">
    <div class="fields">
      <AutoComplete v-if="provider === 'minimax'" v-model:value="row.model" :options="miniMaxVideoModels.map(value=>({value}))" placeholder="选择或输入模型" />
      <Input v-else v-model:value="row.model" :placeholder="cost?'上游模型或接入点':'公开模型名'" required />
      <Select v-model:value="row.unit" :options="units" aria-label="计费单位"/>
      <InputNumber v-model:value="row.price" :min="0" placeholder="默认单价"/>
      <InputNumber v-if="row.unit==='token' && !cost" v-model:value="row.max_tokens" :min="1" :precision="0" placeholder="预留 Token 上限"/>
      <span>{{preview(row)}}</span><Button type="text" danger aria-label="移除视频价格" @click="rows.splice(i,1)"><DeleteOutlined/></Button>
    </div>
    <VideoTiers :unit="row.unit" v-model="row.tiers" :model="row.model" :provider="provider" :fallback="row.price"
      :factor="multiplier * (row.unit === 'second' ? 10 : 1)" />
  </div>
 </section>
</template>
<style scoped>
.rate{padding-block:10px;border-top:1px solid var(--ikun-border)}.fields{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:6px}.fields>*{flex:1 1 118px;min-width:0}.fields>.ant-input{flex:2 1 160px}.fields>span{font-size:12px;color:var(--ikun-muted);font-variant-numeric:tabular-nums}.fields>button{flex:none}
</style>
