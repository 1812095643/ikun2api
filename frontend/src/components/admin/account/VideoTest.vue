<script setup lang="ts">
import { computed,ref,watch,onBeforeUnmount } from 'vue'
import { Button,Select,Input,InputNumber,Alert,Tag } from 'ant-design-vue'
import {PlayCircleOutlined} from '@ant-design/icons-vue'
import api from '@/api/client'
import type {Account} from '@/types'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import { videoBrand, isMiniMaxVideo, miniMaxVideoModels, videoSizes } from '@/components/account/videoSettings'
const props=defineProps<{account:Account}>()
const brand = computed(() => videoBrand((props.account.extra?.video as { provider?: string })?.provider))
const mapping = computed(() => (props.account.credentials?.model_mapping ?? {}) as Record<string,string>)
const models = computed(() => {
  const keys = Object.keys(mapping.value)
  const options = brand.value?.value === 'minimax'
    ? keys.length ? keys.filter(key => isMiniMaxVideo(mapping.value[key])) : miniMaxVideoModels
    : keys
  return options.map(value => ({ value, label:value }))
})
const model=ref(models.value[0]?.value || '')
const prompt=ref('傍晚海边，镜头缓慢向前移动')
const duration=ref(8),resolution=ref('720p'),busy=ref(false),playing=ref(false),error=ref('')
const upstream = computed(() => mapping.value[model.value] || model.value)
const miniMax = computed(() => brand.value?.value === 'minimax')
const ark = computed(() => brand.value?.protocol === 'ark' || (!brand.value && props.account.platform === 'openai'))
const variant = computed(() => ark.value && upstream.value.startsWith('ep-') ? model.value : upstream.value)
const maxSeconds = computed(() => miniMax.value ? 15 : ark.value ? (/seedance-2[.-]0/i.test(variant.value) ? 15 : 30) : undefined)
const resolutions = computed(() => videoSizes(variant.value, ark.value ? 'seedance' : brand.value?.value).map(value => ({value, label:miniMax.value || value === '4k' ? value.toUpperCase() : value})))
const minSeconds = computed(() => miniMax.value ? (upstream.value.toLowerCase() === 'minimax-h3-max' ? 5 : 4) : ark.value ? 4 : 1)
const audio = ref(true)
const ratio = ref('16:9')
const ratios = ['21:9','16:9','4:3','1:1','3:4','9:16'].map(value => ({ value, label:value }))
watch(variant, () => {
 if (maxSeconds.value && duration.value > maxSeconds.value) duration.value = maxSeconds.value
 if (!resolutions.value.some(item => item.value === resolution.value)) resolution.value = miniMax.value ? '768p' : resolutions.value[0].value
 if (duration.value < minSeconds.value) duration.value = minSeconds.value
}, { immediate:true })
interface Result {id:string;status:string;cost?:number;message?:string;delivery_mode?:string;video_url?:string;created_at:number;checked_at:number;usage?:{total_tokens:number};url_expires_at?:number}
const result=ref<Result>(),quote=ref<Result>()
const url='/admin/video-tasks'
let version=0,timer:number|undefined
const body=()=>({model:model.value,prompt:prompt.value,duration:duration.value,resolution:resolution.value,...(miniMax.value || ark.value ? {ratio:ratio.value, generate_audio:audio.value} : {})})
const cost=(n?:number)=>n==null?'待核对':'$'+Number(n.toFixed(8))
const describe=(e:any)=>e.response?.data?.error?.message || e.message || '请检查视频配置'
watch([model,duration,resolution,prompt,audio,ratio],()=>{
 const n=++version;quote.value=undefined;result.value=undefined;playing.value=false;error.value='';clearTimeout(timer)
 if(!model.value||!duration.value)return
 timer=window.setTimeout(async()=>{try{const r=await api.post<Result>(url,body(),{params:{account_id:props.account.id,quote:1}});if(n===version)quote.value=r.data}catch(e){if(n===version)error.value=describe(e)}},300)
},{immediate:true})
async function start(){
 if(busy.value||!quote.value)return
 const n=++version;busy.value=true;playing.value=false;error.value=''
 try{
 let r=await api.post<Result>(url,body(),{params:{account_id:props.account.id},headers:{'Idempotency-Key':crypto.randomUUID()}})
 while(n===version){result.value=r.data;if(!['queued','running','pending','in_progress'].includes(r.data.status))break
 await new Promise(resolve=>setTimeout(resolve,2400));if(n!==version)return;r=await api.get<Result>(url+'/'+r.data.id)}
 }catch(e){if(n===version)error.value=describe(e)}finally{busy.value=false}
}
onBeforeUnmount(()=>{version++;clearTimeout(timer)})
</script>
<template>
 <section class="space-y-4">
  <div class="flex flex-wrap items-center gap-3">
   <PlatformBrandIcon :platform="brand?.icon ?? (account.platform === 'grok' ? 'grok' : 'doubao')" :size="24" />
   <strong>{{account.name}}</strong><span>预计成本 {{cost(quote?.cost)}}</span>
  </div>
  <div class="flex flex-wrap gap-2">
   <Select v-if="models.length" class="min-w-40 flex-1" :options="models" v-model:value="model" :disabled="busy"/>
   <Input v-else class="min-w-40 flex-1" v-model:value="model" placeholder="模型名" :disabled="busy"/>
   <Select v-model:value="resolution" :disabled="busy" :options="resolutions"/>
   <InputNumber v-model:value="duration" :min="minSeconds" :max="maxSeconds" :precision="0" :disabled="busy" addon-after="秒"/>
   <Select v-if="miniMax || ark" v-model:value="ratio" :options="ratios" :disabled="busy" aria-label="宽高比"/>
   <Select v-if="miniMax || ark" :value="audio ? 'on' : 'off'" @change="audio=$event==='on'" :options="[{value:'on',label:'有声'},{value:'off',label:'静音'}]" :disabled="busy" aria-label="生成音频"/>
  </div>
  <Input.TextArea v-model:value="prompt" :rows="3" :disabled="busy"/>
  <Button type="primary" :disabled="!quote||!prompt" :loading="busy" @click="start"><PlayCircleOutlined/>生成测试视频</Button>
  <Alert v-if="error" :message="error" type="warning" />
  <div v-if="result" class="space-y-3">
   <div class="flex flex-wrap gap-3"><Tag>{{result.message || (busy?'生成中':result.delivery_mode==='direct'?'直链':'按需代取')}}</Tag><span>{{result.checked_at-result.created_at}} 秒</span><span>{{result.usage?.total_tokens}} Token</span><span>成本 {{cost(result.cost)}}</span><span v-if="result.url_expires_at">有效期至 {{new Date(result.url_expires_at*1000).toLocaleString()}}</span></div>
   <template v-if="result.video_url"><Button v-if="!playing" @click="playing=true"><PlayCircleOutlined/>播放视频</Button><video v-else controls autoplay class="max-h-96 w-full" :src="result.video_url" /></template>
  </div>
 </section>
</template>
