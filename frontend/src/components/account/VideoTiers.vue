<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Button, InputNumber, Select } from 'ant-design-vue'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import { isMiniMaxVideo, videoSizes } from './videoSettings'
import type { ChannelVideoRateTier as Tier } from '@/api/admin/channels'

type Draft = Omit<Tier, 'price'> & { price?: number }
const props = defineProps<{ unit?: string; modelValue?: Tier[]; model?: string; provider?: string; fallback?: number; factor?: number }>()
const emit = defineEmits<{ 'update:modelValue': [rows: Tier[]] }>()
const flags = [{ value: 'any', label: '不限' }, { value: 'yes', label: '有' }, { value: 'no', label: '无' }]
const miniMax = computed(() => props.provider === 'minimax' || isMiniMaxVideo(props.model))
const showInputs = computed(() => miniMax.value && props.unit === 'second')
const sizes = computed(() => videoSizes(props.model,props.provider).map(value => ({ value, label: miniMax.value || value === '4k' ? value.toUpperCase() : value })))
const conditions = ['audio', 'reference'] as const
const details = ref<Draft[]>([])
const base = ref<Tier[]>([])
const matchesSize = (row: Tier) => row.resolution && !row.seconds && row.audio == null && row.reference == null && sizes.value.some(s => s.value === row.resolution)
let lastSent = ''
watch([() => props.modelValue, sizes], ([rows], previous) => {
  if (previous?.[1] === sizes.value && JSON.stringify(rows) === lastSent) return
  base.value = (rows ?? []).filter(matchesSize)
  details.value = (rows ?? []).filter(row => !matchesSize(row)).map(row => ({ ...row }))
}, { immediate: true, deep: true })

// 空白条件留在表单中，只有管理员明确填了单价才参与报价。零价表示免费。
function publish() {
  const rows = [...base.value, ...details.value.filter((row): row is Tier => row.price != null && Number.isFinite(row.price))]
  lastSent = JSON.stringify(rows)
  emit('update:modelValue', rows)
}
function changeSize(resolution: string, value: unknown) {
  const previous = base.value.find(row => row.resolution === resolution)
  base.value = base.value.filter(row => row.resolution !== resolution)
  if (value != null && value !== '') base.value.push({ ...previous, resolution, price: Number(value) })
  publish()
}
function inputRate(resolution: string, field: 'input_price' | 'image_price', value: unknown) {
  const row = base.value.find(row => row.resolution === resolution)
  if (!row) return
  row[field] = value == null ? undefined : Number(value)
  publish()
}
function rate(resolution: string) {
  return base.value.find(row => row.resolution === resolution)?.price
}
function preview(resolution: string) {
  const price = rate(resolution) ?? props.fallback
  return price == null || props.factor == null ? '' : '$' + Number((price * props.factor).toFixed(8))
}
</script>

<template>
  <div class="video-tiers">
    <div class="size-prices">
      <div v-for="size in sizes" :key="size.value" class="size-column">
        <label><span>{{ size.label }} <small>{{ preview(size.value) }}</small></span>
        <InputNumber :min="0" :value="rate(size.value)" :aria-label="size.label + ' 单价'" placeholder="继承"
          @update:value="changeSize(size.value, $event)" />
        </label>
        <template v-if="showInputs && rate(size.value) != null">
          <label>参考视频 / 秒<InputNumber :min="0" :value="base.find(row=>row.resolution===size.value)?.input_price" placeholder="同成片单价" @update:value="inputRate(size.value,'input_price',$event)" /></label>
          <label>超额图片 / 张<InputNumber :min="0" :value="base.find(row=>row.resolution===size.value)?.image_price" placeholder="免费填 0" @update:value="inputRate(size.value,'image_price',$event)" /></label>
        </template>
      </div>
    </div>
    <div v-if="showInputs && base.length && isMiniMaxVideo(model)" class="input-hint">每次前 {{ model?.toLowerCase() === 'minimax-h3-max' ? 2 : 5 }} 张图片免费，参考视频按实际输入秒数计费。</div>
    <div v-for="(row,i) in details" :key="i" class="tier">
      <label>清晰度<Select allow-clear :options="sizes" placeholder="不限" v-model:value="row.resolution" @change="publish" /></label>
      <label>时长（秒）<InputNumber :min="1" :max="86400" :precision="0" :value="row.seconds" placeholder="不限"
        @update:value="row.seconds=Number($event)||undefined; publish()" /></label>
      <label v-for="field in conditions" :key="field">{{ field==='audio'?'音频':'参考视频' }}
        <Select :options="flags" :value="row[field]==null?'any':row[field]?'yes':'no'"
          @update:value="row[field]=$event==='any'?undefined:$event==='yes'; publish()" />
      </label>
      <label>单价<InputNumber :min="0" :value="row.price" placeholder="继承"
        @update:value="row.price=$event==null?undefined:Number($event); publish()" /></label>
      <template v-if="showInputs">
        <label>参考视频 / 秒<InputNumber :min="0" v-model:value="row.input_price" placeholder="同成片单价" @change="publish" /></label>
        <label>超额图片 / 张<InputNumber :min="0" v-model:value="row.image_price" placeholder="免费填 0" @change="publish" /></label>
      </template>
      <Button type="text" danger aria-label="删除条件" @click="details.splice(i,1); publish()"><DeleteOutlined /></Button>
    </div>
    <Button size="small" type="link" :disabled="details.length+base.length>=48" @click="details.push({})"><PlusOutlined />细分价格</Button>
  </div>
</template>

<style scoped>
.video-tiers { display: grid; gap: 8px; }
.video-tiers > button { justify-self: start; }
.size-prices, .tier { display: flex; align-items: end; gap: 8px; flex-wrap: wrap; }
.video-tiers label { display: grid; gap: 4px; flex: 1 1 98px; min-width: 0; color: var(--ikun-muted); font-size: 12px; }
.size-prices { align-items: start; }
.size-column { flex: 1 1 98px; max-width: 235px; min-width: 0; display: grid; gap: 6px; }
.size-prices span { display: flex; justify-content: space-between; gap: 4px; flex-wrap: wrap; }
.size-prices small { font-size: inherit; font-variant-numeric: tabular-nums; }
.video-tiers :deep(.ant-input-number) { width: 100%; }
</style>
