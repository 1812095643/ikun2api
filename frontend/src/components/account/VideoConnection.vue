<script setup lang="ts">
import {Select,Input,InputNumber,Checkbox,Button} from 'ant-design-vue'
import PlatformBrandIcon from '@/components/common/PlatformBrandIcon.vue'
import {videoAddress,videoProviders,videoForm} from './videoSettings'
const connection=defineModel<ReturnType<typeof videoForm>['connection']>({required:true})
const props=defineProps<{platform:string;base:string;editing?:boolean}>()
const emit=defineEmits<{select:[id:string]}>()
const protocols=['videos','xai','newapi','ark'].map((value,i)=>({value,label:['Videos 兼容','xAI 风格','New API 兼容','方舟兼容'][i]}))
const paths = ['create_path','status_path','link_path','content_path'] as const
</script>
<template>
  <div class="space-y-2">
    <div class="input-label">视频生成</div>
    <div class="account-platform-choices" role="group" aria-label="视频生成"><div>
      <Button v-for="item in videoProviders.filter(p=>!editing || platform === (['grok','minimax'].includes(p.value) ? p.value : 'openai'))" :key="item.value"
        :aria-pressed="item.value === connection.provider" @click="emit('select', item.value)">
        <PlatformBrandIcon :platform="item.icon" :size="17" /><span>{{ item.label }}</span>
      </Button>
    </div></div>
    <template v-if="connection.provider">
      <div class="flex flex-wrap gap-3 items-center">
        <Checkbox v-model:checked="connection.only">仅调度视频任务</Checkbox>
        <label>在途上限 <InputNumber v-model:value="connection.max_pending" :min="1" :precision="0"/></label>
        <span v-if="props.base" class="input-hint break-all">{{videoAddress(base,connection.protocol,connection.create_path)}}</span>
      </div>
      <details class="text-sm">
        <summary class="cursor-pointer">协议与交付</summary>
        <div class="grid gap-3 sm:grid-cols-2 pt-3">
          <label v-if="connection.provider==='custom'">协议模板<Select class="w-full" v-model:value="connection.protocol" :options="protocols"/></label>
          <label v-if="connection.provider !== 'minimax' && connection.provider !== 'seedance'">交付方式<Select class="w-full" v-model:value="connection.delivery" :options="[{value:'auto',label:'直链优先'},{value:'proxy',label:'授权文件流'},{value:'direct',label:'仅直链'}]"/></label>
          <label>可信媒体域名<Input v-model:value="connection.hosts" placeholder="多个域名用逗号分隔"/></label>
          <label>每秒查询上限 <InputNumber v-model:value="connection.poll_rps" :min="1" :precision="0"/></label>
          <label v-if="connection.provider==='custom'">最长秒数 <InputNumber v-model:value="connection.max_seconds" :min="1" :precision="0"/></label>
          <template v-if="connection.provider==='custom'"><label v-for="(path,i) in paths" :key="path">{{['创建','查询','换取直链','下载'][i]}}路径<Input v-model:value="connection[path]" :placeholder="i?'/v1/videos/{id}…':'跟随模板'"/></label></template>
        </div>
      </details>
    </template>
  </div>
</template>
